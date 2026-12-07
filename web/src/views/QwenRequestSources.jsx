import {useEffect,useState} from 'react';
import * as api from '../api.js';
import {useI18n} from '../i18n/index.jsx';

const D = {
  en:{title:'Request sources',sub:'Windows upstream attempts attributed to authenticated NabuGate projects. Five-minute totals; recent history survives restarts.',all:'All projects',project:'App / API project',active:'In flight',done:'Completed',failed:'Failed',input:'Input tokens',output:'Output tokens',operation:'Declared operation',kind:'Request type',alias:'Requested route',model:'Actual model',started:'Started',duration:'Duration',status:'Status',running:'Running',success:'Success',empty:'No attributed requests in this window.',missing:'Not declared',unavailable:'Request tracing unavailable.',loading:'Loading request sources…',note:'Only chat, streaming chat and embeddings routed through the monitored Windows provider are attributed. Direct Windows calls have no verified app identity. Operation is caller-declared. Text details are available for enabled projects only, with best-effort secret redaction, omitted attachments and tool arguments, and five-minute memory-only retention.',drop:'The bounded trace log dropped entries; totals may be incomplete.',estimate:'Estimated token counts',stream:'Streaming'},
  fa:{title:'منشأ درخواست‌ها',sub:'فراخوانی‌های ویندوز از پروژه‌های احراز هویت‌شده NabuGate آمار پنج دقیقه اخیر؛ تاریخچه پس از ری‌استارت باقی می‌ماند.',all:'همه پروژه‌ها',project:'اپلیکیشن / پروژه API',active:'در حال پردازش',done:'تکمیل‌شده',failed:'ناموفق',input:'توکن ورودی',output:'توکن خروجی',operation:'عملیات اعلام‌شده',kind:'نوع درخواست',alias:'مسیر درخواستی',model:'مدل واقعی',started:'شروع',duration:'مدت',status:'وضعیت',running:'در حال پردازش',success:'موفق',empty:'در این بازه درخواست منتسب ثبت نشده است.',missing:'اعلام نشده',unavailable:'ردیابی درخواست در دسترس نیست.',loading:'در حال دریافت منشأ درخواست‌ها…',note:'فقط چت، چت استریم و امبدینگ عبوری از مسیر ویندوز منتسب می‌شوند. درخواست مستقیم ویندوز هویت تأییدشده اپ ندارد. نوع عملیات اعلام‌شده توسط اپ است. جزئیات متنی پروژه‌های مجاز با حذف الگوهای شناخته‌شده اطلاعات حساس، بدون پیوست و آرگومان ابزار، فقط پنج دقیقه در حافظه قابل مشاهده‌اند.',drop:'ظرفیت گزارش پر شده؛ ممکن است آمار کامل نباشد.',estimate:'توکن تخمینی',stream:'استریم'},
  ar:{title:'مصادر الطلبات',sub:'محاولات Windows المنسوبة إلى مشاريع NabuGate الموثّقة آخر خمس دقائق؛ سجل الطلبات محفوظ بعد إعادة التشغيل.',all:'كل المشاريع',project:'التطبيق / مشروع API',active:'قيد المعالجة',done:'مكتملة',failed:'فاشلة',input:'رموز الإدخال',output:'رموز الإخراج',operation:'العملية المعلنة',kind:'نوع الطلب',alias:'المسار المطلوب',model:'النموذج الفعلي',started:'البداية',duration:'المدة',status:'الحالة',running:'قيد المعالجة',success:'ناجح',empty:'لا طلبات منسوبة في هذه الفترة.',missing:'غير معلنة',unavailable:'تتبّع الطلبات غير متاح.',loading:'جارٍ تحميل المصادر…',note:'تُنسب طلبات المحادثة والبث والتضمين المارة عبر مسار Windows فقط. لا هوية موثّقة للتطبيق في الطلبات المباشرة. العملية يعلنها التطبيق. تفاصيل النص للمشاريع المفعّلة فقط، مع إخفاء الأسرار المعروفة وحذف المرفقات ومعاملات الأدوات، لمدة خمس دقائق في الذاكرة.',drop:'تم تجاوز سعة السجل؛ قد تكون الإحصاءات غير مكتملة.',estimate:'رموز تقديرية',stream:'بث'},
};
const DETAILS={
  en:{open:'View details',close:'Close details',title:'Request details',input:'Input / prompt',output:'Model response',loading:'Loading details…',expired:'Details are unavailable or have expired.',cut:'Text truncated at the capture limit.',empty:'No text captured.',notice:'Admin only · text preview · recognized secrets redacted · attachments and tool arguments omitted. Redaction is best effort.'},
  fa:{open:'جزئیات',close:'بستن جزئیات',title:'جزئیات درخواست',input:'ورودی و پرامپت',output:'پاسخ مدل',loading:'در حال دریافت جزئیات…',expired:'جزئیات موجود نیست یا منقضی شده است.',cut:'متن به سقف ذخیره‌سازی رسیده و کوتاه شده است.',empty:'متنی ثبت نشده است.',notice:'فقط مدیر · پیش‌نمایش متن · حذف الگوهای شناخته‌شده اطلاعات حساس · بدون پیوست و آرگومان ابزار. حذف اطلاعات حساس تضمین مطلق نیست.'},
  ar:{open:'التفاصيل',close:'إغلاق التفاصيل',title:'تفاصيل الطلب',input:'الإدخال والتعليمات',output:'استجابة النموذج',loading:'جارٍ تحميل التفاصيل…',expired:'التفاصيل غير متاحة أو منتهية الصلاحية.',cut:'تم اقتطاع النص عند حد الالتقاط.',empty:'لم يُلتقط نص.',notice:'للمدير فقط · معاينة النص · إخفاء الأسرار المعروفة · بدون المرفقات ومعاملات الأدوات.'},
};
const OPS={
  'menu-concierge':['Menu concierge','دستیار منو','مساعد القائمة'],
  'workspace-assistant':['Workspace assistant','دستیار مدیریتی','مساعد مساحة العمل'],
  'workspace-translation':['Workspace translation','ترجمه پنل','ترجمة لوحة العمل'],
  'menu-translation':['Menu translation','ترجمه منو','ترجمة القائمة'],
  'menu-photo-import':['Menu photo import','استخراج منو از عکس','استيراد القائمة من الصور'],
  'menu-voice-import':['Menu voice import','استخراج منو از صدا','استيراد القائمة من الصوت'],
  'menu-link-import':['Menu link import','استخراج منو از لینک','استيراد القائمة من الرابط'],
  'theme-draft':['Theme draft','طراحی قالب','مسودة المظهر'],
  'release-writing':['Release notes','تولید متن انتشار','كتابة الإصدار'],
  'release-translation':['Release translation','ترجمه متن انتشار','ترجمة الإصدار'],
  'ui-translation':['UI translation','ترجمه رابط کاربری','ترجمة الواجهة'],
  'chat':['Chat','گفت‌وگو','محادثة'],
  'structured':['Structured JSON','خروجی JSON','JSON منظّم'],
  'tools':['Tool calling','فراخوانی ابزار','استدعاء الأدوات'],
  'tool-call':['Tool calling','فراخوانی ابزار','استدعاء الأدوات'],
  'vision':['Vision','تحلیل تصویر','تحليل الصور'],
  'embedding':['Embedding','امبدینگ','تضمين'],
  'translation':['Translation','ترجمه','ترجمة'],
  'summarization':['Summarization','خلاصه‌سازی','تلخيص'],
  'coding':['Coding','برنامه‌نویسی','برمجة'],
  'classification':['Classification','دسته‌بندی','تصنيف'],
};
const cell={padding:'5px 7px',borderTop:'1px solid var(--ng-border)',whiteSpace:'nowrap',textAlign:'start',fontSize:11};
const head={...cell,borderTop:0,color:'var(--ng-muted)',fontSize:12};
const number=n=>Number.isFinite(n)?n.toLocaleString():'—';
export default function QwenRequestSources(){
  const {lang}=useI18n();
  const t=D[lang]||D.en, label=x=>OPS[x]?.[lang==='fa'?1:lang==='ar'?2:0]||x;
  const [data,setData]=useState(null),[err,setErr]=useState(false),[project,setProject]=useState('');
  useEffect(()=>{
    let alive=true,timer,ctrl;
    async function poll(){
      if(!alive)return;
      if(document.hidden){timer=setTimeout(poll,2000);return;}
      ctrl=new AbortController();
      try{const r=await api.qwenRequests(ctrl.signal);if(alive){setData(r);setErr(false);}}
      catch{if(alive)setErr(true);}
      finally{if(alive)timer=setTimeout(poll,2000);}
    }
    poll();
    return()=>{alive=false;clearTimeout(timer);ctrl?.abort();};
  },[]);
  const projects=data?.projects||[], requests=data?.requests||[];
  const projectNames=[...new Set([...projects.map(p=>p.project),...requests.map(r=>r.project)])].sort();
  const selected=projectNames.includes(project)?project:'';
  const rows=requests.filter(r=>!selected||r.project===selected);
  const detailText=DETAILS[lang]||DETAILS.en;
  const [detailID,setDetailID]=useState(null);
  const [detail,setDetail]=useState(null);
  const [detailError,setDetailError]=useState(false);
  const detailRow=rows.find(r=>r.id===detailID && r.has_details);
  const detailStatus=detailRow?.status;
  useEffect(()=>{
    if(detailID===null || !detailStatus){setDetail(null);setDetailError(false);return;}
    let active=true;
    const controller=new AbortController();
    setDetail(null);setDetailError(false);
    api.qwenRequestDetail(detailID,controller.signal).then(result=>{if(active)setDetail(result);}).catch(()=>{if(active)setDetailError(true);});
    return()=>{active=false;controller.abort();};
  },[detailID,detailStatus]);
  function textBlock(value) {
    return <><pre dir="auto" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere',margin:'8px 0',padding:12,borderRadius:8,maxHeight:400,overflow:'auto',background:'var(--ng-surface-softer)',border:'1px solid var(--ng-border)',fontSize:12}}>{value?.text||detailText.empty}</pre>{value?.truncated&&<p style={{fontSize:12,color:'var(--ng-muted)'}}>{detailText.cut}</p>}</>;
  }

  return <section className="card">
    <div style={{display:'flex',justifyContent:'space-between',alignItems:'start',gap:12,flexWrap:'wrap'}}>
      <div><h3>{t.title}</h3><p style={{color:'var(--ng-muted)',fontSize:12}}>{t.sub}</p></div>
      <select aria-label={t.project} className="input" value={selected} onChange={e=>setProject(e.target.value)} style={{maxWidth:'100%'}}><option value="">{t.all}</option>{projectNames.map(p=><option key={p} value={p}>{p}</option>)}</select>
    </div>
    {err&&<p className="banner-error">{t.unavailable}</p>}
    {!data&&!err&&<p>{t.loading}</p>}
    {!!data?.dropped&&<p style={{color:'var(--ng-warn-text)'}}>{t.drop}</p>}
    {!!projects.length&&<div style={{overflowX:'auto',marginTop:12}}>
      <table style={{width:'100%',borderCollapse:'collapse'}}>
        <thead><tr>{['project','active','done','failed','input','output'].map(k=><th key={k} style={head}>{t[k]}</th>)}</tr></thead>
        <tbody>{projects.map(p=><tr key={p.project} onClick={()=>setProject(p.project===selected?'':p.project)} style={{cursor:'pointer',background:p.project===selected?'var(--ng-accent-soft)':undefined}}>
          <td dir="ltr" style={cell}><strong>{p.project}</strong></td>{['running','completed','failed','input_tokens','output_tokens'].map(k=><td key={k} style={cell}>{number(p[k])}</td>)}</tr>)}</tbody>
      </table>
    </div>}
    <div style={{overflowX:'auto',marginTop:16}}>
      <table style={{width:'100%',borderCollapse:'collapse'}}>
        <thead><tr>{['started','project','operation','kind','alias','model','status','duration','input','output'].map(k=><th key={k} style={head}>{t[k]}</th>)}<th style={head}>{detailText.open}</th></tr></thead>
        <tbody>{rows.map(r=><tr key={r.id}>
          <td dir="ltr" style={cell}>{new Date(r.started).toLocaleTimeString()}</td>
          <td dir="ltr" style={cell}><strong>{r.project}</strong></td>
          <td style={cell}>{r.operation?label(r.operation):t.missing}</td>
          <td style={cell}>{label(r.kind)}{r.stream?' · '+t.stream:''}</td>
          <td dir="ltr" style={cell}>{r.alias}</td><td dir="ltr" style={cell}>{r.provider}/{r.model}</td>
          <td style={cell}><span className={'badge '+(r.status==='success'?'badge-pass':(r.status==='failed'||r.status==='interrupted')?'badge-fail':'badge-muted')}>{t[r.status]||r.status}</span></td>
          <td dir="ltr" style={cell}>{(r.duration_ms/1000).toFixed(2)} s</td>
          <td style={cell} title={r.estimated?t.estimate:undefined}>{r.status==='running'?'—':number(r.input_tokens)+(r.estimated?' ~':'')}</td>
          <td style={cell} title={r.estimated?t.estimate:undefined}>{r.status==='running'?'—':number(r.output_tokens)+(r.estimated?' ~':'')}</td>
          <td style={cell}>{r.has_details?<button type="button" className="btn" aria-expanded={r.id===detailID} onClick={()=>setDetailID(r.id===detailID?null:r.id)}>{r.id===detailID?detailText.close:detailText.open}</button>:'—'}</td>
        </tr>)}
        {!rows.length&&data&&<tr><td colSpan="11" style={{...cell,color:'var(--ng-muted)'}}>{t.empty}</td></tr>}</tbody>
      </table>
    </div>
    {detailID!==null&&<section aria-label={detailText.title} style={{marginTop:16,border:'1px solid var(--ng-border)',borderRadius:10,padding:16}}>
      <div style={{display:'flex',alignItems:'center',justifyContent:'space-between',gap:12,flexWrap:'wrap'}}><h3>{detailText.title} · #{detailID}</h3><button type="button" className="btn" onClick={()=>setDetailID(null)}>{detailText.close}</button></div>
      {!detailRow||detailError?<p>{detailText.expired}</p>:!detail?<p>{detailText.loading}</p>:<>
        <p dir="ltr" className="mono">{detailRow.project} · {detailRow.provider}/{detailRow.model}</p>
        <h4>{detailText.input}</h4>{textBlock(detail.input)}
        <h4>{detailText.output}</h4>{textBlock(detail.output)}
        <p style={{fontSize:12,color:'var(--ng-muted)'}}>{detailText.notice}</p>
      </>}
    </section>}
    <p style={{color:'var(--ng-muted)',fontSize:12,marginTop:12}}>{t.note}</p>
  </section>;
}
