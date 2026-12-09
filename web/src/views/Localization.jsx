import { useEffect, useMemo, useState } from 'react';
import Layout from '../components/Layout.jsx';
import Icon from '../components/Icon.jsx';
import * as api from '../api.js';
import { LANGS, useT, fmtInt } from '../i18n/index.jsx';
import { readTranslationPack, replaceLocaleOverrides } from '../i18n/autoTranslate.js';

const T = {
 en: {
 title:'Localization', subtitle:'Manage published translations across all registered languages.', language:'Language', covered:'Translated source strings', missing:'Missing strings', edited:'Published overrides', total:'Catalog strings', search:'Search text or source file', all:'All strings', missingOnly:'Missing only', overrides:'Overrides only', source:'English source', translation:'Translation', save:'Publish changes', discard:'Discard edits', reset:'Use bundled translation', export:'Export language JSON', import:'Import JSON', saved:'Translations published.', loading:'Loading translations…', failed:'Could not load or save translations.', invalid:'Invalid translation or interpolation placeholders.', empty:'No matching strings.', previous:'Previous', next:'Next', page:'Page {n} of {total}', changes:'Unsaved changes: {n}', note:'Coverage counts extracted static strings, not a guarantee of complete localization of every screen or video.', bulk:'JSON import stages a batch. Review it before publishing.', fallback:'English fallback', files:'Source files', imported:'Imported {n} entries; publish to make them live.', keep:'Select another language after saving or discarding your edits.', cancel:'Cancel', edit:'Edit translation',
 },
 fa: {
 title:'مدیریت ترجمه‌ها', subtitle:'مدیریت ترجمه‌های منتشرشده در تمام زبان‌های ثبت‌شده.', language:'زبان', covered:'متن‌های دارای ترجمه', missing:'متن‌های ناقص', edited:'اصلاحات منتشرشده', total:'متن‌های کاتالوگ', search:'جستجوی متن یا فایل سورس', all:'همه متن‌ها', missingOnly:'فقط ناقص‌ها', overrides:'فقط اصلاحات', source:'متن مرجع انگلیسی', translation:'ترجمه', save:'انتشار تغییرات', discard:'لغو ویرایش‌ها', reset:'بازگشت به ترجمه پیش‌فرض', export:'خروجی JSON زبان', import:'ورود JSON', saved:'ترجمه‌ها منتشر شدند.', loading:'در حال بارگیری ترجمه‌ها…', failed:'بارگیری یا ذخیره ترجمه‌ها ناموفق بود.', invalid:'ترجمه یا متغیرهای متن نامعتبر هستند.', empty:'متن مطابق پیدا نشد.', previous:'قبلی', next:'بعدی', page:'صفحه {n} از {total}', changes:'تغییرات ذخیره‌نشده: {n}', note:'پوشش بر اساس متن‌های ثابت استخراج‌شده است، نه تضمین ترجمه کامل همه صفحات یا ویدیوها.', bulk:'فایل JSON تغییرات را آماده می‌کند؛ پیش از انتشار بررسی کنید.', fallback:'متن جایگزین انگلیسی', files:'فایل‌های سورس', imported:'{n} ترجمه وارد شد؛ برای اعمال آن‌ها انتشار را بزنید.', keep:'قبل از تغییر زبان، تغییرات را منتشر یا لغو کنید.', cancel:'لغو', edit:'ویرایش ترجمه',
 },
 ar: {
 title:'إدارة الترجمة', subtitle:'إدارة الترجمات المنشورة في جميع اللغات المسجلة.', language:'اللغة', covered:'النصوص المترجمة', missing:'النصوص الناقصة', edited:'التعديلات المنشورة', total:'نصوص الفهرس', search:'ابحث في النص أو ملف المصدر', all:'جميع النصوص', missingOnly:'الناقصة فقط', overrides:'التعديلات فقط', source:'النص الإنجليزي المرجعي', translation:'الترجمة', save:'نشر التغييرات', discard:'إلغاء التعديلات', reset:'استعادة الترجمة المضمنة', export:'تصدير JSON للغة', import:'استيراد JSON', saved:'تم نشر الترجمات.', loading:'جارٍ تحميل الترجمات…', failed:'تعذر تحميل الترجمات أو حفظها.', invalid:'الترجمة أو المتغيرات غير صالحة.', empty:'لا توجد نصوص مطابقة.', previous:'السابق', next:'التالي', page:'الصفحة {n} من {total}', changes:'تغييرات غير محفوظة: {n}', note:'التغطية تحسب النصوص الثابتة المستخرجة، ولا تضمن ترجمة جميع الشاشات أو الفيديوهات.', bulk:'يجهز استيراد JSON دفعة للمراجعة قبل النشر.', fallback:'النص الإنجليزي البديل', files:'ملفات المصدر', imported:'تم استيراد {n} ترجمة؛ انشرها لتفعيلها.', keep:'احفظ تعديلاتك أو ألغها قبل تغيير اللغة.', cancel:'إلغاء', edit:'تعديل الترجمة',
 },
};
const PAGE_SIZE=25;
const own=(obj,key)=>Object.hasOwn(obj,key);
const vars=s=>(s.match(/\{\w+\}/g)||[]).sort().join('|');
const valid=(source,value)=>typeof value==='string' && !!value.trim() && vars(source)===vars(value);

