import coverage from './coverage.generated.json';
// Only static application strings enter this queue. No account data, keys,
// requests, API responses, or typed input are translated or transmitted.
const files = import.meta.glob('./catalogs/*.json', { import: 'default' });
const loaders = Object.fromEntries(Object.entries(files).map(([file, load]) => [file.split('/').pop().slice(0,-5), load]));
const packs = Object.create(null);
const overrides = new Map();
const overrideLoads = new Map();
const overrideVersions = new Map();
const packLoads = new Map();
const sessions = new Map();
const cache = new Map();
const listeners = new Set();
let revision = 0;
let active = 'en';
let engine = null;
let status = 'builtin';
let pending = new Set();
let running = false;
let generation = 0;
const MAX_CACHE = 10000;
const variables = s => (s.match(/\{\w+\}/g) || []).sort().join('|');
const publish = () => { revision++; listeners.forEach(fn => fn()); };
export const subscribeTranslation = fn => { listeners.add(fn); return () => listeners.delete(fn); };
export const translationRevision = () => revision;
export const translationStatus = () => status;
export const hasPack = lang => Object.hasOwn(loaders, lang);
export const isCompletePack = lang => coverage.complete.includes(lang);
export async function readTranslationPack(lang) {
  if (packs[lang]) return packs[lang];
  if (!hasPack(lang)) return {};
  if (!packLoads.has(lang)) {
    const promise = loaders[lang]().then(data => { packs[lang] = data; publish(); return data; }).catch(() => ({})).finally(() => packLoads.delete(lang));
    packLoads.set(lang, promise);
  }
  return packLoads.get(lang);
}
function loadPack(lang) { void readTranslationPack(lang); }
export function replaceLocaleOverrides(lang, values) {
  const safe = Object.create(null);
  if (values && typeof values === 'object' && !Array.isArray(values)) {
    for (const [source,value] of Object.entries(values)) if (valid(source,value)) safe[source] = value;
  }
  overrideVersions.set(lang,(overrideVersions.get(lang)||0)+1);
  overrides.set(lang,safe);
  publish();
}
export function lookupOverride(source, lang) {
  return overrides.get(lang)?.[source];
}
async function loadOverrides(lang) {
  if (overrideLoads.has(lang)) return overrideLoads.get(lang);
  const version=overrideVersions.get(lang)||0;
  const request = fetch('/api/public/localization/'+encodeURIComponent(lang), { credentials:'omit', cache:'no-store', signal:AbortSignal.timeout(5000) })
    .then(r=>r.ok?r.json():null).then(d=>{if(d?.translations&&(overrideVersions.get(lang)||0)===version)replaceLocaleOverrides(lang,d.translations);}).catch(()=>{})
    .finally(()=>overrideLoads.delete(lang));
  overrideLoads.set(lang,request);
  return request;
}
export const packCount = lang => Object.keys(packs[lang] || {}).length;

function valid(source, translated) {
  return typeof translated === 'string' && translated.trim() && variables(source) === variables(translated);
}

export function sourceTranslation(source, lang) {
  if (typeof source !== 'string' || !source || !/[A-Za-z]/.test(source) || /^\/(?:[^\s{}]+\/)*[^\s{}]+\.(?:jpg|png|webp|svg|mp4|webm|json|js|css|woff2?)$/i.test(source)) return source;
  const override = lookupOverride(source,lang);
  if (override !== undefined) return override;
  if (lang === 'en') return source;
  const packaged = packs[lang]?.[source];
  if (valid(source, packaged)) return packaged;
  if (lang === 'fa') return source;
  const key = lang + '\0' + source;
  const found = cache.get(key);
  if (found !== undefined) return found;
  if (lang === active && status === 'ready' && engine && pending.size < 2000) {
    pending.add(source);
    queueMicrotask(drain);
  }
  return source;
}

async function drain() {
  if (running || !engine || status !== 'ready') return;
  running = true;
  const epoch = generation, translator = engine, lang = active;
  try {
    while (epoch === generation && pending.size) {
      const batch = [...pending].slice(0,8);
      batch.forEach(s => pending.delete(s));
      const results = await Promise.all(batch.map(async source => {
        try {
          // Reject changes to interpolation placeholders. Never interpolate
          // user values before translation, and leave code identifiers intact.
          if (cache.has(lang+'\0'+source) || valid(source,packs[lang]?.[source])) return [source, packs[lang]?.[source] || cache.get(lang+'\0'+source)];
          const value = await translator.translate(source);
          return [source, valid(source,value) ? value : source];
        } catch { return [source,source]; }
      }));
      if (epoch !== generation) break;
      for (const [source,value] of results) {
        if (cache.size >= MAX_CACHE) cache.delete(cache.keys().next().value);
        cache.set(lang+'\0'+source,value);
      }
      publish();
    }
  } finally {
    running = false;
    if (pending.size && engine && status === 'ready') queueMicrotask(drain);
  }
}

export async function activateTranslation(lang, interactive = false) {
  const epoch = ++generation;
  active = lang;
  loadPack(lang);
  void loadOverrides(lang);
  engine = null;
  pending = new Set();
  const complete = isCompletePack(lang);
  status = complete ? 'builtin' : 'checking';
  publish();
  if (complete) return;
  if (sessions.has(lang)) {
    engine = sessions.get(lang);
    status = 'ready';
    publish();
    return;
  }
  const api = globalThis.Translator;
  if (!api || typeof api.create !== 'function') {
    status = (hasPack(lang) || lang === 'ar') ? 'partial' : 'unavailable';
    publish();
    return;
  }
  try {
    const options = { sourceLanguage: 'en', targetLanguage: lang };
    const availability = await api.availability(options);
    if (epoch !== generation) return;
    if (availability === 'unavailable' || (!interactive && availability !== 'available')) {
      status = availability === 'unavailable' ? ((hasPack(lang) || lang === 'ar') ? 'partial' : 'unavailable') : 'download';
      publish();
      return;
    }
    status = 'loading';
    publish();
    const translator = await api.create(options);
    if (epoch !== generation) { translator.destroy?.(); return; }
    if (sessions.size >= 3) {
      const old = sessions.keys().next().value;
      sessions.get(old)?.destroy?.();
      sessions.delete(old);
    }
    sessions.set(lang, translator);
    engine = translator;
    status = 'ready';
  } catch {
    if (epoch !== generation) return;
    status = (hasPack(lang) || lang === 'ar') ? 'partial' : 'unavailable';
  }
  publish();
}
