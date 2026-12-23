import { Button, ButtonGroup, Classes, FocusStyleManager, NonIdealState } from '@blueprintjs/core';
import { Events } from '@wailsio/runtime';
import { useState, useEffect, useRef } from 'react';
import { flushSync } from 'react-dom';
import { useTranslation } from 'react-i18next';

import './App.css';

import { RestartApplication } from 'wails/app/app';
import { GetFirstLaunch } from 'wails/config/config';

import { errorMessage } from './common/errorMessage';
import { ThemeType, useTheme } from './common/ThemeManager';
import { AppToaster } from './common/toaster';
import { AppHeader } from './components/AppHeader';
import { DNSStatusBar } from './components/DNSStatusBar';
import { StartStopButton } from './components/StartStopButton';
import { useProxyState } from './context/ProxyStateContext';
import { FilterLists } from './FilterLists';
import { Intro } from './Intro';
import { useProxyHotkey } from './ProxyHotkey';
import { RequestLog } from './RequestLog';
import { Rules } from './Rules';
import { SettingsManager } from './SettingsManager';

function App() {
  const { t } = useTranslation();
  const { effectiveTheme } = useTheme();

  useEffect(() => {
    FocusStyleManager.onlyShowFocusOnTabs();
  }, []);

  useEffect(() => {
    const cancel = Events.On('app:update', ({ data: action }: { data: { kind: string } }) => {
      if (action.kind === 'updateAvailable') {
        AppToaster.show({
          message: t('app.update.updateAvailable'),
          intent: 'primary',
          timeout: 0,
          action: {
            text: t('app.update.restart'),
            onClick: () => {
              const restartingToast = AppToaster.show({
                message: t('app.update.restarting'),
                intent: 'primary',
                timeout: 0,
              });
              RestartApplication().catch((error) => {
                AppToaster.dismiss(restartingToast);
                AppToaster.show({
                  message: t('app.update.restartFailed', { error: errorMessage(error) }),
                  intent: 'danger',
                });
              });
            },
          },
        });
      }
    });

    return cancel;
  }, [t]);

  const { proxyState } = useProxyState();
  const [activeTab, setActiveTab] = useState<'home' | 'filterLists' | 'rules' | 'settings'>('home');
  const [showIntro, setShowIntro] = useState(false);
  const tabsRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    GetFirstLaunch().then(setShowIntro);
  }, []);

  useProxyHotkey(showIntro);

  return (
    <div id="app" className={effectiveTheme === ThemeType.DARK ? 'bp6-dark' : ''}>
      <DNSStatusBar
        onOpen={() => {
          // flushSync renders the settings tab first, so the DNS section exists to scroll to and focus.
          flushSync(() => setActiveTab('settings'));
          const section = document.getElementById('settings-dns');
          section?.scrollIntoView();
          section?.focus({ preventScroll: true });
        }}
        // The close button goes away with the bar, and focus would fall back to the start of the page.
        onClose={() => tabsRef.current?.querySelector<HTMLElement>(`.${Classes.ACTIVE}`)?.focus()}
      />
      <AppHeader />

      {showIntro ? (
        <Intro
          onClose={() => {
            setShowIntro(false);
          }}
        />
      ) : (
        <>
          <ButtonGroup ref={tabsRef} fill variant="minimal" className="tabs">
            <Button icon="circle" active={activeTab === 'home'} onClick={() => setActiveTab('home')}>
              {t('app.tabs.home')}
            </Button>
            <Button icon="filter" active={activeTab === 'filterLists'} onClick={() => setActiveTab('filterLists')}>
              {t('app.tabs.filterLists')}
            </Button>
            <Button icon="code" active={activeTab === 'rules'} onClick={() => setActiveTab('rules')}>
              {t('app.tabs.rules')}
            </Button>
            <Button icon="settings" active={activeTab === 'settings'} onClick={() => setActiveTab('settings')}>
              {t('app.tabs.settings')}
            </Button>
          </ButtonGroup>

          <div className="content">
            <div style={{ display: activeTab === 'home' ? 'block' : 'none' }}>
              {proxyState === 'off' ? (
                <NonIdealState
                  icon="lightning"
                  title={t('app.proxy.inactive')}
                  description={t('app.proxy.description') as string}
                  className="request-log__non-ideal-state"
                />
              ) : (
                <RequestLog />
              )}
            </div>
            {activeTab === 'filterLists' && <FilterLists />}
            {activeTab === 'rules' && <Rules />}
            {activeTab === 'settings' && <SettingsManager />}
          </div>
          <StartStopButton />
        </>
      )}
    </div>
  );
}

export default App;
