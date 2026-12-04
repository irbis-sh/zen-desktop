import { expect, jest, test, beforeAll, afterEach } from '@jest/globals';

import { jsonPruneXHRResponse } from './json-prune-xhr-response';

describe('json-prune-xhr-response', () => {
  let originalOpen: typeof XMLHttpRequest.prototype.open;
  let originalSend: typeof XMLHttpRequest.prototype.send;
  let originalGetResponseHeader: typeof XMLHttpRequest.prototype.getResponseHeader;
  let originalGetAllResponseHeaders: typeof XMLHttpRequest.prototype.getAllResponseHeaders;

  beforeAll(() => {
    originalOpen = XMLHttpRequest.prototype.open;
    originalSend = XMLHttpRequest.prototype.send;
    originalGetResponseHeader = XMLHttpRequest.prototype.getResponseHeader;
    originalGetAllResponseHeaders = XMLHttpRequest.prototype.getAllResponseHeaders;
  });

  afterEach(() => {
    XMLHttpRequest.prototype.open = originalOpen;
    XMLHttpRequest.prototype.send = originalSend;
    XMLHttpRequest.prototype.getResponseHeader = originalGetResponseHeader;
    XMLHttpRequest.prototype.getAllResponseHeaders = originalGetAllResponseHeaders;
  });

  test('prunes text response', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.send();

    xhr.onreadystatechange = () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      const expectedResponse = JSON.stringify({ a: 123 });
      expect(xhr.response).toBe(expectedResponse);
      expect(xhr.responseText).toBe(expectedResponse);
      done();
    };
  });

  test('prunes arraybuffer response', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'arraybuffer';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      const expectedResponse = JSON.stringify({ a: 123 });
      expect(Object.prototype.toString.call(xhr.response)).toBe('[object ArrayBuffer]');
      const decodedResponse = new TextDecoder().decode(xhr.response);
      expect(decodedResponse).toBe(expectedResponse);
      done();
    });
  });

  test('leaves non-JSON arraybuffer response intact', (done) => {
    const expectedResponse = 'hey there';

    setupFakeServer(expectedResponse);

    jsonPruneXHRResponse('hey');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'arraybuffer';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      const decoded = new TextDecoder().decode(xhr.response);
      expect(decoded).toBe(expectedResponse);
      done();
    });
  });

  test('prunes blob response', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'blob';
    xhr.send();

    xhr.addEventListener('readystatechange', async () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      const decoded = await xhr.response.text();
      expect(decoded).toBe(JSON.stringify({ a: 123 }));
      expect(xhr.response.type).toBe('application/json');
      done();
    });
  });

  test('leaves non-JSON blob response intact', (done) => {
    const expectedResponse = 'hey there';

    setupFakeServer(expectedResponse);

    jsonPruneXHRResponse('hey');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'blob';
    xhr.send();

    xhr.addEventListener('readystatechange', async () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      const decoded = await xhr.response.text();
      expect(decoded).toBe(expectedResponse);
      done();
    });
  });

  test('prunes json response', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'json';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      expect(xhr.response).toEqual({ a: 123 });
      done();
    });
  });

  test('prunes a synchronous request', () => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test', false);
    xhr.send();

    expect(xhr.responseText).toBe(JSON.stringify({ a: 123 }));
  });

  test("doesn't prune response on a non-matching domain name", (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b', '', 'example.org');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'https://example.net');
    xhr.responseType = 'json';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      expect(xhr.response).toEqual({ a: 123, b: 123 });
      done();
    });
  });

  test('prunes response on a matching domain name', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b', '', 'example.org');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'https://example.org');
    xhr.responseType = 'json';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      expect(xhr.response).toEqual({ a: 123 });
      done();
    });
  });

  test('prunes deeply nested property', (done) => {
    setupFakeServer(
      JSON.stringify({
        a: {
          b: {
            c: {
              d: [{ remove: 123, keep: 321 }],
            },
          },
        },
      }),
    );

    jsonPruneXHRResponse('a.*.remove');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      expect(xhr.response).toBe(
        JSON.stringify({
          a: {
            b: {
              c: {
                d: [{ keep: 321 }],
              },
            },
          },
        }),
      );
      done();
    });
  });

  test("doesn't prune on a missing required property", (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b', 'c');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'json';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      expect(xhr.response).toEqual({ a: 123, b: 123 });
      done();
    });
  });

  test('prunes multiple properties', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123, c: 123 }));

    jsonPruneXHRResponse('a b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.responseType = 'json';
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }

      expect(xhr.response).toEqual({ c: 123 });
      done();
    });
  });

  test("sends the substitute request with the page's credentials setting", (done) => {
    setupFakeServer('{}');
    let sentWithCredentials = false;
    const send = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.send = function (this: XMLHttpRequest) {
      sentWithCredentials = this.withCredentials;
      send.call(this);
    };

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.withCredentials = true;
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      expect(sentWithCredentials).toBe(true);
      done();
    });
  });

  test('returns response headers of the substitute request', (done) => {
    setupFakeServer('{}', { 'content-type': 'application/json' });

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      expect(xhr.getResponseHeader('Content-Type')).toBe('application/json');
      expect(xhr.getAllResponseHeaders()).toBe('content-type: application/json\r\n');
      done();
    });
  });

  test('prunes the response of a reused request object', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }), { 'content-type': 'application/json' });

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    let loads = 0;
    xhr.addEventListener('load', () => {
      loads++;
      expect(xhr.responseText).toBe(JSON.stringify({ a: 123 }));
      if (loads === 2) {
        done();
        return;
      }

      xhr.open('GET', 'test');
      expect(xhr.getResponseHeader('Content-Type')).toBeNull();
      xhr.send();
    });
    xhr.open('GET', 'test');
    xhr.send();
  });

  test('drops the response of a request the page opened again while in flight', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));
    const abort = jest.spyOn(XMLHttpRequest.prototype, 'abort');

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    let loads = 0;
    xhr.addEventListener('load', () => {
      loads++;
    });
    xhr.open('GET', 'test');
    xhr.send();
    xhr.open('GET', 'test');
    // The fake server completes requests in send(), so this checks the call rather than a cancelled request.
    expect(abort).toHaveBeenCalledTimes(1);
    abort.mockRestore();
    xhr.send();

    setTimeout(() => {
      expect(loads).toBe(1);
      done();
    }, 50);
  });

  test('prunes a request matched by one of several rules', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('a', '', 'url:/a');
    jsonPruneXHRResponse('b', '', 'url:/b');

    const xhr = new XMLHttpRequest();
    xhr.addEventListener('load', () => {
      expect(xhr.responseText).toBe(JSON.stringify({ a: 123 }));
      done();
    });
    xhr.open('GET', '/b');
    xhr.send();
  });

  test('applies every rule that matches a request', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123, c: 123 }), { 'content-type': 'application/json' });

    jsonPruneXHRResponse('a');
    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    xhr.addEventListener('load', () => {
      expect(xhr.responseText).toBe(JSON.stringify({ c: 123 }));
      expect(xhr.getResponseHeader('Content-Type')).toBe('application/json');
      done();
    });
    xhr.open('GET', 'test');
    xhr.send();
  });

  test("doesn't fire load for a request the page opened again in its readystatechange handler", (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    let reopened = false;
    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE || reopened) {
        return;
      }
      reopened = true;
      xhr.open('GET', 'test');
      xhr.send();
    });
    const loads: string[] = [];
    xhr.addEventListener('load', () => {
      loads.push(xhr.responseText);
    });
    xhr.open('GET', 'test');
    xhr.send();

    setTimeout(() => {
      expect(loads).toEqual([JSON.stringify({ a: 123 })]);
      done();
    }, 50);
  });

  test('fires loadend for a request the page opened again in its load handler', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b');

    const xhr = new XMLHttpRequest();
    let loads = 0;
    xhr.addEventListener('load', () => {
      loads++;
      if (loads === 1) {
        xhr.open('GET', 'test');
        xhr.send();
      }
    });
    let loadends = 0;
    xhr.addEventListener('loadend', () => {
      loadends++;
    });
    xhr.open('GET', 'test');
    xhr.send();

    setTimeout(() => {
      expect(loads).toBe(2);
      expect(loadends).toBe(2);
      done();
    }, 50);
  });

  test('leaves a reused request object alone if the next request does not match', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b', '', 'url:ads');

    const xhr = new XMLHttpRequest();
    let loads = 0;
    xhr.addEventListener('readystatechange', () => {
      if (xhr.readyState !== XMLHttpRequest.DONE) {
        return;
      }
      loads++;
      if (loads === 1) {
        expect(xhr.responseText).toBe(JSON.stringify({ a: 123 }));
        xhr.open('GET', 'content');
        xhr.send();
        return;
      }

      expect(xhr.responseText).toBe(JSON.stringify({ a: 123, b: 123 }));
      done();
    });
    xhr.open('GET', 'ads');
    xhr.send();
  });

  test('prunes response if the stack matches the caller', (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b', '', '', 'loadAds');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    function loadAds() {
      xhr.send();
    }
    loadAds();

    xhr.addEventListener('readystatechange', () => {
      expect(xhr.response).toBe(JSON.stringify({ a: 123 }));
      done();
    });
  });

  test("doesn't prune response if the stack doesn't match", (done) => {
    setupFakeServer(JSON.stringify({ a: 123, b: 123 }));

    jsonPruneXHRResponse('b', '', '', 'loadAds');

    const xhr = new XMLHttpRequest();
    xhr.open('GET', 'test');
    xhr.send();

    xhr.addEventListener('readystatechange', () => {
      expect(xhr.response).toBe(JSON.stringify({ a: 123, b: 123 }));
      done();
    });
  });
});

