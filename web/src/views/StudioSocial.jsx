import {useEffect,useState,useRef} from 'react';
import {useT} from '../i18n/index.jsx';
import * as api from '../api.js';
const T={
 en:{
  teams:'Shared workspaces',teamNote:'Owners manage invitations; contributors may attach their own project keys; viewers see aggregate reports only. Attaching a key shares its recorded month-to-date charges, including before joining. Credentials and balances remain separate. Invitations appear here for the invited account; no email is sent.',
  create:'Create workspace',name:'Workspace name',invite:'Invite member',email:'Account email',role:'Role',owner:'Owner',contributor:'Contributor',viewer:'Viewer',invited:'Invited',active:'Active',accept:'Accept invitation',remove:'Remove',leave:'Leave workspace',deleteTeam:'Delete workspace',detach:'No shared workspace',assign:'Assign project',projects:'Projects',today:'Today (UTC)',month:'Month (UTC)',members:'Members',spend:'Spend by member',refresh:'Refresh',save:'Save',saved:'Saved',loading:'Loading…',emptyTeams:'No shared workspaces yet.',
  freeCatalog:'Community templates',catalogNote:'Submit a reusable prompt for administrator review. Approved templates are visible to signed-in users. No sale, commission or payout is involved; model usage is charged normally. Do not submit private information or API keys.',
  submit:'Submit for review',title:'Title',description:'Description',model:'Model',prompt:'Reusable prompt',pending:'Pending review',published:'Published',rejected:'Rejected',withdraw:'Withdraw',approve:'Approve publication',reject:'Reject',use:'Use in Playground',noListings:'No community templates yet.',mine:'Your submission',choose:'Choose model',
 },
 fa:{
  teams:'فضای کاری مشترک',teamNote:'مالک دعوت‌ها را مدیریت می‌کند؛ مشارکت‌کننده می‌تواند پروژه‌های خودش را متصل کند و ناظر فقط گزارش تجمیعی می‌بیند. اتصال کلید هزینه ثبت‌شده از ابتدای ماه، حتی قبل از عضویت، را به اشتراک می‌گذارد. کلیدها و موجودی‌ها جدا می‌مانند. دعوت در همین بخش برای حساب مقصد ظاهر می‌شود؛ ایمیل ارسال نمی‌شود.',
  create:'ایجاد فضای کاری',name:'نام فضای کاری',invite:'دعوت عضو',email:'ایمیل حساب',role:'نقش',owner:'مالک',contributor:'مشارکت‌کننده',viewer:'ناظر',invited:'دعوت‌شده',active:'فعال',accept:'پذیرش دعوت',remove:'حذف',leave:'خروج از فضای کاری',deleteTeam:'حذف فضای کاری',detach:'بدون فضای مشترک',assign:'اتصال پروژه',projects:'پروژه‌ها',today:'امروز (UTC)',month:'این ماه (UTC)',members:'اعضا',spend:'مصرف به تفکیک عضو',refresh:'تازه‌سازی',save:'ذخیره',saved:'ذخیره شد',loading:'در حال بارگذاری…',emptyTeams:'هنوز فضای کاری مشترک ندارید.',
  freeCatalog:'تمپلیت‌های جامعه',catalogNote:'دستور قابل استفاده مجدد را برای بررسی مدیر ثبت کنید. موارد تأییدشده به کاربران واردشده نمایش داده می‌شوند. فروش، کمیسیون و تسویه ندارد؛ مصرف مدل طبق تعرفه حساب می‌شود. اطلاعات خصوصی یا کلید API را ارسال نکنید.',
  submit:'ارسال برای بررسی',title:'عنوان',description:'توضیحات',model:'مدل',prompt:'دستور قابل استفاده مجدد',pending:'در انتظار بررسی',published:'منتشرشده',rejected:'ردشده',withdraw:'لغو انتشار',approve:'تأیید انتشار',reject:'رد',use:'استفاده در محیط آزمایش',noListings:'هنوز تمپلیت جامعه وجود ندارد.',mine:'ارسال شما',choose:'انتخاب مدل',
 },
 ar:{
  teams:'مساحات العمل المشتركة',teamNote:'يدير المالك الدعوات، ويربط المساهم مشاريعه الخاصة، ويرى المشاهد التقارير الإجمالية فقط. يشارك الربط تكلفة الشهر المسجلة حتى قبل الانضمام. تبقى المفاتيح والأرصدة منفصلة. تظهر الدعوة للحساب المدعو هنا دون إرسال بريد.',
  create:'إنشاء مساحة عمل',name:'اسم المساحة',invite:'دعوة عضو',email:'بريد الحساب',role:'الدور',owner:'المالك',contributor:'مساهم',viewer:'مشاهد',invited:'مدعو',active:'نشط',accept:'قبول الدعوة',remove:'إزالة',leave:'مغادرة المساحة',deleteTeam:'حذف المساحة',detach:'بلا مساحة مشتركة',assign:'ربط مشروع',projects:'المشاريع',today:'اليوم (UTC)',month:'هذا الشهر (UTC)',members:'الأعضاء',spend:'إنفاق الأعضاء',refresh:'تحديث',save:'حفظ',saved:'تم الحفظ',loading:'جارٍ التحميل…',emptyTeams:'لا توجد مساحات مشتركة بعد.',
  freeCatalog:'قوالب المجتمع',catalogNote:'أرسل تعليمات قابلة لإعادة الاستخدام للمراجعة. تظهر القوالب المعتمدة للمستخدمين المسجلين. لا بيع أو عمولة أو تحويل؛ تحتسب تكلفة استخدام النموذج. لا ترسل بيانات خاصة أو مفاتيح API.',
  submit:'إرسال للمراجعة',title:'العنوان',description:'الوصف',model:'النموذج',prompt:'التعليمات',pending:'قيد المراجعة',published:'منشور',rejected:'مرفوض',withdraw:'سحب',approve:'اعتماد النشر',reject:'رفض',use:'استخدم في المختبر',noListings:'لا توجد قوالب مجتمع بعد.',mine:'قالبك',choose:'اختر النموذج',
 }
};
const dollars=n=>typeof n==='number'?'$'+n.toFixed(3):'—';
function useMutation() {
 const [busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState('');
 const lock=useRef(false);
 const run=async fn=>{if(lock.current)return;lock.current=true;setBusy(true);setError('');setNotice('');try{await fn();return true}catch(e){setError(e.message)}finally{lock.current=false;setBusy(false)}};
 return {busy,error,notice,setNotice,run};
}
function Notices({state}) {return <>{state.error&&<div className="banner-error" role="alert">{state.error}</div>}{state.notice&&<div className="banner-ok" role="status">{state.notice}</div>}</>}
export function TeamsPanel(){
 const t=useT(T),state=useMutation();
 const [teams,setTeams]=useState([]),[projects,setProjects]=useState([]),[name,setName]=useState(''),[invites,setInvites]=useState({}),[assign,setAssign]=useState({});
 const applyProjects=r=>{const rows=r.projects||[];setProjects(rows);setAssign(Object.fromEntries(rows.map(p=>[p.name,p.team_id||''])))};
 const load=async()=>{const [a,b]=await Promise.all([api.studioTeams(),api.studioProjects()]);setTeams(a.teams||[]);applyProjects(b)};
 useEffect(()=>{state.run(load)},[]);
 const mutate=fn=>state.run(async()=>{await fn();await load();state.setNotice(t('saved'))});
 const invite=(id,key,value)=>setInvites(x=>({...x,[id]:{...x[id],[key]:value}}));
 const available=teams.filter(x=>x.status==='active'&&['owner','contributor'].includes(x.role));
 return <section className="studio-form"><div className="card studio-form"><div className="card-head"><h3>{t('teams')}</h3><button className="btn btn-outline btn-sm" onClick={()=>state.run(load)} disabled={state.busy}>{t('refresh')}</button></div><p className="muted">{t('teamNote')}</p><form className="studio-actions" onSubmit={e=>{e.preventDefault();mutate(async()=>{await api.createStudioTeam(name);setName('')})}}><input aria-label={t('name')} className="input studio-key" required maxLength={80} value={name} onChange={e=>setName(e.target.value)} placeholder={t('name')}/><button className="btn btn-primary" disabled={state.busy||!name.trim()}>{t('create')}</button></form></div>
 <Notices state={state}/>
 {!teams.length&&!state.busy&&<div className="card muted">{t('emptyTeams')}</div>}
 <div className="studio-grid">{teams.map(team=><article key={team.id} className="card studio-form"><div className="card-head"><h3 dir="auto">{team.name}</h3><span className="muted">{t(team.role)} · {t(team.status)}</span></div>
 <p className="muted" dir="ltr">{team.owner}</p>
 {team.status==='invited'?<button className="btn btn-primary" disabled={state.busy} onClick={()=>mutate(()=>api.acceptStudioTeam(team.id))}>{t('accept')}</button>:<>
 <div className="studio-metrics"><span>{t('projects')}: <b>{team.projects}</b></span><span>{t('today')}: <b dir="ltr">{dollars(team.day_usd)}</b></span><span>{t('month')}: <b dir="ltr">{dollars(team.month_usd)}</b></span></div>
 {team.spend?.length>0&&<><h4>{t('spend')}</h4>{team.spend.map(m=><div className="row" key={m.email}><span dir="ltr" style={{overflowWrap:'anywhere'}}>{m.email}</span><span dir="ltr">{dollars(m.month_usd)}</span></div>)}</>}
 {team.role==='owner'?<>
 <h4>{t('members')}</h4>{(team.members||[]).map(m=><div className="row" key={m.email}><div style={{minWidth:0,overflowWrap:'anywhere'}}><span dir="ltr">{m.email}</span><p className="muted">{t(m.role)} · {t(m.status)}</p></div><button className="btn btn-outline btn-sm" disabled={state.busy} onClick={()=>mutate(()=>api.removeStudioTeamMember(team.id,m.email))}>{t('remove')}</button></div>)}
 <form className="studio-form" onSubmit={e=>{e.preventDefault();const d=invites[team.id]||{};mutate(async()=>{await api.inviteStudioTeam(team.id,d.email,d.role||'viewer');invite(team.id,'email','')})}}>
 <label>{t('email')}<input type="email" className="input" dir="ltr" required value={invites[team.id]?.email||''} onChange={e=>invite(team.id,'email',e.target.value)}/></label><label>{t('role')}<select className="input" aria-label={t('role')} value={invites[team.id]?.role||'viewer'} onChange={e=>invite(team.id,'role',e.target.value)}><option value="viewer">{t('viewer')}</option><option value="contributor">{t('contributor')}</option></select></label><button className="btn btn-primary" disabled={state.busy}>{t('invite')}</button></form>
 <button className="btn btn-outline btn-sm" disabled={state.busy} onClick={()=>{if(window.confirm(t('deleteTeam')+'?'))mutate(()=>api.deleteStudioTeam(team.id))}}>{t('deleteTeam')}</button></>:<button className="btn btn-outline btn-sm" disabled={state.busy} onClick={()=>mutate(async()=>{const me=await api.getMe();await api.removeStudioTeamMember(team.id,me.email)})}>{t('leave')}</button>}
 </>}
 </article>)}</div>
 {!!projects.length&&<div className="card studio-form"><h3>{t('assign')}</h3>{projects.map(p=><form key={p.name} className="studio-actions" onSubmit={e=>{e.preventDefault();mutate(()=>api.assignStudioProjectTeam(p.name,assign[p.name]||''))}}><b dir="auto">{p.name}</b><select className="input studio-key" aria-label={t('assign')+' '+p.name} value={assign[p.name]||''} onChange={e=>setAssign(x=>({...x,[p.name]:e.target.value}))}><option value="">{t('detach')}</option>{available.map(a=><option value={a.id} key={a.id}>{a.name}</option>)}</select><button className="btn btn-outline btn-sm" disabled={state.busy||assign[p.name]===(p.team_id||'')}>{t('save')}</button></form>)}</div>}
 </section>
}
const emptyDraft={title:'',description:'',model:'',prompt:''};
export function CommunityCatalog({admin,models,onUse}){
 const t=useT(T),state=useMutation();
 const [list,setList]=useState([]),[draft,setDraft]=useState({...emptyDraft});
 const load=()=>api.studioCatalog().then(r=>setList(r.listings||[]));
 useEffect(()=>{state.run(load)},[]);
 const mutate=fn=>state.run(async()=>{await fn();await load();state.setNotice(t('saved'))});
 const change=(k,v)=>setDraft(d=>({...d,[k]:v}));
 return <section className="studio-form"><div className="card studio-form"><div className="card-head"><h3>{t('freeCatalog')}</h3><button className="btn btn-outline btn-sm" disabled={state.busy} onClick={()=>state.run(load)}>{t('refresh')}</button></div><p className="muted">{t('catalogNote')}</p>
 <form className="studio-form" onSubmit={e=>{e.preventDefault();mutate(async()=>{await api.submitStudioListing(draft);setDraft({...emptyDraft})})}}>
 <label>{t('title')}<input required className="input" maxLength={80} value={draft.title} onChange={e=>change('title',e.target.value)}/></label>
 <label>{t('description')}<textarea required className="input" rows="2" maxLength={500} value={draft.description} onChange={e=>change('description',e.target.value)}/></label>
 <label>{t('model')}<select required className="input" aria-label={t('model')} dir="ltr" value={draft.model} onChange={e=>change('model',e.target.value)}><option value="">{t('choose')}</option>{models.map(m=><option key={m}>{m}</option>)}</select></label>
 <label>{t('prompt')}<textarea required className="input" rows="4" maxLength={4000} value={draft.prompt} onChange={e=>change('prompt',e.target.value)}/></label><button className="btn btn-primary" disabled={state.busy||!models.includes(draft.model)}>{t('submit')}</button></form>
 </div><Notices state={state}/>
 {!list.length&&!state.busy&&<div className="card muted">{t('noListings')}</div>}
 <div className="studio-grid">{list.map(x=><article className="card studio-form" key={x.id}><div className="card-head"><h3 dir="auto">{x.title}</h3><span className="muted">{t(x.status)}</span></div><p dir="auto">{x.description}</p><p dir="ltr" className="muted">{x.model}</p><pre className="studio-output" dir="auto">{x.prompt}</pre>{x.mine&&<span className="muted">{t('mine')}</span>}
 <div className="studio-actions">{x.status==='published'&&<button className="btn btn-primary" disabled={!models.includes(x.model)} onClick={()=>onUse(x)}>{t('use')}</button>}
 {admin&&x.status==='pending'&&<><button className="btn btn-primary" disabled={state.busy} onClick={()=>mutate(()=>api.reviewStudioListing(x.id,'published'))}>{t('approve')}</button><button className="btn btn-outline" disabled={state.busy} onClick={()=>mutate(()=>api.reviewStudioListing(x.id,'rejected'))}>{t('reject')}</button></>}
 {x.mine&&<button className="btn btn-outline" disabled={state.busy} onClick={()=>mutate(()=>api.withdrawStudioListing(x.id))}>{t('withdraw')}</button>}</div></article>)}</div>
 </section>
}
