import { useEffect, useMemo, useState } from 'react';
import * as api from '../../api.js';
import { fmtDigits, fmtInt, useT } from '../../i18n/index.jsx';

/*
 * What each model costs, read live from the table requests are billed from
 * (internal/server/publicprices.go). If the gateway has no price to show, the
 * section says so instead of falling back to numbers written here, which would
 * be wrong the first time a price changes.
 */

const T = {
  fa: {
    title: 'قیمت هر مدل را پیش از ثبت‌نام ببینید',
    sub: 'این جدول از همان فهرستی خوانده می‌شود که درخواست‌ها با آن حساب می‌شوند. قیمت‌ها به دلار و برای یک میلیون توکن است.',
    model: 'مدل',
    input: 'ورودی',
    output: 'خروجی',
    sample: 'یک درخواست کدنویسی',
    sampleNote: 'ستون آخر، یک درخواست با {input} توکن ورودی و {output} توکن خروجی را حساب می‌کند.',
    filter: 'نمایش مدل‌ها',
    all: 'همه',
    other: 'بقیه',
    more: 'نمایش هر {n} مدل',
    less: 'نمایش کمتر',
    loading: 'در حال خواندن قیمت‌ها…',
    empty: 'فهرست قیمت الان در دسترس نیست. قیمت هر مدل در صفحهٔ مدل‌های پنل هم هست.',
  },
  en: {
    title: 'See what every model costs before you sign up',
    sub: 'This table is read from the same list requests are billed from. Prices are in US dollars per million tokens.',
    model: 'Model',
    input: 'Input',
    output: 'Output',
    sample: 'One coding request',
    sampleNote: 'The last column prices one request of {input} input tokens and {output} output tokens.',
    filter: 'Show models',
    all: 'All',
    other: 'Others',
    more: 'Show all {n} models',
    less: 'Show fewer',
    loading: 'Reading prices…',
    empty: 'The price list isn’t available right now. Every model’s price is also on the console’s Models page.',
  },
  ar: {
    title: 'اطّلع على سعر كل نموذج قبل التسجيل',
    sub: 'يُقرأ هذا الجدول من القائمة نفسها التي تُحاسَب بها الطلبات. الأسعار بالدولار لكل مليون رمز.',
    model: 'النموذج',
    input: 'الإدخال',
    output: 'الإخراج',
    sample: 'طلب برمجة واحد',
    sampleNote: 'يحسب العمود الأخير طلبًا واحدًا فيه {input} رمز إدخال و{output} رمز إخراج.',
    filter: 'عرض النماذج',
    all: 'الكل',
    other: 'أخرى',
    more: 'عرض كل النماذج ({n})',
    less: 'عرض أقل',
    loading: 'جارٍ قراءة الأسعار…',
    empty: 'قائمة الأسعار غير متاحة الآن. سعر كل نموذج موجود أيضًا في صفحة النماذج في اللوحة.',
  },
};

const FAMILIES = [
  ['claude', 'Claude', /claude/],
  ['gpt', 'GPT', /gpt/],
  ['gemini', 'Gemini', /gemini/],
];
const familyOf = (name) => FAMILIES.find(([, , re]) => re.test(name))?.[0] || 'other';
// Before "show all": this many of one family, or of each when all are shown.
const FEW = { one: 8, each: 4 };
const SAMPLE = { input: 8500, output: 1800 };
// Enough decimals to be the price and not a rounding of it: $0.435 is neither
// $0.43 nor $0.44, and a request for a third of a cent is not free.
const money = (v, min) => {
  let digits = min;
  while (digits < 4 && Math.abs(v - Number(v.toFixed(digits))) > 5e-6) digits += 1;
  return fmtDigits('$' + v.toFixed(digits));
};
const costOf = (r) => (r.input * SAMPLE.input + r.output * SAMPLE.output) / 1e6;

export default function PriceBoard() {
  const t = useT(T);
  const [rows, setRows] = useState(null);
  const [family, setFamily] = useState('all');
  const [open, setOpen] = useState(false);

  useEffect(() => {
    let live = true;
    api.publicPrices()
      .then((list) => { if (live) setRows(Array.isArray(list) ? list : []); })
      .catch(() => { if (live) setRows([]); });
    return () => { live = false; };
  }, []);

  // Claude first, because that is what most visitors came to price; inside a
  // family the real model names before the nabu-* aliases, then dearest first.
  const sorted = useMemo(() => {
    const rank = (r) => { const i = FAMILIES.findIndex(([id]) => id === familyOf(r.model)); return i < 0 ? FAMILIES.length : i; };
    const alias = (r) => (r.model.startsWith('nabu-') ? 1 : 0);
    return [...(rows || [])].sort((a, b) => rank(a) - rank(b) || alias(a) - alias(b) || b.output - a.output);
  }, [rows]);
  const families = [...new Set(sorted.map((r) => familyOf(r.model)))];
  const inFamily = family === 'all' ? sorted : sorted.filter((r) => familyOf(r.model) === family);
  const few = family === 'all'
    ? families.flatMap((id) => sorted.filter((r) => familyOf(r.model) === id).slice(0, FEW.each))
    : inFamily.slice(0, FEW.one);
  const shown = open ? inFamily : few;
  const label = (id) => FAMILIES.find(([f]) => f === id)?.[1] || t(id);

  return (
    <section id="prices" className="lp-section">
      <div className="lp-container cn-prices">
        <header className="cn-head">
          <h2 className="cn-h2">{t('title')}</h2>
          <p>{t('sub')}</p>
        </header>
        {!sorted.length ? (
          <p className="cn-prices-empty" role="status">{rows ? t('empty') : t('loading')}</p>
        ) : (
          <div className="cn-prices-body">
            {families.length > 1 && (
              <div className="cn-filter" role="group" aria-label={t('filter')}>
                {['all', ...families].map((id) => (
                  <button key={id} type="button" aria-pressed={family === id} onClick={() => { setFamily(id); setOpen(false); }}>{label(id)}</button>
                ))}
              </div>
            )}
            <div className="cn-table-wrap">
              <table className="cn-table">
                <thead>
                  <tr><th scope="col">{t('model')}</th><th scope="col">{t('input')}</th><th scope="col">{t('output')}</th><th scope="col">{t('sample')}</th></tr>
                </thead>
                <tbody>
                  {shown.map((r) => (
                    <tr key={r.model}>
                      <th scope="row"><bdi dir="ltr">{r.model}</bdi></th>
                      <td><bdi dir="ltr">{money(r.input, 2)}</bdi></td>
                      <td><bdi dir="ltr">{money(r.output, 2)}</bdi></td>
                      <td><bdi dir="ltr">{money(costOf(r), 3)}</bdi></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="cn-prices-foot">
              {inFamily.length > few.length && (
                <button type="button" className="lp-btn lp-btn-outline" onClick={() => setOpen((v) => !v)}>
                  {open ? t('less') : t('more', { n: fmtInt(inFamily.length) })}
                </button>
              )}
              <p>{t('sampleNote', { input: fmtInt(SAMPLE.input), output: fmtInt(SAMPLE.output) })}</p>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