// setupFakeServer answers each request in the responseType it was sent with. Like Chromium, it decodes the body
// again on every read of response. Headers are served only for requests that were sent, so header tests fail
// unless lookups on the page's request reach the substitute request.
function setupFakeServer(body: string, headers: Record<string, string> = {}): void {
  const sent = new WeakSet<XMLHttpRequest>();
  const synchronous = new WeakSet<XMLHttpRequest>();
  const nativeOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (this: XMLHttpRequest, ...args: [string, string, boolean?]) {
    if (args.length >= 3 && !args[2]) {
      synchronous.add(this);
    } else {
      synchronous.delete(this);
    }
    return Reflect.apply(nativeOpen, this, args);
  } as typeof XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.send = function (this: XMLHttpRequest) {
    sent.add(this);
    Object.defineProperties(this, {
      readyState: { value: XMLHttpRequest.DONE },
      response: { get: () => encode(body, this.responseType) },
      responseText: { value: body },
    });
    // Like browsers, a synchronous request completes before send() returns.
    if (synchronous.has(this)) {
      this.dispatchEvent(new Event('readystatechange'));
    } else {
      setTimeout(() => this.dispatchEvent(new Event('readystatechange')), 1);
    }
  };
  XMLHttpRequest.prototype.getResponseHeader = function (this: XMLHttpRequest, name: string) {
    return sent.has(this) ? (headers[name.toLowerCase()] ?? null) : null;
  };
  XMLHttpRequest.prototype.getAllResponseHeaders = function (this: XMLHttpRequest) {
    if (!sent.has(this)) {
      return '';
    }
    return Object.entries(headers)
      .map(([name, value]) => `${name}: ${value}\r\n`)
      .join('');
  };
}

function encode(body: string, responseType: XMLHttpRequestResponseType): any {
  switch (responseType) {
    case 'arraybuffer':
      return new TextEncoder().encode(body).buffer;
    case 'blob':
      return new Blob([body], { type: 'application/json' });
    case 'json':
      return JSON.parse(body);
    default:
      return body;
  }
}
