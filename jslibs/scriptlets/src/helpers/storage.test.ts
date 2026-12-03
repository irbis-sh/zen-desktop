import { describe, expect, test } from '@jest/globals';

import { validateUntrustedStorageValue } from './storage';

describe('validateUntrustedStorageValue', () => {
  test.each(['0', '32767'])('accepts integer %s', (value) => {
    expect(validateUntrustedStorageValue(value)).toBe(value);
  });

  test.each(['32768', '-1', '1.5', '0x7fff', '1e3', '1 ', '0<img src=x onerror=alert(1)>'])('rejects %s', (value) => {
    expect(() => validateUntrustedStorageValue(value)).toThrow();
  });
});
