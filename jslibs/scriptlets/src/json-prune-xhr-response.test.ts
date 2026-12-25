import { expect, test, beforeAll, beforeEach, afterEach } from '@jest/globals';

import { jsonPruneXHRResponse } from './json-prune-xhr-response';

const BODY = JSON.stringify({ a: 123, b: 123 });
const PRUNED_BODY = JSON.stringify({ a: 123 });

describe('json-prune-xhr-response', () => {
  const descriptors = new Map<string, PropertyDescriptor>();

  beforeAll(() => {
    for (const prop of ['open', 'send', 'readyState', 'response', 'responseText']) {
      descriptors.set(prop, Object.getOwnPropertyDescriptor(XMLHttpRequest.prototype, prop)!);
    }
  });

  beforeEach(() => {
    mockXHR();
  });

  afterEach(() => {
    for (const [prop, descriptor] of descriptors) {
      Object.defineProperty(XMLHttpRequest.prototype, prop, descriptor);
    }
  });

  test.each(['', 'text', 'json', 'arraybuffer'] as const)('prunes a response of type "%s"', async (responseType) => {
    jsonPruneXHRResponse('b');

    const xhr = await get(url(BODY), responseType);

    expect(readBody(xhr)).toBe(PRUNED_BODY);
  });

  test('prunes the response and responseText of a text response alike', async () => {
    jsonPruneXHRResponse('b');

    const xhr = await get(url(BODY));

    expect(xhr.response).toBe(PRUNED_BODY);
    expect(xhr.responseText).toBe(PRUNED_BODY);
  });

  test('leaves blob response unpruned', async () => {
    jsonPruneXHRResponse('b');

    const xhr = await get(url(BODY), 'blob');

    expect(await xhr.response.text()).toBe(BODY);
  });

  test('leaves non-JSON arraybuffer response intact', async () => {
    jsonPruneXHRResponse('hey');

    const xhr = await get(url('hey there'), 'arraybuffer');

    expect(new TextDecoder().decode(xhr.response)).toBe('hey there');
  });

  test('prunes a synchronous request', () => {
    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', url(BODY), false);
    xhr.send();

    expect(xhr.responseText).toBe(PRUNED_BODY);
  });

  test("doesn't prune response on a non-matching domain name", async () => {
    jsonPruneXHRResponse('b', '', 'example.org');

    const xhr = await get(url(BODY), 'json');

    expect(xhr.response).toEqual({ a: 123, b: 123 });
  });

  test('prunes response on a matching domain name', async () => {
    jsonPruneXHRResponse('b', '', 'example.com');

    const xhr = await get(url(BODY), 'json');

    expect(xhr.response).toEqual({ a: 123 });
  });

  test('prunes deeply nested property', async () => {
    jsonPruneXHRResponse('a.*.remove');

    const xhr = await get(url(JSON.stringify({ a: { b: { c: { d: [{ remove: 123, keep: 321 }] } } } })));

    expect(xhr.response).toBe(JSON.stringify({ a: { b: { c: { d: [{ keep: 321 }] } } } }));
  });

  test("doesn't prune on a missing required property", async () => {
    jsonPruneXHRResponse('b', 'c');

    const xhr = await get(url(BODY), 'json');

    expect(xhr.response).toEqual({ a: 123, b: 123 });
  });

  test('prunes multiple properties', async () => {
    jsonPruneXHRResponse('a b');

    const xhr = await get(url(JSON.stringify({ a: 123, b: 123, c: 123 })), 'json');

    expect(xhr.response).toEqual({ c: 123 });
  });

  test('prunes the response of a reused request object', async () => {
    jsonPruneXHRResponse('b');

    const xhr = await get(url(BODY));
    expect(xhr.responseText).toBe(PRUNED_BODY);
    xhr.open('GET', url(JSON.stringify({ b: 123, c: 123 })));
    xhr.send();
    await loadEnd(xhr);

    expect(xhr.responseText).toBe(JSON.stringify({ c: 123 }));
  });

  test('leaves a reused request object alone if the next request does not match', async () => {
    jsonPruneXHRResponse('b', '', 'url:ads=1');

    const xhr = await get(url(BODY, { ads: '1' }));
    expect(xhr.responseText).toBe(PRUNED_BODY);
    const body = JSON.stringify({ b: 123, c: 123 });
    xhr.open('GET', url(body));
    xhr.send();
    await loadEnd(xhr);

    expect(xhr.responseText).toBe(body);
  });

  test('keeps the response pruned if the page opens the object again and open() throws', async () => {
    jsonPruneXHRResponse('b', '', 'url:ads=1');

    const xhr = await get(url(BODY, { ads: '1' }));
    expect(() => xhr.open('GET', 'http://[invalid')).toThrow();

    expect(xhr.readyState).toBe(XMLHttpRequest.DONE);
    expect(xhr.responseText).toBe(PRUNED_BODY);
  });

  test('prunes a request made through a page wrapper of XMLHttpRequest', async () => {
    jsonPruneXHRResponse('b');
    const nativeXHR = XMLHttpRequest;
    // A wrapper without the static constants, such as XMLHttpRequest.DONE.
    window.XMLHttpRequest = function () {
      return new nativeXHR();
    } as unknown as typeof XMLHttpRequest;

    try {
      const xhr = await get(url(BODY));
      expect(xhr.responseText).toBe(PRUNED_BODY);
    } finally {
      window.XMLHttpRequest = nativeXHR;
    }
  });

  test('shows no text until the request is done', async () => {
    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    const loading: string[] = [];
    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState === XMLHttpRequest.LOADING) {
        loading.push(xhr.responseText);
      }
    });
    xhr.open('GET', url(BODY));
    xhr.send();
    await loadEnd(xhr);

    expect(loading).toEqual(['']);
    expect(xhr.responseText).toBe(PRUNED_BODY);
  });

  test('throws on responseText of a matched json request, like a native one', async () => {
    jsonPruneXHRResponse('b');

    const xhr = await get(url(BODY), 'json');

    expect(() => xhr.responseText).toThrow();
  });

  test('prunes a request matched by one of several rules', async () => {
    // The rule wrapped first matches, so responseText goes through the other rule's getters to reach it.
    jsonPruneXHRResponse('b', '', 'url:rule=b');
    jsonPruneXHRResponse('a', '', 'url:rule=a');

    const xhr = await get(url(BODY, { rule: 'b' }));

    expect(xhr.responseText).toBe(PRUNED_BODY);
  });

  test.each(['', 'json', 'arraybuffer'] as const)(
    'applies every rule that matches a request of type "%s"',
    async (responseType) => {
      jsonPruneXHRResponse('a');
      jsonPruneXHRResponse('b');

      const xhr = await get(url(JSON.stringify({ a: 123, b: 123, c: 123 })), responseType);

      expect(readBody(xhr)).toBe(JSON.stringify({ c: 123 }));
    },
  );

  test('prunes response if the stack matches the caller', async () => {
    jsonPruneXHRResponse('b', '', '', 'loadAds');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', url(BODY));
    function loadAds() {
      xhr.send();
    }
    loadAds();
    await loadEnd(xhr);

    expect(xhr.response).toBe(PRUNED_BODY);
  });

  test("doesn't prune response if the stack doesn't match", async () => {
    jsonPruneXHRResponse('b', '', '', 'loadAds');

    const xhr = await get(url(BODY));

    expect(xhr.response).toBe(BODY);
  });
});

