import { parseRegexpLiteral, parseRegexpFromString } from '../parseRegexp';

export type RequestProp = (typeof REQUEST_PROPS)[number];
export type ParsedPropsToMatch = Partial<Record<RequestProp, string | RegExp>>;

const REQUEST_PROPS = [
  'url',
  'method',
  'credentials',
  'cache',
  'redirect',
  'referrer',
  'referrerPolicy',
  'integrity',
  'mode',
] as const;

// Request properties that upstream lists use but Zen can't match yet. A rule using one is rejected rather than
// run without the condition, which would make it match more requests than its author intended.
const UNSUPPORTED_PROPS = ['body', 'headers', 'keepalive', 'signal'];

export function parsePropsToMatch(propsToMatch: string): ParsedPropsToMatch {
  if (propsToMatch === '' || propsToMatch === '*') {
    return {};
  }

  const res: ParsedPropsToMatch = {};
  const segments = propsToMatch.split(' ');
  for (const segment of segments) {
    if (segment === '') {
      // A stray space would otherwise become a URL pattern that matches every request.
      continue;
    }
    if (UNSUPPORTED_PROPS.some((prop) => segment.startsWith(`${prop}:`))) {
      throw new Error(`Unsupported segment: "${segment}"`);
    }

    // A segment that doesn't start with a known key is a bare URL pattern, such as https://example.com.
    const key = REQUEST_PROPS.find((prop) => segment.startsWith(`${prop}:`));
    if (key === undefined) {
      res.url = parseUrlPattern(segment);
      continue;
    }

    const value = segment.slice(key.length + 1);
    if (value === '') {
      throw new Error(`Invalid segment: "${segment}"`);
    }

    res[key] = key === 'url' ? parseUrlPattern(value) : parseRegexpLiteral(value) || value;
  }

  return res;
}

export function matchFetchArgs(props: ParsedPropsToMatch, requestArgs: Parameters<typeof window.fetch>): boolean {
  let request: (Request | RequestInit) & { url: string };
  if (requestArgs[0] instanceof Request) {
    request = requestArgs[0];
  } else if (requestArgs[1] !== undefined) {
    request = {
      ...requestArgs[1],
      url: String(requestArgs[0]),
    };
  } else {
    request = {
      url: String(requestArgs[0]),
    };
  }

  for (const prop of Object.keys(props) as RequestProp[]) {
    if (request[prop] === undefined || !matchProp(props[prop]!, request[prop])) {
      return false;
    }
  }

  return true;
}

export function matchXhrArgs(
  props: ParsedPropsToMatch,
  ...args: Parameters<typeof XMLHttpRequest.prototype.open>
): boolean {
  const request: Partial<Record<RequestProp, string>> = {
    method: args[0],
    url: String(args[1]),
    // Other arguments are skipped intentionally.
  };

  for (const prop of Object.keys(props) as RequestProp[]) {
    if (request[prop] === undefined || !matchProp(props[prop]!, request[prop])) {
      return false;
    }
  }

  return true;
}

function parseUrlPattern(pattern: string): RegExp | string {
  return parseRegexpLiteral(pattern) || parseRegexpFromString(pattern) || pattern;
}

function matchProp(prop: string | RegExp, value: string): boolean {
  if (typeof prop === 'string') {
    return prop === value;
  }
  // With the g or y flag, test() starts from where the last match ended, so an identical request could fail to match.
  prop.lastIndex = 0;
  return prop.test(value);
}
