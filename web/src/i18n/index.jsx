import { Fragment, createContext, useCallback, useContext, useMemo, useState, useEffect, useSyncExternalStore } from 'react';

/*
 * Languages for the landing page, the docs and the console.
 *
 * Strings live next to the component that renders them, as a { fa, en } pair
 * passed to useT(). Keeping them co-located means a new screen never has to
 * touch a central catalogue, and a missing key falls back to Persian — the
 * language every string was first written in — instead of rendering blank.
 *
 * The formatters below (fmtInt, usd, fmtDate …) are plain functions rather than
 * hooks so they can be called anywhere, including outside render. They read the
 * active language from module state, which the provider sets before its
 * children render; a switch re-renders the whole tree from the root.
 */

import { LANGS, BUILTIN, supportedLanguage } from './languages.js';
import { activateTranslation, sourceTranslation, lookupOverride, subscribeTranslation, translationRevision, translationStatus } from './autoTranslate.js';
export { LANGS } from './languages.js';
export const DEFAULT_LANG = 'fa';
const STORAGE_KEY = 'nabugate_lang';
const PREFIX_RE = new RegExp(`^\\/(${BUILTIN.join('|')})(?=\\/|$)`);
const supported = supportedLanguage;

function readStored() {
  try { return localStorage.getItem(STORAGE_KEY); } catch { return null; }
}
function writeStored(l) {
  try { localStorage.setItem(STORAGE_KEY, l); } catch { /* private mode */ }
}

// Public pages can carry the language in the path (/en, /fa/docs) so a link
// shared in one language opens in that language.
export function langFromPath(pathname = window.location.pathname) {
  const m = PREFIX_RE.exec(pathname);
  return m ? m[1] : null;
}
export function stripLangPrefix(pathname) {
  return pathname.replace(PREFIX_RE, '') || '/';
}

// An Iranian host (gate.nabuxai.ir) is read in Persian: payment there is in
// toman, at an Iranian bank, and must not open in English because a browser
// happens to prefer it.
export function isIranHost() {
  if (typeof window === 'undefined') return false;
  return /\.ir$/i.test(window.location.hostname || '');
}

// Persian lives on gate.nabuxai.ir only. On the international host it is not
// served at all: a Persian page there is a link to the same page on .ir (the
// server redirects /fa the same way, internal/server/seo.go), so a Persian
// browser or a choice remembered from an older visit no longer opens .com in
// Persian. Any other host is self-hosted and keeps every language.
const PERSIAN_HOME = { 'gate.nabuxai.com': 'https://gate.nabuxai.ir' };

export function persianOrigin() {
  if (typeof window === 'undefined') return null;
  return PERSIAN_HOME[(window.location.hostname || '').toLowerCase()] || null;
}
const servable = (l) => (l === 'fa' && persianOrigin() ? null : l);

// Order: an explicit choice in the URL, then the one remembered from last
// time, then Persian on a .ir host and English everywhere else. The browser's
// own language is not consulted: English is the default outside Iran.
export function detectLang() {
  const explicit = servable(supported(new URLSearchParams(window.location.search).get('lang')) || langFromPath());
  if (explicit) {
    writeStored(explicit);
    return explicit;
  }
  const stored = servable(supported(readStored()));
  if (stored) return stored;
  return isIranHost() ? 'fa' : 'en';
}

// The current page on the Persian host, without a language prefix or ?lang=.
function persianURL(origin) {
  const url = new URL(window.location.href);
  url.searchParams.delete('lang');
  return origin + stripLangPrefix(url.pathname) + url.search + url.hash;
}

let current = isIranHost() ? 'fa' : 'en';
export const getLang = () => current;

// The address of a public page in a language. Persian is the default and
// carries no prefix; the others live under /en and /ar. The server marks each
// language's own URL as canonical (internal/server/seo.go), so links on the
// public pages point there rather than at the Persian copy.
export function langHref(href, lang = current) {
  if (lang === 'fa' && persianOrigin() && href.startsWith('/') && !href.startsWith('//')) return persianOrigin() + href;
  if ((lang === 'fa' && isIranHost()) || !href.startsWith('/') || href.startsWith('//')) return href;
  const [path, hash] = href.split('#');
  if (!BUILTIN.includes(lang)) {
    const url = new URL(path, window.location.origin);
    url.searchParams.set('lang', lang);
    return url.pathname + url.search + (hash === undefined ? '' : '#' + hash);
  }
  const base = path === '/' ? `/${lang}` : `/${lang}${path}`;
  return hash === undefined ? base : `${base}#${hash}`;
}
export const getLocale = () => LANGS[current].locale;
export const isRTL = () => LANGS[current].dir === 'rtl';

function apply(l) {
  current = l;
  const el = document.documentElement;
  el.setAttribute('lang', l);
  el.setAttribute('dir', LANGS[l].dir);
}

// ---- formatting -------------------------------------------------------------

const FA_DIGITS = '۰۱۲۳۴۵۶۷۸۹';

/* Digits in the active script; everything else is left as is. */
export function fmtDigits(s) {
  if (s == null) return '';
  const str = String(s);
  return current === 'fa' ? str.replace(/[0-9]/g, (d) => FA_DIGITS[d]) : str;
}

/* A whole number with the locale's grouping, e.g. ۱٬۲۳۴ or 1,234. */
export function fmtInt(n) {
  return Number(n || 0).toLocaleString(getLocale(), { maximumFractionDigits: 0 });
}

