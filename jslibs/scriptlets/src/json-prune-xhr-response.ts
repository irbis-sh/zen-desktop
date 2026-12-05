import { createPrune } from './helpers/jsonPrune';
import { createLogger } from './helpers/logger';
import { matchStack } from './helpers/matchStack';
import { parseRegexpFromString, parseRegexpLiteral } from './helpers/parseRegexp';
import { matchXhrArgs, ParsedPropsToMatch, parsePropsToMatch } from './helpers/request';

const logger = createLogger('json-prune-xhr-response');

// Response properties that send() defines on the page's request object.
const RESPONSE_PROPS = ['readyState', 'responseURL', 'status', 'statusText', 'response', 'responseXML', 'responseText'];

export function jsonPruneXHRResponse(
  propsToRemove: string,
  requiredProps?: string,
  propsToMatch?: string,
  stack?: string,
): void {
  // Use Symbols to avoid interference with any other scriptlets or libraries.
  // They are created per call, as each filter rule calls this function and wraps the prototype methods again.
  // With shared state, one rule's open() would reset a request that another rule had matched.
  const requestHeaders = Symbol('requestHeaders');
  const shouldPrune = Symbol('shouldPrune');
  const openArgs = Symbol('openArgs');
  const substitute = Symbol('substitute');

  interface ExtendedXHR extends XMLHttpRequest {
    [shouldPrune]?: boolean;
    [requestHeaders]: [string, string][];
    [openArgs]: Parameters<typeof XMLHttpRequest.prototype.open>;
    [substitute]?: XMLHttpRequest;
  }

  if (typeof Proxy === 'undefined') {
    logger.warn('Proxy is not supported in this environment');
    return;
  }
  if (typeof propsToRemove !== 'string' || propsToRemove.length === 0) {
    logger.warn('propsToRemove cannot be empty');
    return;
  }

  let parsedProps: ParsedPropsToMatch = {};
  if (typeof propsToMatch === 'string') {
    try {
      parsedProps = parsePropsToMatch(propsToMatch);
    } catch (ex) {
      logger.warn('error parsing propsToMatch', ex);
      return;
    }
  }

  const prune = createPrune(propsToRemove, requiredProps);
  // The stack is checked when the page calls send(). By the time the response arrives, the page's frames are gone.
  const stackRe = typeof stack === 'string' ? parseRegexpLiteral(stack) || parseRegexpFromString(stack) : null;

  const { open: nativeOpen, send: nativeSend } = window.XMLHttpRequest.prototype;

  XMLHttpRequest.prototype.open = new Proxy(XMLHttpRequest.prototype.open, {
    apply: (target, thisArg: ExtendedXHR, args: Parameters<typeof XMLHttpRequest.prototype.open>) => {
      // The page is reusing the object. Drop the previous response, which would otherwise hide the new one.
      const previous = thisArg[substitute];
      if (previous !== undefined) {
        thisArg[substitute] = undefined;
        previous.abort();
        for (const prop of RESPONSE_PROPS) {
          Reflect.deleteProperty(thisArg, prop);
        }
      }
      thisArg[shouldPrune] = false;

      if (!matchXhrArgs(parsedProps, ...args)) {
        return Reflect.apply(target, thisArg, args);
      }

      thisArg[shouldPrune] = true;
      thisArg[requestHeaders] = [];
      thisArg[openArgs] = args;

      return Reflect.apply(target, thisArg, args);
    },
  });

  XMLHttpRequest.prototype.setRequestHeader = new Proxy(XMLHttpRequest.prototype.setRequestHeader, {
    apply: (target, thisArg: ExtendedXHR, args: Parameters<typeof XMLHttpRequest.prototype.setRequestHeader>) => {
      if (!thisArg[shouldPrune]) {
        return Reflect.apply(target, thisArg, args);
      }

      thisArg[requestHeaders].push(args);
      return Reflect.apply(target, thisArg, args);
    },
  });

  XMLHttpRequest.prototype.send = new Proxy(XMLHttpRequest.prototype.send, {
    apply: (target, thisArg: ExtendedXHR, args: Parameters<typeof XMLHttpRequest.prototype.send>) => {
      if (!thisArg[shouldPrune] || (stackRe !== null && !matchStack(stackRe))) {
        return Reflect.apply(target, thisArg, args);
      }

      // Create a substitute request to capture the response.
      const subsReq = new XMLHttpRequest();
      subsReq.addEventListener('readystatechange', async () => {
        // A dropped request that was still in flight gets here too, as abort() completes it with an empty response.
        if (subsReq.readyState !== XMLHttpRequest.DONE || thisArg[substitute] !== subsReq) {
          return;
        }

        // Read once: for JSON, Chromium parses the body again on every read, so a second read would return an
        // unpruned copy.
        const response = subsReq.response;
        const newProps: PropertyDescriptorMap & ThisType<typeof thisArg> = {
          readyState: { value: subsReq.readyState, writable: false },
          responseURL: { value: subsReq.responseURL, writable: false },
          status: { value: subsReq.status, writable: false },
          statusText: { value: subsReq.statusText, writable: false },
          response: { value: response, writable: false },
        };
        try {
          // responseXML might throw when accessed:
          // https://developer.mozilla.org/en-US/docs/Web/API/XMLHttpRequest/responseXML#exceptions
          newProps.responseXML = { value: subsReq.responseXML, writable: false };
        } catch {
          /* intentionally left empty */
        }
        try {
          // responseText might throw when accessed:
          // https://developer.mozilla.org/en-US/docs/Web/API/XMLHttpRequest/responseText#exceptions
          newProps.responseText = { value: subsReq.responseText, writable: false };
        } catch {
          /* intentionally left empty */
        }

        try {
          if (subsReq.responseType === '' || subsReq.responseType === 'text') {
            const obj = JSON.parse(subsReq.responseText);
            prune(obj);
            const stringified = JSON.stringify(obj);

            newProps.response = { value: stringified, writable: false };
            newProps.responseText = { value: stringified, writable: false };
          } else if (subsReq.responseType === 'arraybuffer') {
            // Assume UTF-8. JSON.parse will throw an error if our assumption is incorrect.
            const decoded = new TextDecoder().decode(response);
            const obj = JSON.parse(decoded);
            prune(obj);
            const reencoded = new TextEncoder().encode(JSON.stringify(obj)).buffer;

            newProps.response = { value: reencoded, writable: false };
          } else if (subsReq.responseType === 'blob') {
            // Assume UTF-8.
            const decoded = await response.text();
            const obj = JSON.parse(decoded);
            prune(obj);
            const reencoded = new Blob([JSON.stringify(obj)], { type: response.type });

            newProps.response = { value: reencoded, writable: false };
          } else if (subsReq.responseType === 'json') {
            // Prunes in place the object that newProps.response already holds.
            prune(response);
          } else {
            throw new Error(`Unsupported type: ${subsReq.responseType}`);
          }
        } catch (ex) {
          logger.error('Error parsing/pruning response', ex);
        }

        // The page may have opened the object again, which drops this request. This is checked after the await above.
        if (thisArg[substitute] !== subsReq) {
          return;
        }
        // Configurable, so that open() can remove them if the page reuses the object.
        for (const descriptor of Object.values(newProps)) {
          descriptor.configurable = true;
        }
        Object.defineProperties(thisArg, newProps);

        // Executing this from within setTimeout to accommodate clients that set event handlers after calling send.
        setTimeout(() => {
          if (thisArg[substitute] !== subsReq) {
            return;
          }
          thisArg.dispatchEvent(new Event('readystatechange'));
          // Like browsers, skip load and loadend if a readystatechange handler opened the object again, which drops
          // this request. Once load fires, loadend follows.
          if (thisArg[substitute] !== subsReq) {
            return;
          }
          thisArg.dispatchEvent(new Event('load'));
          thisArg.dispatchEvent(new Event('loadend'));
        }, 1);
      });

      nativeOpen.apply(subsReq, thisArg[openArgs]);

      for (const [name, value] of thisArg[requestHeaders]) {
        subsReq.setRequestHeader(name, value);
      }
      // Setting responseType on a synchronous request throws, even to its default, so only copy a changed value.
      // timeout is deliberately not copied: the page sees any failure of the substitute request as a load,
      // so a timeout would turn a slow response into an empty one.
      if (thisArg.responseType !== '') {
        subsReq.responseType = thisArg.responseType;
      }
      subsReq.withCredentials = thisArg.withCredentials;

      // Set before sending, as a synchronous request receives its response before send() returns.
      thisArg[substitute] = subsReq;
      try {
        nativeSend.apply(subsReq, args);
      } catch (ex) {
        logger.error('Error sending substitute request', ex);
        thisArg[substitute] = undefined;
        return Reflect.apply(target, thisArg, args);
      }
    },
  });

  // Header lookups go to the substitute request, which received the actual response.
  XMLHttpRequest.prototype.getResponseHeader = new Proxy(XMLHttpRequest.prototype.getResponseHeader, {
    apply: (target, thisArg: ExtendedXHR, args: Parameters<typeof XMLHttpRequest.prototype.getResponseHeader>) => {
      return Reflect.apply(target, thisArg[substitute] ?? thisArg, args);
    },
  });

  XMLHttpRequest.prototype.getAllResponseHeaders = new Proxy(XMLHttpRequest.prototype.getAllResponseHeaders, {
    apply: (target, thisArg: ExtendedXHR, args: Parameters<typeof XMLHttpRequest.prototype.getAllResponseHeaders>) => {
      return Reflect.apply(target, thisArg[substitute] ?? thisArg, args);
    },
  });
}
