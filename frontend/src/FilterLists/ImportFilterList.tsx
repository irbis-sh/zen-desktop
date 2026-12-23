import { MenuItem } from '@blueprintjs/core';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { errorMessage } from '@/common/errorMessage';
import { AppToaster } from '@/common/toaster';
import { ImportCustomFilterLists } from 'wails/app/app';

export function ImportFilterList({ onAdd }: { onAdd: () => void }) {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);

  const handleImport = async () => {
    setLoading(true);
    try {
      const imported = await ImportCustomFilterLists();
      if (!imported) {
        return;
      }
      AppToaster.show({
        message: t('importFilterList.successMessage'),
        intent: 'success',
      });
      onAdd();
    } catch (error) {
      AppToaster.show({
        message: t('importFilterList.errorMessage', { error: errorMessage(error) }),
        intent: 'danger',
      });
    } finally {
      setLoading(false);
    }
  };

  return <MenuItem icon="download" text={t('importFilterList.import')} onClick={handleImport} disabled={loading} />;
}
