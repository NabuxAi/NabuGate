import { useId } from 'react';
import Icon from './Icon.jsx';
import { LANGS, useI18n, useT } from '../i18n/index.jsx';
import { useTheme } from '../useTheme.js';
import { BUILTIN } from '../i18n/languages.js';
import { hasPack, isCompletePack } from '../i18n/autoTranslate.js';

/* The NabuGate mark: three routes converging on one gate. */
export function Logo({ size = 36 }) {
  // Gradient ids must be unique per instance, or a second logo on the page
  // (header + footer) paints with whichever definition the browser found first.
  const id = useId().replace(/:/g, '');
  return (
    <svg viewBox="0 0 40 40" width={size} height={size} role="img" aria-label="NabuGate" fill="none" className="logo-mark">
      <rect x="1" y="1" width="38" height="38" rx="11" fill={`url(#${id}bg)`} />
      <rect x="1" y="1" width="38" height="38" rx="11" stroke={`url(#${id}st)`} strokeWidth="1.2" />
      <circle cx="13" cy="13" r="2.6" fill="#fff" fillOpacity="0.92" />
      <circle cx="13" cy="27" r="2.6" fill="#fff" fillOpacity="0.92" />
      <circle cx="28" cy="20" r="3.4" fill="#fff" />
      <path d="M15.3 14.1 25.2 18.7M15.3 25.9 25.2 21.3" stroke="#fff" strokeOpacity="0.85" strokeWidth="1.5" strokeLinecap="round" />
      <defs>
        <linearGradient id={`${id}bg`} x1="0" y1="0" x2="40" y2="40" gradientUnits="userSpaceOnUse">
          <stop stopColor="#4f8cff" />
          <stop offset="0.55" stopColor="#6d5dfc" />
          <stop offset="1" stopColor="#a855f7" />
        </linearGradient>
        <linearGradient id={`${id}st`} x1="0" y1="0" x2="40" y2="40" gradientUnits="userSpaceOnUse">
          <stop stopColor="#fff" stopOpacity="0.55" />
          <stop offset="1" stopColor="#fff" stopOpacity="0.08" />
        </linearGradient>
      </defs>
    </svg>
  );
}

const LANGUAGE_T = {
  en: { language: 'Language', builtin: 'Built-in languages', packs: 'Translation packs (partial)', auto: 'Other languages — browser translation', loading: 'Preparing browser translation…', ready: 'Automatic translation (may be incomplete)', unavailable: 'Translation unavailable — English fallback', partial: 'Partial translation — English fallback', download: 'Select again to download the browser language pack', retry: 'Enable translation' },
  fa: { language: 'زبان', builtin: 'زبان‌های اصلی', packs: 'بسته‌های ترجمه (جزئی)', auto: 'زبان‌های دیگر — ترجمه مرورگر', loading: 'در حال آماده‌سازی ترجمه…', ready: 'ترجمه خودکار (ممکن است ناقص باشد)', unavailable: 'ترجمه در دسترس نیست — نمایش انگلیسی', partial: 'ترجمه جزئی — نمایش انگلیسی', download: 'برای دانلود بسته زبان دوباره انتخاب کنید', retry: 'فعال‌کردن ترجمه' },
  ar: { language: 'اللغة', builtin: 'اللغات الأساسية', packs: 'حزم الترجمة (جزئية)', auto: 'لغات أخرى — ترجمة المتصفح', loading: 'جارٍ إعداد الترجمة…', ready: 'ترجمة تلقائية (قد تكون غير مكتملة)', unavailable: 'الترجمة غير متاحة — العرض بالإنجليزية', partial: 'ترجمة جزئية — العرض بالإنجليزية', download: 'اختر مجدداً لتنزيل حزمة اللغة', retry: 'تفعيل الترجمة' },
};
export function LangSwitch({ className = '', size }) {
  const { lang, setLang, translationStatus: status } = useI18n();
  const t = useT(LANGUAGE_T);
  const other = Object.values(LANGS).filter(l => !BUILTIN.includes(l.code));
  const sort = (a,b) => a.name.localeCompare(b.name, 'en');
  const options = list => list.map(l => <option key={l.code} value={l.code} lang={l.code}>{l.name} ({l.code.toUpperCase()})</option>);
  const complete = other.filter(l => isCompletePack(l.code)).sort(sort);
  const packaged = other.filter(l => hasPack(l.code) && !isCompletePack(l.code)).sort(sort);
  const remaining = other.filter(l => !hasPack(l.code)).sort(sort);
  const message = status === 'checking' || status === 'loading' ? t('loading') : status && status !== 'builtin' ? t(status) : '';
  return (
    <div className={'language-picker ' + className}>
      <select aria-label={t('language')} title={message || t('language')} className="input language-select" value={lang} onChange={e => setLang(e.target.value)}>
        <optgroup label={t('builtin')}>{options([...BUILTIN.map(c => LANGS[c]), ...complete])}</optgroup>
        {packaged.length > 0 && <optgroup label={t('packs')}>{options(packaged)}</optgroup>}
        <optgroup label={t('auto')}>{options(remaining)}</optgroup>
      </select>
      {message && <small className="language-status" role="status">{message}</small>}
      {status === 'download' && <button className="btn btn-sm btn-ghost" onClick={() => setLang(lang)}>{t('retry')}</button>}
    </div>
  );
}

export function ThemeToggle({ className = '' }) {
  const { theme, toggleTheme } = useTheme();
  const t = useT({fa:{light:'حالت روز',dark:'حالت شب'},en:{light:'Light mode',dark:'Dark mode'},ar:{light:'الوضع الفاتح',dark:'الوضع الداكن'}});
  const label=t(theme==='dark'?'light':'dark');
  return (
    <button type="button" className={'icon-btn ' + className} onClick={toggleTheme} aria-label={label} title={label}>
      <Icon name={theme === 'dark' ? 'sun' : 'moon'} size={17} />
    </button>
  );
}
