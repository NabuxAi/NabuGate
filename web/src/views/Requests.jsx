import { useEffect, useState } from 'react';
import Layout from '../components/Layout.jsx';
import * as api from '../api.js';
import { fmtDate, fmtInt, usd, useT } from '../i18n/index.jsx';
import { SkeletonTable } from '../components/Skeleton.jsx';
import EmptyState from '../components/EmptyState.jsx';
import Icon from '../components/Icon.jsx';

const T = {
  fa: {
    title: 'درخواست‌های اخیر',
    subtitle: 'آخرین تماس‌های کلیدهای شما با دروازه.',
    emptyTitle: 'هنوز درخواستی ثبت نشده',
    emptyHint: 'به‌محض اولین تماس با کلیدتان، این فهرست هر ۱۰ ثانیه تازه می‌شود و دلیل هر رد شدن را هم می‌گوید.',
    time: 'زمان',
    key: 'کلید',
    model: 'مدل',
    provider: 'پروایدر',
    tokens: 'توکن',
    cost: 'هزینه',
    result: 'نتیجه',
    denied: 'رد شد',
    ok: 'موفق',
    search: 'جستجوی درخواست‌ها', previous: 'قبلی', next: 'بعدی', saved: 'تاریخچه درخواست‌ها پس از راه‌اندازی مجدد باقی می‌ماند.',
    volatile: 'این فهرست در حافظه نگه‌داری می‌شود و با هر ری‌استارت دروازه خالی می‌شود؛ پس فهرستِ خالی لزوماً یعنی «ترافیکی نبوده» نیست. آمارِ تجمعی در «حساب و مصرف» است و ماندگار می‌ماند.',
  },
  en: {
    title: 'Recent requests',
    subtitle: 'The latest calls your keys made to the gateway.',
    emptyTitle: 'No requests yet',
    emptyHint: 'As soon as your key makes its first call, this list refreshes every 10 seconds and shows the reason for every refusal.',
    time: 'Time',
    key: 'Key',
    model: 'Model',
    provider: 'Provider',
    tokens: 'Tokens',
    cost: 'Cost',
    result: 'Result',
    denied: 'Denied',
    ok: 'Success',
    search: 'Filter requests', previous: 'Previous', next: 'Next', saved: 'Recent history is retained across gateway restarts.',
    volatile: 'This list is kept in memory and is emptied whenever the gateway restarts, so an empty list doesn’t necessarily mean there was no traffic. Cumulative stats live under “Balance & usage” and persist.',
  },
};

export default function Requests() {
  const t = useT(T);
  const [data, setData] = useState(null);
  const [error, setError] = useState(null);
  const [filter, setFilter] = useState('');
  const [page, setPage] = useState(0);

  const load = () => api.recentRequests().then(setData).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    // The log is a ring the gateway writes to as calls arrive, so a screen left
    // open goes stale within seconds of anything happening.
    const timer = setInterval(load, 10000);
    return () => clearInterval(timer);
  }, []);

  const all = (data?.requests || []).filter(e => [e.project,e.provider,e.model,e.reason].some(x => String(x||'').toLowerCase().includes(filter.trim().toLowerCase())));
  const pageCount=Math.max(1,Math.ceil(all.length/50));
  const current=Math.min(page,pageCount-1);
  const rows=all.slice(current*50,current*50+50);

  return (
    <Layout title={t('title')} subtitle={t('subtitle')}>
      {error && <div className="card banner-error">{error}</div>}

      <div className="card ng-dense-card">
        <div className="ng-table-toolbar">
          <input className="input" aria-label={t('search')} placeholder={t('search')} value={filter} onChange={e=>{setFilter(e.target.value);setPage(0);}} />
          <span className="muted">{all.length} · {current+1}/{pageCount}</span>
          <button className="btn" disabled={current===0} onClick={()=>setPage(current-1)}>{t('previous')}</button>
          <button className="btn" disabled={current+1>=pageCount} onClick={()=>setPage(current+1)}>{t('next')}</button>
        </div>
        {data === null ? (
          <SkeletonTable rows={6} cols={7} />
        ) : rows.length === 0 ? (
          <EmptyState icon={<Icon name="activity" size={22} />} title={t('emptyTitle')} hint={t('emptyHint')} />
        ) : (
          <div className="ng-table-scroll"><table className="tbl ng-dense-table" style={{ margin: 0 }}>
            <thead>
              <tr>
                <th>{t('time')}</th>
                <th>{t('key')}</th>
                <th>{t('model')}</th>
                <th>{t('provider')}</th>
                <th>{t('tokens')}</th>
                <th>{t('cost')}</th>
                <th>{t('result')}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((e, i) => (
                <tr key={i}>
                  <td dir="ltr" style={{ fontSize: 12, color: 'var(--ng-muted)' }}>
                    {fmtDate(e.at, 'time')}
                  </td>
                  <td className="mono" dir="ltr">{e.project}</td>
                  <td className="mono" dir="ltr">{e.model || '—'}</td>
                  <td className="mono" dir="ltr">{e.provider || '—'}</td>
                  <td>{e.denied ? '—' : fmtInt(e.tokens)}</td>
                  <td className="ltr">{e.denied ? '—' : usd(e.cost_usd)}</td>
                  <td>
                    {e.denied ? (
                      /* The reason, not just the fact. "Refused" alone sends
                         somebody to read the gateway's logs to learn what this
                         row already knows. */
                      <span className="badge badge-fail" style={{ fontSize: 11 }} title={e.reason}>
                        {e.reason || t('denied')}
                      </span>
                    ) : (
                      <span className="badge badge-pass" style={{ fontSize: 11 }}>{t('ok')}</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table></div>
        )}
      </div>

      {data && (
        <p className="muted" style={{ marginTop: 12, fontSize: 12, lineHeight: 1.7 }}>{t(data.volatile?'volatile':'saved')}</p>
      )}
    </Layout>
  );
}
