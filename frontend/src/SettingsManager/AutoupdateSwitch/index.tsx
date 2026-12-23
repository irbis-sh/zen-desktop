import { FormGroup, Switch } from '@blueprintjs/core';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { errorMessage } from '@/common/errorMessage';
import { AppToaster } from '@/common/toaster';
import { GetUpdatePolicy, SetUpdatePolicy } from 'wails/config/config';
import * as config from 'wails/config/models';

export function AutoupdateSwitch() {
  const { t } = useTranslation();
  const [state, setState] = useState({
    enabled: false,
  });

  useEffect(() => {
    (async () => {
      const policy = await GetUpdatePolicy();
      setState({
        enabled: policy === config.UpdatePolicyType.UpdatePolicyAutomatic,
      });
    })();
  }, []);

  async function disable() {
    setState((state) => ({ ...state, loading: true }));
    try {
      await SetUpdatePolicy(config.UpdatePolicyType.UpdatePolicyDisabled);
    } catch (err) {
      AppToaster.show({
        message: t('settings.updates.disableError', { error: errorMessage(err) }),
        intent: 'danger',
      });
      setState((state) => ({ ...state, loading: false }));
      return;
    }
    setState((state) => ({ ...state, enabled: false, loading: false }));
  }

  async function enable() {
    setState((state) => ({ ...state, loading: true }));
    try {
      await SetUpdatePolicy(config.UpdatePolicyType.UpdatePolicyAutomatic);
    } catch (err) {
      AppToaster.show({
        message: t('settings.updates.enableError', { error: errorMessage(err) }),
        intent: 'danger',
      });
      setState((state) => ({ ...state, loading: false }));
      return;
    }
    setState((state) => ({ ...state, enabled: true, loading: false }));
  }

  return (
    <FormGroup label={t('settings.updates.automaticUpdates')} helperText={t('settings.updates.description')}>
      <Switch
        id="automaticUpdates"
        checked={state.enabled}
        size="large"
        onClick={() => {
          if (state.enabled) {
            disable();
          } else {
            enable();
          }
        }}
      />
    </FormGroup>
  );
}
