import { Events } from '@wailsio/runtime';
import { useEffect, useState } from 'react';

import { GetDNSStatus } from 'wails/app/app';
import type * as resolver from 'wails/dns/resolver/models';

/**
 * The modes are the values of resolver.StatusMode in internal/dns/resolver. An empty mode means no resolver runs.
 */
export function useDNSStatus() {
  const [status, setStatus] = useState<resolver.Status | null>(null);

  useEffect(() => {
    let gotEvent = false;
    const cancel = Events.On('dns:status', ({ data: status }: { data: resolver.Status }) => {
      gotEvent = true;
      setStatus(status);
    });
    (async () => {
      const status = await GetDNSStatus();
      // An event that arrived while this call was on its way is newer.
      if (!gotEvent) {
        setStatus(status);
      }
    })();
    return () => {
      gotEvent = true;
      cancel();
    };
  }, []);

  return status;
}
