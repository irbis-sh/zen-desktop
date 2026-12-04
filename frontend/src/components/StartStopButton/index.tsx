import { Button } from '@blueprintjs/core';
import { useTranslation } from 'react-i18next';

import { useProxyState } from '@/context/ProxyStateContext';
import { StartProxy, StopProxy } from 'wails/app/app';

import './index.css';

export function StartStopButton() {
  const { t } = useTranslation();
  const { proxyState } = useProxyState();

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
