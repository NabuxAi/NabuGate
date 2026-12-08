// ISO 639-1 language registry; a locale is not a promise that all UI copy is translated.
// Keep the built-in public SEO routes separate from additional selectable locales.
export const BUILTIN = ['fa', 'en', 'ar'];
export const RTL = new Set('ar fa he ur ps sd ug dv yi ks'.split(' '));
const codes = 'aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo br bs ca ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st su sv sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu'.split(' ');
const localeOverrides = { fa: 'fa-IR', en: 'en-US', zh: 'zh-Hans', pt: 'pt-PT' };
const nativeName = code => {
  try { return new Intl.DisplayNames([code], { type: 'language' }).of(code); }
  catch { return code.toUpperCase(); }
};
const base = codes.map(code => [code, {
  code, dir: RTL.has(code) ? 'rtl' : 'ltr', name: nativeName(code),
  short: code.toUpperCase(), locale: localeOverrides[code] || code,
}]);
export const LANGS = Object.fromEntries(base);
Object.assign(LANGS.fa, { name: 'فارسی', short: 'فا' });
Object.assign(LANGS.ar, { name: 'العربية', short: 'عر' });
Object.assign(LANGS.en, { name: 'English', short: 'EN' });
export const supportedLanguage = value => {
  if (typeof value !== 'string') return null;
  const code = value.toLowerCase().split('-')[0];
  return Object.hasOwn(LANGS, code) ? code : null;
};
