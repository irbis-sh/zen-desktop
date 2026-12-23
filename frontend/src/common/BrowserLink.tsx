import { Browser } from '@wailsio/runtime';
import { ReactNode } from 'react';

export interface BrowserLinkProps {
  href: string;
  children?: ReactNode;
}

/**
 * An accessible link that opens a URL in the default browser via Browser.OpenURL.
 */
export function BrowserLink({ href, children }: BrowserLinkProps) {
  return (
    <a
      onClick={() => Browser.OpenURL(href)}
      tabIndex={0}
      role="button"
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          Browser.OpenURL(href);
        }
      }}
    >
      {children}
    </a>
  );
}
