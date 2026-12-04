import { FormGroup, Switch } from '@blueprintjs/core';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { AppToaster } from '@/common/toaster';
import { GetHideToMenuBarOnClose, SetHideToMenuBarOnClose } from 'wails/config/config';

export function HideToMenuBarOnCloseSwitch() {
  const { t } = useTranslation();
  const [enabled, setEnabled] = useState(false);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    GetHideToMenuBarOnClose()
      .then((value) => {
        if (active) setEnabled(value);
      })
      .catch((error) => {
        if (active) AppToaster.show({ message: t('settings.hideToMenuBarOnClose.error', { error }), intent: 'danger' });
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [t]);

  return (
    <FormGroup
      label={t('settings.hideToMenuBarOnClose.label')}
      labelFor="hide-to-menu-bar"
      helperText={t('settings.hideToMenuBarOnClose.description')}
    >
      <Switch
        id="hide-to-menu-bar"
        checked={enabled}
        disabled={loading}
        size="large"
        onChange={async (event) => {
          const next = event.currentTarget.checked;
          setLoading(true);
          try {
            await SetHideToMenuBarOnClose(next);
            setEnabled(next);
          } catch (error) {
            AppToaster.show({ message: t('settings.hideToMenuBarOnClose.error', { error }), intent: 'danger' });
          } finally {
            setLoading(false);
          }
        }}
      />
    </FormGroup>
  );
}
