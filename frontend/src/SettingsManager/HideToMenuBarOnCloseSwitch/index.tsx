import { FormGroup, Switch } from '@blueprintjs/core';
import { System } from '@wailsio/runtime';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { errorMessage } from '@/common/errorMessage';
import { AppToaster } from '@/common/toaster';
import { SetHideToMenuBarOnClose } from 'wails/app/app';
import { GetHideToMenuBarOnClose } from 'wails/config/config';

export function HideToMenuBarOnCloseSwitch() {
  const { t } = useTranslation();
  const [state, setState] = useState({
    enabled: false,
    loading: true,
  });

  useEffect(() => {
    (async () => {
      const enabled = await GetHideToMenuBarOnClose();
      setState({ enabled, loading: false });
    })();
  }, []);

  if (!System.IsMac()) {
    return null;
  }

  async function set(enabled: boolean) {
    setState((state) => ({ ...state, loading: true }));
    try {
      await SetHideToMenuBarOnClose(enabled);
    } catch (err) {
      AppToaster.show({
        message: t('hideToMenuBarOnClose.saveError', { error: errorMessage(err) }),
        intent: 'danger',
      });
      setState((state) => ({ ...state, loading: false }));
      return;
    }
    setState({ enabled, loading: false });
  }

  return (
    <FormGroup
      label={t('hideToMenuBarOnClose.label')}
      labelFor="hide-to-menu-bar-on-close"
      helperText={t('hideToMenuBarOnClose.description')}
    >
      <Switch
        id="hide-to-menu-bar-on-close"
        checked={state.enabled}
        large
        disabled={state.loading}
        onClick={() => {
          void set(!state.enabled);
        }}
      />
    </FormGroup>
  );
}
