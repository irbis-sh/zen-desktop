import { Button, Icon } from '@blueprintjs/core';
import { Browser } from '@wailsio/runtime';
import { useTranslation } from 'react-i18next';

import './index.css';

const LINK = 'https://opencollective.com/irbis-sh';

export function DonateButton() {
  const { t } = useTranslation();

  return (
    <Button
      icon={<Icon icon="heart" className="donate-button__icon" />}
      variant="outlined"
      onClick={() => Browser.OpenURL(LINK)}
    >
      {t('donate')}
    </Button>
  );
}
