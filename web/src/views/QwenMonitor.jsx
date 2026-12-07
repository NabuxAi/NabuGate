import { useEffect, useState } from 'react';
import Layout from '../components/Layout.jsx';
import QwenRequestSources from './QwenRequestSources.jsx';
import Icon from '../components/Icon.jsx';
import * as api from '../api.js';
import { useT } from '../i18n/index.jsx';

const T = {
  fa: {
    title: 'مانیتور زنده Qwen', subtitle: 'پردازش محلی ویندوز · به‌روزرسانی هر ۲ ثانیه',
    live: 'متصل', offline: 'Ollama آفلاین', stale: 'داده‌ها به‌روز نیستند', loading: 'در حال اتصال…',
    gpu: 'مصرف کل GPU', vram: 'حافظه گرافیکی', rpm: 'درخواست در دقیقه', latency: 'میانگین زمان پاسخ',
    temp: 'دمای GPU', power: 'توان کارت', models: 'مدل‌های بارگذاری‌شده', none: 'مدلی بارگذاری نشده است',
    gpuShare: 'سهم GPU', context: 'Context', gpuHistory: 'مصرف GPU و VRAM', rpmHistory: 'نرخ درخواست',
    five: '۵ دقیقه اخیر', success: 'موفق', errors: 'خطا', last: 'آخرین درخواست‌ها', time: 'زمان', status: 'وضعیت', duration: 'مدت', endpoint: 'مسیر',
    empty: 'در ۵ دقیقه اخیر درخواستی ثبت نشده است.', updated: 'آخرین نمونه', unavailable: 'مانیتور ویندوز در دسترس نیست.',
    note: 'مصرف GPU مربوط به کل کارت است. درخواست‌ها از لاگ نمونه GPU ویندوز شمرده می‌شوند و ممکن است از کلاینت‌های دیگر هم باشند؛ این شمارنده صف یا توکن‌ها نیست.',
  },
  en: {
    title: 'Qwen Live Monitor', subtitle: 'Windows local inference · refreshes every 2 seconds',
    live: 'Connected', offline: 'Ollama offline', stale: 'Telemetry is stale', loading: 'Connecting…',
    gpu: 'Total GPU usage', vram: 'Graphics memory', rpm: 'Requests per minute', latency: 'Average response time',
    temp: 'GPU temperature', power: 'GPU power', models: 'Loaded models', none: 'No model loaded',
    gpuShare: 'GPU share', context: 'Context', gpuHistory: 'GPU and VRAM usage', rpmHistory: 'Request rate',
    five: 'Last 5 minutes', success: 'successful', errors: 'errors', last: 'Recent requests', time: 'Time', status: 'Status', duration: 'Duration', endpoint: 'Endpoint',
    empty: 'No requests in the last 5 minutes.', updated: 'Last sample', unavailable: 'Windows monitor is unavailable.',
    note: 'GPU usage covers the whole graphics card. Requests are completed calls recorded by the Windows GPU instance, including other clients; they are not queue or token counts.',
  },
  ar: {
    title: 'مراقبة Qwen المباشرة', subtitle: 'معالجة محلية على Windows · تحديث كل ثانيتين',
    live: 'متصل', offline: 'Ollama غير متصل', stale: 'البيانات قديمة', loading: 'جارٍ الاتصال…',
    gpu: 'استخدام GPU الكلي', vram: 'ذاكرة الرسومات', rpm: 'الطلبات في الدقيقة', latency: 'متوسط زمن الاستجابة',
    temp: 'حرارة GPU', power: 'طاقة البطاقة', models: 'النماذج المحمّلة', none: 'لا يوجد نموذج محمّل',
    gpuShare: 'نسبة GPU', context: 'السياق', gpuHistory: 'استخدام GPU وVRAM', rpmHistory: 'معدل الطلبات',
    five: 'آخر ٥ دقائق', success: 'ناجحة', errors: 'أخطاء', last: 'آخر الطلبات', time: 'الوقت', status: 'الحالة', duration: 'المدة', endpoint: 'المسار',
    empty: 'لا طلبات خلال آخر ٥ دقائق.', updated: 'آخر عينة', unavailable: 'مراقب Windows غير متاح.',
    note: 'يشمل استخدام GPU بطاقة الرسومات بالكامل. الطلبات هي العمليات المكتملة في مثيل GPU وقد تشمل عملاء آخرين؛ ولا تمثل الطابور أو الرموز.',
  },
};
const fmt = (n, digits = 0, suffix = '') => Number.isFinite(n) ? Number(n).toFixed(digits) + suffix : '—';
const pct = (a, b) => Number.isFinite(a) && b > 0 ? a / b * 100 : null;
const gib = (n) => Number.isFinite(n) ? fmt(n / 1073741824, 2, ' GiB') : '—';
const time = (n) => Number.isFinite(n) ? new Date(n * 1000).toLocaleTimeString() : '—';
const muted = { color: 'var(--ng-muted)', fontSize: 12 };

