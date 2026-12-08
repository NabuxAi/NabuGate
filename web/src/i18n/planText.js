import { sourceTranslation, lookupOverride } from './autoTranslate.js';
// The built-in gateway plan also exists in older server configs without translations.
const builtin = {
  gateway: {
    fa: { name: 'کلیدهای گیت‌وی', description: 'دسترسی به کلیدهای خود سرور، با هزینهٔ مصرف جدا از اشتراک.' },
    en: { name: 'Gateway keys', description: 'Access to the server’s own keys, with usage billed separately from the subscription.' },
    ar: { name: 'مفاتيح البوابة', description: 'الوصول إلى مفاتيح الخادم، مع احتساب تكلفة الاستخدام بشكل منفصل عن الاشتراك.' },
  },
};

// Prefer deployment-supplied translations, then the legacy built-in plan.
// Unknown/custom offers retain their original text instead of being renamed.
export function planText(plan, field, lang, offers = []) {
  if (!plan) return '';
  const id = plan.id || plan.plan_id;
  const offer = offers.find(p => p.id === id);
  const translations = offer?.[field + '_i18n'] || plan[field + '_i18n'];
  const english = translations?.en || (id==='gateway' ? builtin.gateway.en[field] : undefined);
  const override = english ? lookupOverride(english,lang) : undefined;
  if (override !== undefined) return override;
  if (translations?.[lang]) return translations[lang];
  const raw = offer?.[field] || plan[field];
  const defaults = builtin[id];
  if (defaults && (!raw || Object.values(defaults).some(t => t[field] === raw)) && (!translations?.en || translations.en === defaults.en[field])) {
    return defaults[lang]?.[field] || sourceTranslation(defaults.en[field], lang);
  }
  return translations?.en || translations?.fa || raw || (field === 'name' ? id : '') || '';
}