/* Any number with locale grouping and the given Intl options. */
export function fmtNum(n, opts) {
  return Number(n || 0).toLocaleString(getLocale(), opts);
}

// Money is USD everywhere, because that is the unit the gateway prices models
// in and stores as cost_usd. Parts of the panel used to render the same
// `balance` field labelled "تومان" while others labelled it "$" — one of the
// two was wrong by a factor of tens of thousands, and neither said which.
//
// An amount under a cent keeps the digits that make it. A call costs a fraction
// of a cent, and rounded to cents every request in the panel read $0.00 and
// looked free.
export const usd = (n) => {
  const v = Number(n || 0);
  const abs = Math.abs(v);
  const digits = abs > 0 && abs < 0.01 ? Math.min(8, Math.ceil(-Math.log10(abs)) + 1) : 2;
  return fmtDigits('$' + v.toFixed(digits));
};

/*
 * A toman figure: whole toman, grouped, with the unit. Only ever fed a rate
 * the payment bridge gave (usd_toman in /api/status) — never a constant — and
 * only on a Persian screen (tomanRate in PaymentNotices), so the unit is Persian.
 */
export function toman(n) {
  return `${fmtInt(Math.round(Number(n || 0)))} تومان`;
}

/* Dates follow the language: the Solar Hijri calendar in Persian. */
export function fmtDate(d, kind = 'date') {
  if (!d) return '—';
  const date = d instanceof Date ? d : new Date(d);
  if (Number.isNaN(date.getTime())) return '—';
  const loc = getLocale();
  if (kind === 'time') return date.toLocaleTimeString(loc);
  if (kind === 'datetime') return date.toLocaleString(loc);
  return date.toLocaleDateString(loc);
}

// ---- translation ------------------------------------------------------------

function interpolate(str, vars) {
  if (!vars) return str;
  const pattern = /\{(\w+)\}/g;
  const rich = [...str.matchAll(pattern)].some(([,key]) => vars[key] !== null && typeof vars[key] === 'object');
  if (!rich) return str.replace(pattern, (m, k) => (vars[k] !== undefined && vars[k] !== null ? vars[k] : m));
  return str.split(/(\{\w+\})/).map((part,i) => {
    const match = /^\{(\w+)\}$/.exec(part);
    return <Fragment key={i}>{match && vars[match[1]] != null ? vars[match[1]] : part}</Fragment>;
  });
}

/*
 * Look a key up in a { fa: {...}, en: {...} } dictionary. A value may be a
 * string with {placeholders} or a function of the vars that returns JSX, for
 * sentences that carry a link or a <code> in the middle.
 */
export function translate(dict, lang, key, vars) {
  const english = dict?.en?.[key];
  const override = typeof english === 'string' ? lookupOverride(english,lang) : undefined;
  let v = override ?? dict?.[lang]?.[key];
  if (v === undefined) {
    v = dict?.en?.[key];
    if (typeof v === 'string') v = sourceTranslation(v, lang);
  }
  if (v === undefined) v = dict?.fa?.[key];
  if (v === undefined) {
    if (import.meta.env?.DEV) console.warn(`[i18n] missing key "${key}"`);
    return key;
  }
  if (typeof v === 'function') return v(vars || {});
  return interpolate(v, vars);
}

const I18nContext = createContext({
  lang: DEFAULT_LANG,
  dir: LANGS[DEFAULT_LANG].dir,
  locale: LANGS[DEFAULT_LANG].locale,
  isRTL: true,
  setLang: () => {},
});

export function I18nProvider({ children }) {
  const [lang, setLangState] = useState(() => {
    const l = detectLang();
    apply(l);
    return l;
  });

  const revision = useSyncExternalStore(subscribeTranslation, translationRevision, translationRevision);
  useEffect(() => { activateTranslation(lang, false); }, []);
  const setLang = useCallback((value) => {
    const l = supported(value);
    if (!l) return;
    const away = l === 'fa' ? persianOrigin() : null;
    if (away) {
      window.location.assign(persianURL(away));
      return;
    }
    activateTranslation(l, true);
    writeStored(l);
    apply(l);
    // Keep an explicit URL in step with the switch, or a reload would put the
    // old language back.
    const url = new URL(window.location.href);
    let changed = false;
    if (url.searchParams.has('lang') || !BUILTIN.includes(l)) {
      url.searchParams.set('lang', l);
      changed = true;
    }
    if (langFromPath(url.pathname)) {
      url.pathname = BUILTIN.includes(l) ? url.pathname.replace(PREFIX_RE, '/' + l) : stripLangPrefix(url.pathname);
      changed = true;
    }
    if (changed) window.history.replaceState(window.history.state, '', url.toString());
    setLangState(l);
  }, []);

  const value = useMemo(
    () => ({ lang, dir: LANGS[lang].dir, locale: LANGS[lang].locale, isRTL: LANGS[lang].dir === 'rtl', setLang, revision, translationStatus: translationStatus() }),
    [lang, setLang, revision],
  );
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n() {
  return useContext(I18nContext);
}

/* t(key, vars) bound to a component's own dictionary and the active language. */
export function useT(dict) {
  const { lang, revision } = useContext(I18nContext);
  return useCallback((key, vars) => translate(dict, lang, key, vars), [dict, lang, revision]);
}

// Only call this with authored static English strings, never account data.
export function useSourceT() {
  const { lang, revision } = useContext(I18nContext);
  return useCallback(source => sourceTranslation(source,lang), [lang,revision]);
}