function Meter({ value, tone = 'var(--ng-ok)' }) {
  return <div style={{ background: 'var(--ng-surface-softer)', borderRadius: 8, height: 5, overflow: 'hidden' }}>
    <div style={{ width: Math.max(0, Math.min(100, value || 0)) + '%', height: '100%', borderRadius: 8, background: tone, transition: 'width .25s' }} />
  </div>;
}

function Trend({ history, series, max, now }) {
  const left = 32, right = 632, top = 10, bottom = 140;
  const x = t => left + (right - left) * Math.max(0, Math.min(1, (t - now + 300) / 300));
  const y = n => bottom - (bottom - top) * Math.max(0, Math.min(1, n / max));
  return <svg viewBox="0 0 640 164" width="100%" role="img" aria-label="Five minute history" style={{ display: 'block', direction: 'ltr', minHeight: 130 }}>
    {[0, 1, 2, 3, 4].map(i => <g key={i}><line x1={left} x2={right} y1={y(max*i/4)} y2={y(max*i/4)} stroke="var(--ng-border)" />
      <text x={left-5} y={y(max*i/4)+4} fill="var(--ng-muted)" textAnchor="end" fontSize="11">{Math.round(max*i/4)}</text></g>)}
    <text x={left} y={158} fontSize="11" fill="var(--ng-muted)">-5m</text><text x={right} y={158} fontSize="11" textAnchor="end" fill="var(--ng-muted)">now</text>
    {series.map(([key, color]) => {
      let last = null, path = '';
      for (const point of history) {
        if (!Number.isFinite(point[key]) || !Number.isFinite(point.t) || point.t < now-300) { last = null; continue; }
        path += (last === null || point.t - last > 12 ? 'M' : 'L') + x(point.t).toFixed(1) + ' ' + y(point[key]).toFixed(1) + ' ';
        last = point.t;
      }
      return <path key={key} d={path} fill="none" stroke={color} strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />;
    })}
  </svg>;
}

