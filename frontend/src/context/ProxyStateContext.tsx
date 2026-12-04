import { Events } from '@wailsio/runtime';
import i18n from 'i18next';
import { createContext, useContext, ReactNode, useEffect, useState } from 'react';
import { Trans } from 'react-i18next';

import { BrowserLink } from '@/common/BrowserLink';
import { AppToaster } from '@/common/toaster';
import { ProxyState } from '@/types';
import { GetProxyRunning, ProxyEventsReady } from 'wails/app/app';

const PROXY_CHANNEL = 'proxy:action';
const LINUX_PROXY_GUIDE_URL = 'https://docs.irbis.sh/docs/zen/how-to/proxy-linux/';
const CA_TRUST_GUIDE_URL = 'https://docs.irbis.sh/docs/zen/how-to/ca-trust-linux/';

enum ProxyActionKind {
  Starting = 'starting',
  Started = 'started',
  StartError = 'startError',
  Stopping = 'stopping',
  Stopped = 'stopped',
  StopError = 'stopError',
  UnsupportedDE = 'unsupportedDE',
  CASystemTrustUnavailable = 'caSystemTrustUnavailable',
}

interface ProxyAction {
  kind: ProxyActionKind;
  error?: string;
}

type ProxyStateContextType = {
  proxyState: ProxyState;
  isProxyRunning: boolean;
};

const ProxyStateContext = createContext<ProxyStateContextType | undefined>(undefined);

export function ProxyStateProvider({ children }: { children: ReactNode }) {
  const [proxyState, setProxyState] = useState<ProxyState>('off');

  useEffect(() => {
    let disposed = false;
    let useSnapshot = true;
    const cancel = Events.On(PROXY_CHANNEL, ({ data: action }: { data: ProxyAction }) => {
      if (action.kind !== ProxyActionKind.UnsupportedDE && action.kind !== ProxyActionKind.CASystemTrustUnavailable) {
        useSnapshot = false;
      }
      switch (action.kind) {
        case ProxyActionKind.Starting:
          setProxyState('loading');
          break;
        case ProxyActionKind.Started:
          setProxyState('on');
          break;
        case ProxyActionKind.StartError:
          AppToaster.show({
            message: i18n.t('startStopButton.startError', { error: action.error }),
            intent: 'danger',
          });
          setProxyState('on'); // Keep Stop available if startup partially succeeded.
          break;
        case ProxyActionKind.Stopping:
          setProxyState('loading');
          break;
        case ProxyActionKind.Stopped:
          setProxyState('off');
          break;
        case ProxyActionKind.StopError:
          AppToaster.show({
            message: i18n.t('startStopButton.stopError', { error: action.error }),
            intent: 'danger',
          });
          setProxyState('off');
          break;
        case ProxyActionKind.UnsupportedDE:
          AppToaster.show({
            message: (
              <div>
                <Trans
                  i18nKey="startStopButton.unsupportedDEGuide"
                  components={{
                    'guide-link': <BrowserLink href={LINUX_PROXY_GUIDE_URL} />,
                    br: <br />,
                  }}
                />
              </div>
            ),
            intent: 'warning',
          });
          break;
        case ProxyActionKind.CASystemTrustUnavailable:
          // Sticky (timeout: 0): this can fire into a hidden window on autostart,
          // and the degraded state it warns about persists until the user acts.
          // The fixed key updates the existing toast on repeat starts instead of stacking.
          AppToaster.show(
            {
              message: (
                <div>
                  <Trans
                    i18nKey="startStopButton.caSystemTrustUnavailableGuide"
                    components={{
                      'guide-link': <BrowserLink href={CA_TRUST_GUIDE_URL} />,
                      br: <br />,
                    }}
                  />
                </div>
              ),
              intent: 'warning',
              timeout: 0,
            },
            'ca-system-trust-unavailable',
          );
          break;

        default:
          console.log('unknown proxy action', action);
      }
    });

    // Strict Mode cleans up its first setup before the startup buffer is released.
    void Promise.resolve()
      .then(async () => {
        if (disposed) return;
        await ProxyEventsReady();
        if (disposed || !useSnapshot) return;
        const running = await GetProxyRunning();
        if (!disposed && useSnapshot) setProxyState(running ? 'on' : 'off');
      })
      .catch((error) => {
        if (!disposed) console.error('sync proxy state', error);
      });

    return () => {
      disposed = true;
      cancel();
    };
  }, []);

  const isProxyRunning = proxyState === 'on' || proxyState === 'loading';

  const contextValue = {
    proxyState,
    isProxyRunning,
  };

  return <ProxyStateContext value={contextValue}>{children}</ProxyStateContext>;
}

export function useProxyState() {
  const context = useContext(ProxyStateContext);
  if (context === undefined) {
    throw new Error('useProxyState must be used within a ProxyStateProvider');
  }
  return context;
}
