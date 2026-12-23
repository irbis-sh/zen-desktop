import { MenuItem } from '@blueprintjs/core';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { errorMessage } from '@/common/errorMessage';
import { AppToaster } from '@/common/toaster';
import { ExportCustomFilterLists } from 'wails/app/app';

export function ExportFilterList() {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);

  const handleExport = async () => {
    setLoading(true);
    try {
      const exported = await ExportCustomFilterLists();
      if (!exported) {
        return;
      }
      AppToaster.show({
        message: t('exportFilterList.successMessage'),
        intent: 'success',
      });
    } catch (error) {
      AppToaster.show({
        message: t('exportFilterList.errorMessage', { error: errorMessage(error) }),
        intent: 'danger',
      });
    } finally {
      setLoading(false);
    }
  };

  return <MenuItem icon="upload" text={t('exportFilterList.export')} onClick={handleExport} disabled={loading} />;
}