export default function Localization(){
 const t=useT(T);
 const [manifest,setManifest]=useState(null);
 const [lang,setLang]=useState('ar');
 const [pack,setPack]=useState({});
 const [published,setPublished]=useState({});
 const [draft,setDraft]=useState({});
 const [query,setQuery]=useState('');
 const [filter,setFilter]=useState('missing');
 const [page,setPage]=useState(0);
 const [busy,setBusy]=useState(false);
 const [loading,setLoading]=useState(true);
 const [notice,setNotice]=useState(null);
 useEffect(()=>{let live=true;api.localizationCatalog().then(m=>{if(live)setManifest(m)}).catch(()=>{if(live)setNotice({key:'failed'})});return()=>{live=false}},[]);
 useEffect(()=>{
  let live=true;setLoading(true);setNotice(null);setDraft({});setPage(0);setPublished({});setPack({});
  Promise.all([readTranslationPack(lang),api.localizationOverrides(lang)]).then(([base,data])=>{
   if(live){setPack(base);setPublished(data.translations||{});setLoading(false)}
  }).catch(()=>{if(live){setNotice({key:'failed'});setLoading(false)}});
  return()=>{live=false};
 },[lang]);
 const sources=manifest?.sources||[];
 const base=useMemo(()=>({...pack,...(manifest?.native?.[lang]||{})}),[manifest,pack,lang]);
 const bundled=source=>lang==='en'?source:base[source];
 const value=source=>own(draft,source)?(draft[source]??bundled(source)??''):(published[source]??bundled(source)??'');
 const effective=source=>published[source]??bundled(source);
 const count=sources.filter(s=>valid(s.text,effective(s.text))).length;
 const dirty=Object.keys(draft).length;
 const visible=sources.filter(s=>{
  if(filter==='missing'&&valid(s.text,effective(s.text))&&!own(draft,s.text))return false;
  if(filter==='overrides'&&!own(published,s.text)&&!own(draft,s.text))return false;
  return !query||[s.text,value(s.text),...(s.files||[])].some(x=>String(x).toLowerCase().includes(query.toLowerCase()));
 });
 const pages=Math.max(1,Math.ceil(visible.length/PAGE_SIZE));
 const current=Math.min(page,pages-1);
 const edit=(key,next)=>setDraft(d=>({...d,[key]:next}));
 const publish=async()=>{
  if(!dirty||busy||loading)return;
  if(Object.entries(draft).some(([s,v])=>v!==null&&!valid(s,v))){setNotice({key:'invalid'});return;}
  setBusy(true);setNotice(null);
  try{
   const data=await api.saveLocalization(lang,draft);
   setPublished(data.translations||{});replaceLocaleOverrides(lang,data.translations||{});setDraft({});setNotice({key:'saved'});
  }catch{setNotice({key:'failed'});}finally{setBusy(false)}
 };
 const exportPack=()=>{
  const result=Object.fromEntries(sources.filter(s=>valid(s.text,effective(s.text))).map(s=>[s.text,effective(s.text)]));
  const blob=new Blob([JSON.stringify(result,null,2)],{type:'application/json'});
  const url=URL.createObjectURL(blob);const a=document.createElement('a');a.href=url;a.download='nabugate-'+lang+'.json';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);
 };
 const importPack=async e=>{
  const file=e.target.files?.[0];e.target.value='';if(!file)return;
  try{
   if(file.size>4*1024*1024)throw Error();
   const data=JSON.parse(await file.text());
   if(!data||Array.isArray(data)||typeof data!=='object')throw Error();
   const allowed=new Set(sources.map(s=>s.text));const entries=Object.entries(data);
   if(!entries.length||entries.some(([s,v])=>!allowed.has(s)||!valid(s,v)))throw Error();
   setDraft(d=>({...d,...data}));setFilter('all');setPage(0);setNotice({key:'imported',vars:{n:fmtInt(entries.length)}});
  }catch{setNotice({key:'invalid'})}
 };
 return <Layout title={t('title')} subtitle={t('subtitle')}>
  <div className="card">
   <div style={{display:'flex',gap:12,flexWrap:'wrap',alignItems:'end'}}>
    <label style={{flex:'1 1 220px'}}>{t('language')}<select className="input" style={{width:'100%',marginTop:6}} value={lang} disabled={loading||busy||!!dirty} onChange={e=>setLang(e.target.value)}>{Object.values(LANGS).map(l=><option key={l.code} value={l.code} lang={l.code}>{l.name} ({l.code.toUpperCase()})</option>)}</select></label>
    <button className="btn btn-ghost" onClick={exportPack} disabled={!manifest||loading||busy}>{t('export')}</button>
    <label className="btn btn-ghost" style={{cursor:loading||busy?'default':'pointer'}}>{t('import')}<input type="file" accept="application/json,.json" style={{display:'none'}} disabled={!manifest||loading||busy} onChange={importPack}/></label>
   </div>
   <p className="muted" style={{fontSize:12,marginTop:10}}>{t('bulk')}</p>
   {dirty>0&&<p className="muted">{t('keep')}</p>}
   <div style={{display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(115px,1fr))',gap:12,marginTop:16}}>
    {[[t('total'),sources.length],[t('covered'),count],[t('missing'),sources.length-count],[t('edited'),Object.keys(published).length]].map(([label,n])=><div key={label} className="card card-flat"><div className="muted" style={{fontSize:12}}>{label}</div><strong style={{fontSize:24}}>{fmtInt(n)}</strong></div>)}
   </div>
   <progress aria-label={t('covered')} style={{width:'100%',marginTop:14,accentColor:'var(--ng-accent,#4f8cff)'}} max={Math.max(1,sources.length)} value={count}/>
   <p className="muted" style={{fontSize:12}}>{t('note')}</p>
  </div>
  <div className="card">
   <div style={{display:'flex',gap:8,flexWrap:'wrap',alignItems:'center'}}>
    <input className="input" style={{flex:'1 1 200px'}} aria-label={t('search')} placeholder={t('search')} value={query} onChange={e=>{setQuery(e.target.value);setPage(0)}}/>
    <select className="input" aria-label={t('all')} value={filter} onChange={e=>{setFilter(e.target.value);setPage(0)}}><option value="missing">{t('missingOnly')}</option><option value="all">{t('all')}</option><option value="overrides">{t('overrides')}</option></select>
    <button className="btn btn-ghost" disabled={!dirty||busy} onClick={()=>{setDraft({});setNotice(null)}}>{t('discard')}</button>
    <button className="btn btn-primary" disabled={!dirty||busy||loading} onClick={publish}>{t('save')}</button>
   </div>
   {dirty>0&&<p className="muted">{t('changes',{n:fmtInt(dirty)})}</p>}
   {notice&&<p role="status" className={notice.key==='failed'||notice.key==='invalid'?'banner-error':'muted'}>{t(notice.key,notice.vars)}</p>}
   {loading||!manifest?<p>{t('loading')}</p>:visible.length===0?<p className="muted">{t('empty')}</p>:visible.slice(current*PAGE_SIZE,(current+1)*PAGE_SIZE).map(item=>
    <div key={item.text} style={{borderTop:'1px solid var(--ng-border)',padding:'14px 0'}}>
     <div style={{display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(min(220px,100%),1fr))',gap:12}}>
      <div><small className="muted">{t('source')}</small><div dir="ltr" style={{overflowWrap:'anywhere',whiteSpace:'pre-wrap'}}>{item.text}</div><small className="muted" dir="ltr">{item.files?.join(' · ')}</small></div>
      <label><small className="muted">{t('translation')}</small><textarea className="input" aria-label={t('edit')} dir={LANGS[lang].dir} lang={lang} style={{width:'100%',minHeight:78,resize:'vertical'}} value={value(item.text)} placeholder={t('fallback')} disabled={busy} onChange={e=>edit(item.text,e.target.value)}/>{own(published,item.text)||own(draft,item.text)?<button className="btn btn-sm btn-ghost" disabled={busy} onClick={()=>edit(item.text,null)}>{t('reset')}</button>:null}</label>
     </div>
    </div>
   )}
   <div style={{display:'flex',justifyContent:'space-between',alignItems:'center',gap:8}}>
    <button className="btn btn-ghost" disabled={current===0} onClick={()=>setPage(current-1)}>{t('previous')}</button><small className="muted">{t('page',{n:fmtInt(current+1),total:fmtInt(pages)})}</small><button className="btn btn-ghost" disabled={current+1>=pages} onClick={()=>setPage(current+1)}>{t('next')}</button>
   </div>
  </div>
 </Layout>;
}
