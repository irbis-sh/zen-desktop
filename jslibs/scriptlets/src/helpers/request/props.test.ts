import { describe, expect, test } from '@jest/globals';

import { matchXhrArgs, parsePropsToMatch } from './props';

describe('parsePropsToMatch', () => {
  test('keeps colons in values', () => {
    const props = parsePropsToMatch('url:https://example.com/ads method:/post/i');

    expect(props.url).toEqual(/https:\/\/example\.com\/ads/);
    expect(props.method).toEqual(/post/i);
  });

  test('parses a regular expression with a colon', () => {
    const props = parsePropsToMatch('url:/^https?:\\/\\/example\\.com/');

    expect(props.url).toEqual(/^https?:\/\/example\.com/);
  });

  test('treats a bare URL with a scheme as a URL pattern', () => {
    const props = parsePropsToMatch('https://example.com/ads');

    expect(props.url).toEqual(/https:\/\/example\.com\/ads/);
  });

  test('treats a segment with an unknown key as a URL pattern', () => {
    const props = parsePropsToMatch('foo:bar');

    expect(props).toEqual({ url: /foo:bar/ });
  });

  test('throws on an unsupported upstream key', () => {
    expect(() => parsePropsToMatch('body:/adData/ url:/api/')).toThrow();
  });

  test('skips empty segments', () => {
    const props = parsePropsToMatch('url:example.com  method:POST ');

    expect(props).toEqual({ url: /example\.com/, method: 'POST' });
  });

  test('throws on a known key without a value', () => {
    expect(() => parsePropsToMatch('method:')).toThrow();
  });
});

describe('matchXhrArgs', () => {
  test('matches repeated requests with a global pattern', () => {
    const props = parsePropsToMatch('url:/ads/g');

    expect(matchXhrArgs(props, 'GET', 'https://example.com/ads', true)).toBe(true);
    expect(matchXhrArgs(props, 'GET', 'https://example.com/ads', true)).toBe(true);
  });
});
