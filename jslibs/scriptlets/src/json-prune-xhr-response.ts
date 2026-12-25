import { createPrune } from './helpers/jsonPrune';
import { createLogger } from './helpers/logger';
import { matchStack } from './helpers/matchStack';
import { parseRegexpFromString, parseRegexpLiteral } from './helpers/parseRegexp';
import { matchXhrArgs, ParsedPropsToMatch, parsePropsToMatch } from './helpers/request';

const logger = createLogger('json-prune-xhr-response');

// The page's request is sent as is. Only the getters that read its body are replaced, so abort(), timeouts, events
// and headers stay native.
export function jsonPruneXHRResponse(
  propsToRemove: string,
  requiredProps?: string,
  propsToMatch?: string,
  stack?: string,
): void {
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

  // Requests this rule matched. State is per call, as each filter rule calls this function and wraps the prototype
  // again. With shared state, one rule's open() would reset a request that another rule had matched.
  const matched = new WeakSet<XMLHttpRequest>();

  XMLHttpRequest.prototype.open = new Proxy(XMLHttpRequest.prototype.open, {
    apply: (target, thisArg: XMLHttpRequest, args: Parameters<typeof XMLHttpRequest.prototype.open>) => {
      // Native open() goes first: if it throws, the object keeps its previous response, which must stay pruned.
      const result = Reflect.apply(target, thisArg, args);
      if (matchXhrArgs(parsedProps, ...args)) {
        matched.add(thisArg);
      } else {
        matched.delete(thisArg);
      }
      return result;
    },
  });

  XMLHttpRequest.prototype.send = new Proxy(XMLHttpRequest.prototype.send, {
    apply: (target, thisArg: XMLHttpRequest, args: Parameters<typeof XMLHttpRequest.prototype.send>) => {
      if (stackRe !== null && matched.has(thisArg) && !matchStack(stackRe)) {
        matched.delete(thisArg);
      }
      return Reflect.apply(target, thisArg, args);
    },
  });

  wrapGetter('response', (target, thisArg) => {
    const response = Reflect.apply(target, thisArg, []);
    if (!matched.has(thisArg)) {
      return response;
    }
    // thisArg.DONE rather than XMLHttpRequest.DONE: a page may replace the global with a wrapper that lacks it.
    if (thisArg.readyState !== thisArg.DONE) {
      // A small body often arrives whole before the request is done. A page that reads it in parts, keeping an
      // offset, would take the unpruned body and then skip the shorter pruned one. Showing no text until the end
      // gives such pages the whole pruned body at once.
      return typeof response === 'string' ? '' : response;
    }
    // Not cached: pages read a response once or twice, and a cache would have to follow abort() and reuse.
    return pruneResponse(response, thisArg.responseType, prune);
  });

  wrapGetter('responseText', (target, thisArg) => {
    // For text, response and responseText are the same value. For other types, responseText throws.
    // Reading response runs every rule's getter, so a request several rules match is pruned by all of them.
    if (matched.has(thisArg) && (thisArg.responseType === '' || thisArg.responseType === 'text')) {
      return thisArg.response;
    }
    return Reflect.apply(target, thisArg, []);
  });
}

function wrapGetter(
  prop: 'response' | 'responseText',
  apply: (target: () => unknown, thisArg: XMLHttpRequest) => unknown,
): void {
  const descriptor = Object.getOwnPropertyDescriptor(XMLHttpRequest.prototype, prop)!;
  Object.defineProperty(XMLHttpRequest.prototype, prop, {
    ...descriptor,
    get: new Proxy(descriptor.get!, { apply }),
  });
}

function pruneResponse(
  response: unknown,
  responseType: XMLHttpRequestResponseType,
  prune: ReturnType<typeof createPrune>,
): unknown {
  // An aborted or failed request ends with an empty body. Parsing it would log an error on every read.
  if (response === '' || response === null) {
    return response;
  }
  try {
    switch (responseType) {
      case '':
      case 'text': {
        const obj = JSON.parse(response as string);
        prune(obj);
        return JSON.stringify(obj);
      }
      case 'json':
        prune(response);
        return response;
      case 'arraybuffer': {
        // Assume UTF-8. With fatal set, other encodings throw rather than come back with replaced characters.
        const obj = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(response as ArrayBuffer));
        prune(obj);
        return new TextEncoder().encode(JSON.stringify(obj)).buffer;
      }
      default:
        // A getter must return at once, and a blob can only be read asynchronously.
        return response;
    }
  } catch (ex) {
    logger.error('Error parsing/pruning response', ex);
    return response;
  }
}
