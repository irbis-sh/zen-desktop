import { Icon, Switch } from '@blueprintjs/core';
import { Application, Events } from '@wailsio/runtime';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { errorMessage } from '@/common/errorMessage';
import { ThemeType, useTheme } from '@/common/ThemeManager';
import { useProxyState } from '@/context/ProxyStateContext';
import { ProxyState } from '@/types';
import { IsProxyRunning, ShowWindow, StartProxy, StopProxy } from 'wails/app/app';
import { Disable, Enable, IsEnabled } from 'wails/autostart/manager';

import './index.css';

// The panel state after each proxy event that is not an error.
const STATE_AFTER: Record<string, ProxyState> = {
  starting: 'loading',
  started: 'on',
  stopping: 'loading',
  stopped: 'off',
};

/** The panel under the menu bar item. */
export function TrayPanel() {
  const { t } = useTranslation();
  const { effectiveTheme } = useTheme();
  const { proxyState, setProxyState } = useProxyState();
  const [error, setError] = useState('');
  const [autostart, setAutostart] = useState<boolean | null>(null);

  useEffect(() => {
    const sync = () =>
      IsProxyRunning()
        .then((running) => setProxyState(running ? 'on' : 'off'))
        .catch(() => {});
    void sync();
    IsEnabled()
      .then(setAutostart)
      .catch(() => {});

    return Events.On('proxy:action', ({ data }: { data: { kind: string; error?: string } }) => {
      if (data.kind.endsWith('Error')) {
        // A failed start or stop can leave the proxy in either state.
        setError(data.error ?? '');
        void sync();
      } else if (STATE_AFTER[data.kind]) {
        setProxyState(STATE_AFTER[data.kind]);
        setError('');
      }
    });
  }, [setProxyState]);

  async function toggleAutostart() {
    const next = !autostart;
    try {
      await (next ? Enable() : Disable());
      setAutostart(next);
      setError('');
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  return (
    <div className={`tray-panel tray-panel--${proxyState} ${effectiveTheme === ThemeType.DARK ? 'bp6-dark' : ''}`}>
      <div className="tray-panel__brand">
        <svg className="tray-panel__logo" viewBox="0 0 20 20" xmlns="http://www.w3.org/2000/svg">
          <path d="M10 20c6-3.81 9-9.048 9-15.714-2 0-5-1.429-9-4.286-4 2.857-7 4.286-9 4.286C1 10.952 4 16.19 10 20zm0-17.348c2.577 1.734 4.776 2.88 6.667 3.419-.44 4.627-2.636 8.353-6.667 11.297V2.652z" />
        </svg>
        <svg className="tray-panel__logo" viewBox="0 0 55 21" xmlns="http://www.w3.org/2000/svg">
          <path d="m13.51,19.82l-10.3,0c-1.04,0 -1.84,-0.24 -2.39,-0.72c-0.55,-0.48 -0.82,-1.11 -0.82,-1.89c0,-0.78 0.29,-1.6 0.88,-2.45l7.96,-11.31l-8.27,0l0,-3.45l12.94,0l0,3.06l-9.24,13.31l9.24,0l0,3.45l0,0zm16.83,0l-7.17,0c-2.27,0 -3.88,-0.38 -4.8,-1.14c-0.91,-0.78 -1.37,-2.14 -1.37,-4.09l0,-14.59l13.34,0l0,3.45l-9.39,0l0,4.65l6.57,0l-0.28,3.45l-6.29,0l0,2.76c0,0.78 0.18,1.32 0.54,1.62c0.36,0.29 1.02,0.44 1.97,0.44l6.88,0l0,3.45l0,0zm19.66,-19.82l0,17.82c0,0.61 -0.19,1.14 -0.57,1.59c-0.38,0.42 -0.82,0.64 -1.33,0.64c-1.31,0 -2.38,-0.75 -3.22,-2.23l-6.99,-10.72l0,12.72l-3.96,0l0,-19.82l3.81,0l8.31,12.97l0,-12.97l3.95,0l0,0z" />
        </svg>
      </div>

      <button
        type="button"
        className="tray-panel__power"
        disabled={proxyState === 'loading'}
        aria-label={proxyState === 'off' ? t('startStopButton.start') : t('startStopButton.stop')}
        onClick={() => {
          void (proxyState === 'off' ? StartProxy() : StopProxy());
        }}
      >
        <Icon icon="power" size={44} />
      </button>
      <div className="tray-panel__status" role="status">
        {t(`trayPanel.status.${proxyState}`)}
      </div>
      <div className="tray-panel__error">{error}</div>

      <div className="tray-panel__options">
        <div className="tray-panel__option">
          <Switch
            alignIndicator="end"
            label={t('autoStartSwitch.label')}
            checked={autostart ?? false}
            disabled={autostart === null}
            onChange={() => {
              void toggleAutostart();
            }}
          />
        </div>
        <button type="button" className="tray-panel__option" onClick={() => void ShowWindow()}>
          {t('trayPanel.open')}
          <Icon icon="chevron-right" />
        </button>
        <button type="button" className="tray-panel__option" onClick={() => void Application.Quit()}>
          {t('trayPanel.quit')}
        </button>
      </div>
    </div>
  );
}
