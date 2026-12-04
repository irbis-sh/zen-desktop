import { afterEach, beforeEach, describe, expect, test } from '@jest/globals';

import { noTopics } from './no-topics';

describe('no-topics', () => {
  beforeEach(() => {
    Object.defineProperty(Document.prototype, 'browsingTopics', {
      configurable: true,
      value: () => Promise.resolve([{ topic: 1 }]),
    });
  });

  afterEach(() => {
    // @ts-ignore
    delete Document.prototype.browsingTopics;
  });

  test('resolves to an empty list of topics', async () => {
    noTopics();

    // @ts-ignore
    expect(await document.browsingTopics()).toEqual([]);
  });
});
