import { Button, Tooltip } from '@blueprintjs/core';
import { Clipboard } from '@wailsio/runtime';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { errorMessage } from '@/common/errorMessage';
import { AppToaster } from '@/common/toaster';
import { ExportDebugData } from 'wails/config/config';

export function ExportDebugDataButton() {
  const [loading, setLoading] = useState(false);
  const { t } = useTranslation();

  return (
    <Tooltip content={t('exportDebugDataButton.tooltip') as string}>
      <Button
        loading={loading}
        onClick={async () => {
          setLoading(true);
          try {
            const debugData = await ExportDebugData();
            await Clipboard.SetText(debugData);
            AppToaster.show({
              message: t('exportDebugDataButton.success'),
              intent: 'success',
            });
          } catch (err) {
            AppToaster.show({
              message: t('exportDebugDataButton.error', { error: errorMessage(err) }),
              intent: 'danger',
            });
          } finally {
            setLoading(false);
          }
        }}
        className="export-debug-data__button"
      >
        {t('exportDebugDataButton.label')}
      </Button>
    </Tooltip>
  );
}
