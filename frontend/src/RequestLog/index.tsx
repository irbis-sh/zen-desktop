import { CardList, Card, Tag, Collapse, Intent, CompoundTag, HTMLTable } from '@blueprintjs/core';
import { Events } from '@wailsio/runtime';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import './index.css';

interface Rule {
  filterName: string;
  rawRule: string;
}

interface Process {
  id: number;
  name: string;
  diskPath: string;
  // The system service that made the request on the process's behalf, such as
  // WebKit's networking process on macOS.
  via?: Process;
}

enum FilterActionKind {
  Block = 'block',
  Redirect = 'redirect',
  Modify = 'modify',
}

interface FilterAction {
  id: string;
  kind: FilterActionKind;
  method: string;
  url: string;
  to: string;
  referer: string;
  cname?: string;
  rules: Rule[];
  process: Process;
  createdAt: Date;
}

export function RequestLog() {
  const { t } = useTranslation();
  const [logs, setLogs] = useState<FilterAction[]>([]);

  useEffect(() => {
    const cancel = Events.On('filter:action', ({ data: action }: { data: Omit<FilterAction, 'id' | 'createdAt'> }) => {
      setLogs((logs) =>
        [
          {
            ...action,
            id: id(),
            createdAt: new Date(),
          },
          ...logs,
        ].slice(0, 200),
      );
    });

    return () => {
      cancel();
    };
  }, []);

  return (
    <div className="request-log">
      {logs.length === 0 ? (
        <p className="request-log__empty">{t('requestLog.emptyState')}</p>
      ) : (
        <CardList compact>
          {logs.map((log) => (
            <RequestLogCard log={log} key={log.id} />
          ))}
        </CardList>
      )}
    </div>
  );
}

function RequestLogCard({ log }: { log: FilterAction }) {
  const { t, i18n } = useTranslation();
  const [isOpen, setIsOpen] = useState(false);

  const { hostname } = new URL(log.url, 'http://foo'); // Setting the base url somehow helps with parsing //hostname:port URLs

  let tagIntent: Intent;
  switch (log.kind) {
    case FilterActionKind.Block:
      tagIntent = Intent.DANGER;
      break;
    case FilterActionKind.Modify:
      tagIntent = Intent.WARNING;
      break;
    case FilterActionKind.Redirect:
      tagIntent = Intent.WARNING;
      break;
    default:
      tagIntent = Intent.NONE;
  }

  const hasProcessId = log.process.id > 0;
  const hasProcessPath = Boolean(log.process.diskPath);

  return (
    <>
      <Card key={log.id} className="request-log__card" interactive onClick={() => setIsOpen(!isOpen)}>
        <div className="request-log__card__summary">
          <Tag minimal intent={tagIntent}>
            {hostname}
          </Tag>
          <Tag minimal className="request-log__card__process-tag" title={log.process.name}>
            {log.process.name}
          </Tag>
        </div>
        <div className="bp6-text-muted">{log.createdAt.toLocaleTimeString(i18n.language, { timeStyle: 'short' })}</div>
      </Card>

      <Collapse isOpen={isOpen}>
        <Card className="request-log__card__details" compact>
          <div className="request-log__card__details__section">
            <div className="request-log__card__details__section-header">
              <div className="request-log__card__details__section-title">{t('requestLog.request')}</div>
            </div>
            <div className="request-log__card__details__group">
              <div className="request-log__card__details__field request-log__card__details__field--tag">
                <div className="request-log__card__details__value">
                  <CompoundTag leftContent={t('requestLog.method')} minimal>
                    {log.method}
                  </CompoundTag>
                </div>
              </div>
              <div className="request-log__card__details__field request-log__card__details__field--text">
                <div className="request-log__card__details__label">{t('requestLog.url')}:</div>
                <div className="request-log__card__details__value">{log.url}</div>
              </div>
              {log.cname && (
                <div className="request-log__card__details__field request-log__card__details__field--text">
                  {/* The record type's name, so it isn't translated. */}
                  <div className="request-log__card__details__label">CNAME:</div>
                  <div className="request-log__card__details__value">{log.cname}</div>
                </div>
              )}
              {log.kind === FilterActionKind.Redirect && (
                <div className="request-log__card__details__field request-log__card__details__field--text">
                  <div className="request-log__card__details__label">{t('requestLog.redirectedTo')}:</div>
                  <div className="request-log__card__details__value">{log.to}</div>
                </div>
              )}
              {log.referer && (
                <div className="request-log__card__details__field request-log__card__details__field--text">
                  <div className="request-log__card__details__label">{t('requestLog.referer')}:</div>
                  <div className="request-log__card__details__value">{log.referer}</div>
                </div>
              )}
            </div>
          </div>
          <div className="request-log__card__details__section">
            <div className="request-log__card__details__section-header">
              <div className="request-log__card__details__section-title">{t('requestLog.process')}</div>
            </div>
            <div className="request-log__card__details__group">
              <div className="request-log__card__details__field request-log__card__details__field--tag request-log__card__details__field--process-summary">
                <div className="request-log__card__details__value">
                  {hasProcessId && (
                    <CompoundTag leftContent="PID" minimal>
                      {log.process.id}
                    </CompoundTag>
                  )}
                  <CompoundTag
                    leftContent={t('requestLog.processName')}
                    minimal
                    className="request-log__card__details__process-name-tag"
                    title={log.process.name}
                  >
                    {log.process.name}
                  </CompoundTag>
                </div>
              </div>
              {hasProcessPath && (
                <div className="request-log__card__details__field request-log__card__details__field--text">
                  <div className="request-log__card__details__label">{t('requestLog.processPath')}:</div>
                  <div className="request-log__card__details__value">{log.process.diskPath}</div>
                </div>
              )}
              {log.process.via && (
                <div className="request-log__card__details__field request-log__card__details__field--text">
                  <div className="request-log__card__details__label">{t('requestLog.via')}:</div>
                  <div className="request-log__card__details__value">
                    {log.process.via.name} (PID {log.process.via.id})
                  </div>
                </div>
              )}
            </div>
          </div>
          <div className="request-log__card__details__section">
            <div className="request-log__card__details__section-header">
              <div className="request-log__card__details__section-title">{t('requestLog.rules')}</div>
              <Tag minimal>{log.rules.length}</Tag>
            </div>
            <HTMLTable bordered compact striped className="request-log__card__details__rules">
              <thead>
                <tr>
                  <th>{t('requestLog.filterName')}</th>
                  <th>{t('requestLog.rule')}</th>
                </tr>
              </thead>
              <tbody>
                {log.rules.map((rule) => (
                  <tr key={rule.rawRule}>
                    <td>{rule.filterName}</td>
                    <td>{rule.rawRule}</td>
                  </tr>
                ))}
              </tbody>
            </HTMLTable>
          </div>
        </Card>
      </Collapse>
    </>
  );
}

function id(): string {
  return Math.random().toString(36).slice(2, 9);
}
