import { Button } from '@blueprintjs/core';
import { Events } from '@wailsio/runtime';
import { useEffect } from 'react';
import { Trans, useTranslation } from 'react-i18next';

import { BrowserLink } from '@/common/BrowserLink';
import { AppToaster } from '@/common/toaster';
import { useProxyState } from '@/context/ProxyStateContext';
import { StartProxy, StopProxy } from 'wails/app/app';

import './index.css';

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

export function StartStopButton() {
  const { t } = useTranslation();
  const { proxyState, setProxyState } = useProxyState();

  useEffect(() => {
    const cancel = Events.On(PROXY_CHANNEL, ({ data: action }: { data: ProxyAction }) => {
      switch (action.kind) {
        case ProxyActionKind.Starting:
          setProxyState('loading');
          break;
        case ProxyActionKind.Started:
          setProxyState('on');
          break;
        case ProxyActionKind.StartError:
          AppToaster.show({
            message: t('startStopButton.startError', { error: action.error }),
            intent: 'danger',
          });
          setProxyState('on'); // Still worth it to give the option to shut down in case the error is recoverable.
          break;
        case ProxyActionKind.Stopping:
          setProxyState('loading');
          break;
        case ProxyActionKind.Stopped:
          setProxyState('off');
          break;
        case ProxyActionKind.StopError:
          AppToaster.show({
            message: t('startStopButton.stopError', { error: action.error }),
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

    return cancel;
  }, [t, setProxyState]);

  return (
    <Button
      onClick={proxyState === 'off' ? StartProxy : StopProxy}
      fill
      intent="primary"
      className="start-stop-btn"
      size="large"
      loading={proxyState === 'loading'}
    >
      {proxyState === 'off' ? t('startStopButton.start') : t('startStopButton.stop')}
    </Button>
  );
}
