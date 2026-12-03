import { expect, jest, test, describe, beforeEach, afterEach } from '@jest/globals';

import { preventFetch } from './prevent-fetch';

describe('prevent-fetch', () => {
  let fetchRepl: ReturnType<typeof jest.fn>;
  let originalFetch: typeof fetch;

  beforeEach(() => {
    originalFetch = window.fetch;
    fetchRepl = jest.fn();
    // @ts-ignore
    fetch = fetchRepl;
  });

  afterEach(() => {
    // @ts-ignore
    fetch = originalFetch;
  });

  test('prevents a request if called with "*"', async () => {
    preventFetch('*');

    await fetch('example.org');
    expect(fetchRepl).not.toHaveBeenCalled();
  });

  test('prevents a request on a matching domain name', async () => {
    preventFetch('example.org');

    await fetch('example.org');
    expect(fetchRepl).not.toHaveBeenCalled();
  });

  test("doesn't prevent a request on a non-matching domain name", async () => {
    preventFetch('example.org');

    await fetch('example.com');
    expect(fetchRepl).toHaveBeenCalled();
  });

  test('prevents a request on a matching method', async () => {
    preventFetch('example.org method:GET');

    await fetch('example.org', { method: 'GET' });
    expect(fetchRepl).not.toHaveBeenCalled();
  });

  test('prevents a request on a matching url segment', async () => {
    preventFetch('adsbygoogle.js');

    await fetch('https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js');
    expect(fetchRepl).not.toHaveBeenCalled();
  });

  test("doesn't prevent a request if called without propsToMatch", async () => {
    // @ts-ignore
    preventFetch();

    await fetch('example.org');
    expect(fetchRepl).toHaveBeenCalled();
  });

  test("doesn't prevent a request if propsToMatch is invalid", async () => {
    preventFetch('method:');

    await fetch('example.org');
    expect(fetchRepl).toHaveBeenCalled();
  });

  test("doesn't prevent a request if propsToMatch uses an unsupported key", async () => {
    preventFetch('body:/adData/ url:/api/');

    await fetch('https://example.org/api/');
    expect(fetchRepl).toHaveBeenCalled();
  });

  test('prevents a request on a matching URL with a scheme', async () => {
    preventFetch('https://pagead2.googlesyndication.com');

    await fetch('https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js');
    expect(fetchRepl).not.toHaveBeenCalled();
  });

  test('prevents a request if responseType is empty', async () => {
    preventFetch('*', 'emptyObj', '');

    const response = await fetch('example.org');
    expect(fetchRepl).not.toHaveBeenCalled();
    expect(response.type).toBe('basic');
  });

  test('gives the response a string URL for an undefined request URL', async () => {
    preventFetch('*');

    // @ts-ignore
    const response = await fetch(undefined);
    expect(fetchRepl).not.toHaveBeenCalled();
    expect(response.url).toBe('undefined');
  });

  test('generates a response body according to the passed responseBodyType', async () => {
    preventFetch('*', 'emptyObj');

    const response = await fetch('example.org');
    expect(await response.text()).toBe('{}');
    expect(response.headers.get('content-type')).toBe('application/json');
    expect(response.headers.get('content-length')).toBe('{}'.length.toString());
  });

  test('generates an opaque response if responseType is set to opaque', async () => {
    preventFetch('*', 'emptyObj', 'opaque');

    const response = await fetch('example.org');
    expect(response.type).toBe('opaque');
    expect(response.url).toBe('');
    expect(response.status).toBe(0);
    expect(response.statusText).toBe('');
    expect(response.body).toBe(null);
    expect(response.headers.get('content-type')).toBe(null);
    expect(response.headers.get('content-length')).toBe(null);
  });
});
