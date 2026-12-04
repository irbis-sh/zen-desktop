import { FormGroup, Switch } from '@blueprintjs/core';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { AppToaster } from '@/common/toaster';
import { GetHideToMenuBarOnClose, SetHideToMenuBarOnClose } from 'wails/go/config/Config';
import { Environment } from 'wails/runtime';

export function HideToMenuBarOnCloseSwitch() {
  const { t } = useTranslation();
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const { platform } = await Environment();
        if (platform === 'darwin') {
          const value = await GetHideToMenuBarOnClose();
          if (!cancelled) setEnabled(value);
        }
      } catch (error) {
        if (!cancelled) {
          AppToaster.show({ message: t('hideToMenuBarOnClose.loadError', { error }), intent: 'danger' });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [t]);

  if (enabled === null) return null;

  async function change(next: boolean) {
    setSaving(true);
    try {
      await SetHideToMenuBarOnClose(next);
      setEnabled(next);
    } catch (error) {
      AppToaster.show({ message: t('hideToMenuBarOnClose.saveError', { error }), intent: 'danger' });
    } finally {
      setSaving(false);
    }
  }

  return (
    <FormGroup
      label={t('hideToMenuBarOnClose.label')}
      labelFor="hide-to-menu-bar-on-close"
      helperText={t('hideToMenuBarOnClose.description')}
    >
      <Switch
        id="hide-to-menu-bar-on-close"
        checked={enabled}
        disabled={saving}
        size="large"
        onChange={(event) => change(event.currentTarget.checked)}
      />
    </FormGroup>
  );
}