// mockXHR stands in for the browser's XMLHttpRequest members that the scriptlet wraps or reads. Like the browser's,
// they live on the prototype. send() answers with the body parameter of the URL, passing through LOADING with the
// whole body before DONE. A synchronous request completes before send() returns.
function mockXHR(): void {
  const { UNSENT, OPENED, LOADING, DONE } = XMLHttpRequest;
  const requests = new WeakMap<XMLHttpRequest, { url: URL; async: boolean; readyState: number }>();
  const text = (xhr: XMLHttpRequest) => {
    const request = requests.get(xhr);
    return request !== undefined && request.readyState >= LOADING ? request.url.searchParams.get('body')! : '';
  };

  Object.defineProperties(XMLHttpRequest.prototype, {
    open: {
      value(this: XMLHttpRequest, _method: string, url: string, async = true) {
        // new URL() throws on an invalid URL, as open() does.
        requests.set(this, { url: new URL(url, location.href), async, readyState: OPENED });
      },
    },
    send: {
      value(this: XMLHttpRequest) {
        const request = requests.get(this)!;
        const respond = () => {
          for (const readyState of [LOADING, DONE]) {
            request.readyState = readyState;
            this.dispatchEvent(new Event('readystatechange'));
          }
          this.dispatchEvent(new Event('loadend'));
        };
        if (request.async) {
          setTimeout(respond);
        } else {
          respond();
        }
      },
    },
    readyState: {
      get(this: XMLHttpRequest) {
        return requests.get(this)?.readyState ?? UNSENT;
      },
    },
    response: {
      get(this: XMLHttpRequest) {
        if (this.responseType === '' || this.responseType === 'text') {
          return text(this);
        }
        if (this.readyState !== DONE) {
          return null;
        }
        switch (this.responseType) {
          case 'json':
            // Parsed again on every read, as in Chromium.
            return JSON.parse(text(this));
          case 'arraybuffer':
            return new TextEncoder().encode(text(this)).buffer;
          default:
            return new Blob([text(this)]);
        }
      },
    },
    responseText: {
      get(this: XMLHttpRequest) {
        if (this.responseType !== '' && this.responseType !== 'text') {
          throw new DOMException('responseType is not text', 'InvalidStateError');
        }
        return text(this);
      },
    },
  });
}

// url returns a URL that the mock answers with body.
function url(body: string, params: Record<string, string> = {}): string {
  return `https://example.com/?${new URLSearchParams({ body, ...params })}`;
}

async function get(url: string, responseType: XMLHttpRequestResponseType = ''): Promise<XMLHttpRequest> {
  const xhr = new XMLHttpRequest();
  xhr.open('GET', url);
  xhr.responseType = responseType;
  xhr.send();
  await loadEnd(xhr);
  return xhr;
}

function loadEnd(xhr: XMLHttpRequest): Promise<void> {
  return new Promise((resolve) => xhr.addEventListener('loadend', () => resolve(), { once: true }));
}

// readBody returns the response body as text, whatever the response type.
function readBody(xhr: XMLHttpRequest): string {
  switch (xhr.responseType) {
    case 'json':
      return JSON.stringify(xhr.response);
    case 'arraybuffer':
      return new TextDecoder().decode(xhr.response);
    default:
      return xhr.responseText;
  }
}