export default function QwenMonitor() {
  const t = useT(T);
  const [data, setData] = useState(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true, timer, ctrl;
    async function poll() {
      if (!active) return;
      if (document.hidden) { timer = setTimeout(poll, 2000); return; }
      ctrl = new AbortController();
      try {
        const result = await api.qwenMonitor(ctrl.signal);
        if (active) { setData(result); setFailed(false); }
      } catch {
        if (active) setFailed(true);
      } finally {
        if (active) timer = setTimeout(poll, 2000);
      }
    }
    poll();
    return () => { active = false; clearTimeout(timer); ctrl?.abort(); };
  }, []);
  const g = data?.gpu || {}, o = data?.ollama || {}, r = data?.requests || {};
  const history = data?.history || [], recent = r.recent || [], now = data?.t || Date.now()/1000;
  const stale = !!data && (failed || Math.abs(Date.now()/1000 - now) > 15);
  const live = !!data && !stale && o.online;
  const status = !data ? (failed ? 'unavailable' : 'loading') : stale ? 'stale' : o.online ? 'live' : 'offline';
  const kpis = [
    { label: t('gpu'), icon: 'cpu', value: fmt(g.util, 0, '%'), sub: g.name || '—', meter: g.util },
    { label: t('vram'), icon: 'layers', value: fmt(Number.isFinite(g.used) ? g.used / 1024 : null, 2, ' GiB'), sub: fmt(Number.isFinite(g.total) ? g.total / 1024 : null, 2, ' GiB'), meter: pct(g.used,g.total), tone: 'var(--ng-accent)' },
    { label: t('rpm'), icon: 'activity', value: fmt(r.rpm), sub: fmt(r.requests5m) + ' · ' + t('five') },
    { label: t('latency'), icon: 'clock', value: fmt(r.mean60, 2, ' s'), sub: fmt(r.success60) + ' ' + t('success') + ' · ' + fmt(r.errors60) + ' ' + t('errors') },
    { label: t('temp'), icon: 'activity', value: fmt(g.temp, 1, ' °C') },
    { label: t('power'), icon: 'zap', value: fmt(g.power, 1, ' W') },
  ];
  return <Layout title={t('title')} subtitle={t('subtitle')} actions={<span className={'badge ' + (live ? 'badge-ok' : 'badge-muted')}><span className={'dot ' + (live ? 'dot-ok' : 'dot-idle')} /> {t(status)}</span>}>
    {failed && <div className="card banner-error">{t('unavailable')}</div>}
    <div className="grid-auto kpi-grid">
      {kpis.map(k => <div className="card kpi" key={k.label}>
        <div className="kpi-label"><span className="kpi-icon"><Icon name={k.icon} size={18}/></span>{k.label}</div>
        <div className="kpi-value ltr">{k.value}</div>{'meter' in k && <Meter value={k.meter} tone={k.tone} />}
        {k.sub && <div style={muted}>{k.sub}</div>}
      </div>)}
    </div>
    <div style={{display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(min(340px,100%),1fr))',gap:16}}>
      <section className="card">
        <h3>{t('gpuHistory')}</h3><p style={muted}><span style={{color:'var(--ng-ok-text)'}}>GPU</span> · <span style={{color:'var(--ng-accent-strong)'}}>VRAM</span> · {t('five')}</p>
        <Trend history={history} now={now} max={100} series={[[ 'gpu','var(--ng-ok)'],['vram','var(--ng-accent)']]}/>
      </section>
      <section className="card">
        <h3>{t('rpmHistory')}</h3><p style={muted}>{t('five')} · {t('rpm')}</p>
        <Trend history={history} now={now} max={Math.max(8,Math.ceil(Math.max(0,...history.map(h=>h.rpm||0))/4)*4)} series={[[ 'rpm','var(--ng-warning)']]}/>
      </section>
    </div>
    <section className="card"><h3>{t('models')}</h3>
      {!(o.models||[]).length ? <p style={muted}>{data ? t('none') : t('loading')}</p> : o.models.map((m,i)=><div key={m.name+i} style={{padding:'12px 0',borderBottom:'1px solid var(--ng-border)'}}>
        <div style={{display:'flex',justifyContent:'space-between',gap:12,flexWrap:'wrap',alignItems:'center'}}><strong className="mono ltr">{m.name}</strong><span className="mono ltr">{gib(m.size_vram)} / {gib(m.size)}</span></div>
        <div style={{margin:'10px 0'}}><Meter value={pct(m.size_vram,m.size)}/></div>
        <div style={{...muted,display:'flex',justifyContent:'space-between',gap:10}}><span>{t('gpuShare')}: {fmt(pct(m.size_vram,m.size),0,'%')}</span><span>{t('context')}: {m.context_length ?? '—'}</span></div>
      </div>)}
    </section>
    <QwenRequestSources />
    <section className="card"><h3>{t('last')} · Windows / HTTP</h3>
      <div style={{overflowX:'auto'}}><table style={{width:'100%',borderCollapse:'collapse',textAlign:'start'}}>
        <thead><tr>{['time','status','duration','endpoint'].map(key=><th key={key} style={{...muted,textAlign:'start',padding:'10px 8px'}}>{t(key)}</th>)}</tr></thead>
        <tbody>{recent.map((e,i)=><tr key={e.t+'-'+i}>{[time(e.t),e.status,fmt(e.seconds,2,' s'),e.endpoint].map((v,j)=><td key={j} dir="ltr" style={{padding:'10px 8px',borderTop:'1px solid var(--ng-border)',whiteSpace:'nowrap',color:j===1?(e.status>=400?'var(--ng-danger)':'var(--ng-ok-text)'):undefined}}>{v}</td>)}</tr>)}
        {!recent.length && <tr><td colSpan="4" style={{...muted,padding:12}}>{t('empty')}</td></tr>}</tbody>
      </table></div>
    </section>
    <p style={muted}>{t('note')} {data && <span>{t('updated')}: {time(data.t)}</span>}</p>
  </Layout>;
}
