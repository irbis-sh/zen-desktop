import { createPrune } from './helpers/jsonPrune';
import { createLogger } from './helpers/logger';
import { matchStack } from './helpers/matchStack';
import { parseRegexpFromString, parseRegexpLiteral } from './helpers/parseRegexp';

const logger = createLogger('json-prune');

export function jsonPrune(propsToRemove: string, requiredProps?: string, stack?: string): void {
  if (typeof Proxy === 'undefined') {
    logger.warn('Proxy not available in this environment');
    return;
  }

  if (typeof propsToRemove !== 'string' || propsToRemove.length === 0) {
    logger.warn('propsToRemove should be a non-empty string');
    return;
  }

  const prune = createPrune(propsToRemove, requiredProps);
  const stackRe = typeof stack === 'string' ? parseRegexpLiteral(stack) || parseRegexpFromString(stack) : null;

  JSON.parse = new Proxy(JSON.parse, {
    apply: (target, thisArg, args) => {
      if (stackRe !== null && !matchStack(stackRe)) {
        return Reflect.apply(target, thisArg, args);
      }

      const obj = Reflect.apply(target, thisArg, args);
      prune(obj);
      return obj;
    },
  });

  if (typeof Response !== 'undefined') {
    Response.prototype.json = new Proxy(Response.prototype.json, {
      apply: async (target, thisArg, args) => {
        // Check before the await, while the page's frames are still on the stack.
        if (stackRe !== null && !matchStack(stackRe)) {
          return Reflect.apply(target, thisArg, args);
        }

        const obj = await Reflect.apply(target, thisArg, args);
        prune(obj);
        return obj;
      },
    });
  }
}
