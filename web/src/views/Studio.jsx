import { receipt, totals, comparisonRows, receiptsCSV } from '../receipts.mjs';
import { useEffect, useMemo, useRef, useState } from 'react';
import Layout from '../components/Layout.jsx';
import Icon from '../components/Icon.jsx';
import { useT, fmtInt, useI18n } from '../i18n/index.jsx';
import { navigate } from '../nav.js';
import * as api from '../api.js';
import { TeamsPanel, CommunityCatalog } from './StudioSocial.jsx';
import { studioRequest, answer, chatMessages, estimateRange, safeFlow, validateFlow, fileDataURL } from '../studio.js';

const T = {
 en: {
  rc9:'Cancelled (charge unknown)', rc10:'Session model comparison', rc11:'Requested model', rc12:'Actual provider / model', rc13:'Independent runs only', rc14:'Attempts', rc15:'Completed', rc16:'Median response time', rc17:'Measured samples', rc18:'Session observations, not a general quality ranking. Unknown charges may include interrupted requests. Provider routes are grouped by the response receipt; requests without a route are separate.', rc19:'CSV receipt report', rc20:'Independent comparison (same prompt, no chat history)', rc21:'Both models receive the same user prompt, system instructions and selected skills. This runs one request per selected model and may incur both charges. Existing conversation histories are untouched.', rc22:'Run', rc23:'Conversation', rc24:'Independent', rc25:'No matching runs', rc26:'Group by actual route', rc27:'These are gateway charges only, not direct BYOK or vendor bills.',
  rc0:'Session chat receipts', rc1:'Known charges in USD', rc2:'Cost per selected output', rc3:'Useful', rc4:'Unknown charges', rc5:'Download without chat content', rc6:'Clear report', rc7:'Filtered', rc8:'Error',
  comparePrice:'Alternative monthly subscription (USD)', difference:'Projected gateway spend minus subscription', compareNote:'Positive means the gateway forecast is higher. Check usage, models and subscription limits separately.',
  title:'AI Studio', subtitle:'Experiment, manage spend, build workflows and process files using your own project key.',
  playground:'Playground', budget:'Budgets & workspace', routing:'Routing & health', workflow:'Workflow studio', documents:'Document studio', catalog:'Template catalog',
  key:'Project API key',existingKey:'Existing API key',newKey:'Create a new key',manualKey:'Enter a key manually',selectProject:'Select an existing project',projectName:'Project name',allowedModels:'Allowed model patterns',allowedHint:'For example nabu-* or nabu-fast, nabu-smart. The key is restricted to these patterns.',rateLimit:'Requests per minute',createAndConnect:'Create & connect',createdSecret:'New API key — copy if you need it outside Studio',secretOnce:'Shown only once. You can select this project in Studio later without entering the secret.',done:'Done',disabledKey:'Disabled',noExisting:'No active keys yet. Create one here.',refreshKeys:'Refresh keys',switchKey:'Switch key', keyHelp:'Select one of your projects or create a scoped key here. Existing keys use your signed-in session without revealing the secret. Runs are billed to the selected project.',
  connect:'Connect key', clearKey:'Disconnect', keys:'Manage API keys', connected:'Key connected', choose:'Select a model', primary:'Model', compare:'Compare model', noCompare:'No second model',
  prompt:'Your prompt', system:'Optional instructions', run:'Run', running:'Running…', reset:'Clear results', maxTokens:'Max output tokens', inputTokens:'Estimated input tokens', outputTokens:'Estimated output tokens',
  estimate:'Configured list-price estimate', estimateNote:'Range over configured routes. Actual price, markup, token count and fallback can differ. Unpriced routes are not estimated.',
  unknown:'Unknown',strategy:'Route preference',byPrice:'Lowest estimated price',bySpeed:'Fastest measured response',byQuality:'Highest personal rating',byProvider:'Selected provider',rating:'Rate this response',noMeasurements:'Run and rate responses in Playground first.',sampleNote:'Latency and ratings are from this browser session; choosing a suggestion changes the Playground model only.',nearLimit:'Approaching threshold',recent:'Recent recorded calls',denials:'Policy denials',recorded:'Recorded charges', elapsed:'Latency', cost:'Actual gateway charge', tokens:'Tokens', provider:'Provider / upstream', result:'Response', history:'Chat history', addStep:'Add step', remove:'Remove', instructions:'Step instructions', flowName:'Workflow name', export:'Export workflow', import:'Import workflow',
  workflowNote:'Runs 1–5 steps in order using the selected key. Each step is billed and receives the previous step output. Imported workflows are not run automatically.',
  source:'Input', file:'File', ocr:'Image OCR', pdfText:'PDF local text', pdfOCR:'PDF OCR', transcription:'Transcription', table:'Table extraction', pages:'Maximum PDF pages (1–5)', docHelp:'Local PDF extraction sends no file to the gateway. OCR, table extraction and audio use the chosen model. Only explicit Run uploads data; verify extracted text.',
  healthNote:'Configuration and available routes, not active upstream pings. Measured latency is shown only after a request. Refresh to inspect current state.',
  refresh:'Refresh', status:'Status', targets:'Live targets', warnings:'Warnings', cheaper:'Lower estimated price', available:'Available routes', routeNote:'Suggestions are based on available configured prices, not a guarantee of quality or speed. Administrator routing controls remain in Models.',
  modelSettings:'Open model settings', flowSettings:'Open agent / flow editor', agents:'Available agents and flows', noData:'No results yet.',
  project:'Project', workspace:'Workspace group', daily:'Daily threshold (USD)', monthly:'Monthly threshold (USD)', today:'Today (UTC)', thisMonth:'This month (UTC)', save:'Save', saved:'Saved', tracked:'Tracking started', budgetNote:'Thresholds stop new POST requests after recorded gateway charges reach them. Running requests can exceed a threshold. Zero disables it. History starts at rollout; external provider charges are excluded. Workspace group labels are private. Shared teams are managed below.',
  emptyProjects:'Create a project key first.', forecasts:'Estimated monthly spend', forecastNote:'Based on recorded spend so far this UTC calendar month, not a guaranteed bill.',
  marketplaceNote:'Run existing templates and skills with your own key. Community submissions below are reviewed by an administrator. Sales, commissions and payouts are not enabled.',
  search:'Search templates', templates:'Templates', skills:'Skills', required:'Required', useSkill:'Use in Playground', runTemplate:'Run template', copy:'Copy text', download:'Save output', cancel:'Cancel request',
  noKey:'Connect a project key to run.', noModels:'No permitted models available.', selectFile:'Choose a supported file first.', truncated:'Only the selected first pages are processed.', error:'Request failed', limit:'Limit reached', ok:'Within threshold', free:'No threshold', projected:'Projected month', catalogError:'Catalog unavailable',
 },
 fa: {
  rc9:'لغو شد (هزینه نامشخص)', rc10:'مقایسه مدل‌ها در این نشست', rc11:'مدل درخواستی', rc12:'ارائه‌دهنده / مدل پاسخ‌دهنده', rc13:'فقط اجراهای مستقل', rc14:'تلاش‌ها', rc15:'تکمیل‌شده', rc16:'میانه زمان پاسخ', rc17:'نمونه‌های اندازه‌گیری‌شده', rc18:'این اعداد مشاهدات همین نشست هستند نه رتبه‌بندی عمومی کیفیت. هزینه نامشخص ممکن است شامل درخواست‌های لغوشده باشد. مسیر واقعی از رسید پاسخ گرفته می‌شود؛ موارد بدون مسیر جدا هستند.', rc19:'گزارش CSV رسیدها', rc20:'مقایسه مستقل (پرامپت یکسان، بدون تاریخچه چت)', rc21:'هر دو مدل همان درخواست، دستور سیستم و اسکیل‌ها را می‌گیرند. برای هر مدل یک درخواست اجرا می‌شود و ممکن است هزینه هر دو ثبت شود. تاریخچه‌های قبلی تغییر نمی‌کنند.', rc22:'اجرا', rc23:'گفتگو', rc24:'مستقل', rc25:'اجرای مطابق یافت نشد', rc26:'گروه‌بندی بر اساس مسیر واقعی', rc27:'این اعداد هزینه دروازه هستند، نه صورتحساب مستقیم ارائه‌دهنده یا کلید شخصی.',
  rc0:'رسیدهای چت این نشست', rc1:'جمع هزینه‌های مشخص به دلار', rc2:'هزینه هر خروجی منتخب', rc3:'قابل استفاده', rc4:'هزینه نامشخص', rc5:'دریافت گزارش بدون متن گفتگو', rc6:'پاک کردن گزارش', rc7:'فیلتر شد', rc8:'خطا',
  comparePrice:'قیمت ماهانه اشتراک جایگزین (دلار)', difference:'اختلاف پیش‌بینی ماهانه نابوگیت با اشتراک', compareNote:'عدد مثبت یعنی هزینه پیش‌بینی‌شده بیشتر است. تعداد درخواست‌ها، مدل‌ها و محدودیت‌های اشتراک را جداگانه مقایسه کنید.',
  title:'استودیوی هوش مصنوعی', subtitle:'آزمایش مدل‌ها، مدیریت هزینه، ساخت گردش‌کار و پردازش فایل با کلید پروژه خودتان.',
  playground:'محیط آزمایش', budget:'بودجه و فضای کاری', routing:'مسیریابی و سلامت', workflow:'استودیوی گردش‌کار', documents:'استودیوی اسناد', catalog:'کاتالوگ تمپلیت',
  key:'کلید API پروژه',existingKey:'استفاده از کلید موجود',newKey:'ساخت کلید جدید',manualKey:'وارد کردن دستی کلید',selectProject:'انتخاب پروژه موجود',projectName:'نام پروژه',allowedModels:'الگوهای مدل مجاز',allowedHint:'مثلاً nabu-* یا nabu-fast, nabu-smart. دسترسی کلید به همین الگوها محدود است.',rateLimit:'درخواست در دقیقه',createAndConnect:'ساخت و اتصال',createdSecret:'کلید API جدید — برای استفاده خارج از استودیو کپی کنید',secretOnce:'فقط همین یک بار نمایش داده می‌شود. بعداً می‌توانید پروژه را بدون وارد کردن کلید انتخاب کنید.',done:'تمام',disabledKey:'غیرفعال',noExisting:'کلید فعالی ندارید. همین‌جا بسازید.',refreshKeys:'تازه‌سازی کلیدها',switchKey:'تغییر کلید', keyHelp:'یکی از پروژه‌های خود را انتخاب کنید یا همین‌جا کلید محدود جدید بسازید. کلیدهای موجود بدون نمایش رمز به نشست کاربر متصل می‌شوند. هزینه به پروژه انتخابی تعلق می‌گیرد.',
  connect:'اتصال کلید', clearKey:'قطع اتصال', keys:'مدیریت کلیدهای API', connected:'کلید متصل است', choose:'انتخاب مدل', primary:'مدل', compare:'مدل مقایسه', noCompare:'بدون مدل دوم',
  prompt:'درخواست شما', system:'دستور اختیاری', run:'اجرا', running:'در حال اجرا…', reset:'پاک کردن نتایج', maxTokens:'حداکثر توکن خروجی', inputTokens:'تخمین توکن ورودی', outputTokens:'تخمین توکن خروجی',
  estimate:'تخمین بر اساس تعرفه ثبت‌شده', estimateNote:'بازه تعرفه مسیرهای ثبت‌شده؛ هزینه واقعی، ضریب پلن، تعداد توکن و مسیر جایگزین ممکن است متفاوت باشد. مسیر بدون تعرفه تخمین ندارد.',
  unknown:'نامشخص',strategy:'اولویت مسیریابی',byPrice:'کمترین تعرفه تخمینی',bySpeed:'سریع‌ترین پاسخ اندازه‌گیری‌شده',byQuality:'بیشترین امتیاز شخصی',byProvider:'ارائه‌دهنده انتخابی',rating:'امتیاز این پاسخ',noMeasurements:'ابتدا در محیط آزمایش پاسخ بگیرید و امتیاز بدهید.',sampleNote:'زمان پاسخ و امتیازها از همین جلسه مرورگر هستند؛ انتخاب پیشنهاد فقط مدل محیط آزمایش را تغییر می‌دهد.',nearLimit:'نزدیک به سقف',recent:'درخواست‌های ثبت‌شده اخیر',denials:'ردشده توسط سیاست دسترسی',recorded:'هزینه ثبت‌شده', elapsed:'زمان پاسخ', cost:'هزینه واقعی دروازه', tokens:'توکن', provider:'ارائه‌دهنده / مدل اصلی', result:'پاسخ', history:'سابقه گفتگو', addStep:'افزودن مرحله', remove:'حذف', instructions:'دستور مرحله', flowName:'نام گردش‌کار', export:'خروجی گردش‌کار', import:'ورود گردش‌کار',
  workflowNote:'۱ تا ۵ مرحله با کلید انتخابی به‌ترتیب اجرا می‌شوند. هر مرحله هزینه دارد و خروجی مرحله قبل را می‌گیرد. گردش‌کار واردشده خودکار اجرا نمی‌شود.',
  source:'ورودی', file:'فایل', ocr:'OCR تصویر', pdfText:'استخراج محلی متن PDF', pdfOCR:'OCR فایل PDF', transcription:'تبدیل گفتار به متن', table:'استخراج جدول', pages:'حداکثر صفحات PDF (۱ تا ۵)', docHelp:'استخراج محلی PDF فایلی به سرور نمی‌فرستد. OCR، جدول و صوت از مدل انتخابی استفاده می‌کنند. فقط با زدن اجرا داده ارسال می‌شود؛ خروجی را بررسی کنید.',
  healthNote:'وضعیت پیکربندی و مسیرهای در دسترس است، نه پینگ واقعی ارائه‌دهندگان. زمان پاسخ پس از اجرای درخواست اندازه‌گیری می‌شود.',
  refresh:'تازه‌سازی', status:'وضعیت', targets:'مسیرهای فعال', warnings:'هشدارها', cheaper:'تعرفه تخمینی کمتر', available:'مسیرهای موجود', routeNote:'پیشنهاد بر اساس تعرفه مسیرهای پیکربندی‌شده است و تضمین کیفیت یا سرعت نیست. تنظیم سراسری مسیریابی در بخش مدل‌ها انجام می‌شود.',
  modelSettings:'تنظیم مدل‌ها', flowSettings:'ویرایش عامل و فلو', agents:'عامل‌ها و فلوهای قابل استفاده', noData:'هنوز نتیجه‌ای وجود ندارد.',
  project:'پروژه', workspace:'گروه فضای کاری', daily:'سقف روزانه (دلار)', monthly:'سقف ماهانه (دلار)', today:'امروز (UTC)', thisMonth:'این ماه (UTC)', save:'ذخیره', saved:'ذخیره شد', tracked:'شروع ثبت مصرف', budgetNote:'پس از رسیدن هزینه ثبت‌شده دروازه به سقف، درخواست‌های POST جدید متوقف می‌شوند. درخواست‌های درحال اجرا ممکن است از سقف عبور کنند. صفر یعنی بدون سقف. سابقه از انتشار قابلیت شروع می‌شود و هزینه مستقیم ارائه‌دهنده لحاظ نمی‌شود. برچسب گروه‌ها خصوصی است؛ تیم‌های مشترک در بخش پایین مدیریت می‌شوند.',
  emptyProjects:'ابتدا کلید پروژه بسازید.', forecasts:'تخمین هزینه ماهانه', forecastNote:'بر اساس مصرف ثبت‌شده تا امروز در ماه تقویمی UTC؛ صورتحساب قطعی نیست.',
  marketplaceNote:'تمپلیت‌ها و اسکیل‌های فعلی را با کلید خود اجرا کنید. ارسال‌های جامعه در بخش پایین توسط مدیر بررسی می‌شوند. فروش، کمیسیون و تسویه فعال نیست.',
  search:'جستجوی تمپلیت', templates:'تمپلیت‌ها', skills:'اسکیل‌ها', required:'الزامی', useSkill:'استفاده در محیط آزمایش', runTemplate:'اجرای تمپلیت', copy:'کپی متن', download:'ذخیره خروجی', cancel:'لغو درخواست',
  noKey:'برای اجرا کلید پروژه را متصل کنید.', noModels:'مدل مجاز در دسترس نیست.', selectFile:'ابتدا فایل پشتیبانی‌شده انتخاب کنید.', truncated:'فقط صفحات اول انتخاب‌شده پردازش می‌شوند.', error:'درخواست ناموفق', limit:'رسیده به سقف', ok:'در محدوده سقف', free:'بدون سقف', projected:'تخمین ماه', catalogError:'کاتالوگ در دسترس نیست',
 },
 ar: {
  rc9:'أُلغي (التكلفة مجهولة)', rc10:'مقارنة النماذج في هذه الجلسة', rc11:'النموذج المطلوب', rc12:'المزود / النموذج الفعلي', rc13:'التجارب المستقلة فقط', rc14:'المحاولات', rc15:'مكتملة', rc16:'الوقت الوسيط للاستجابة', rc17:'عدد العينات المقاسة', rc18:'هذه ملاحظات الجلسة وليست ترتيبًا عامًا للجودة. قد تشمل التكلفة المجهولة الطلبات الملغاة. تُجمع المسارات حسب الإيصال، وتُفصل الطلبات دون مسار.', rc19:'تقرير الإيصالات CSV', rc20:'مقارنة مستقلة (نفس الطلب دون سجل المحادثة)', rc21:'يتلقى النموذجان الطلب وتعليمات النظام والمهارات نفسها. يُرسل طلب لكل نموذج وقد تُحسب تكلفة كليهما. تبقى سجلات المحادثة السابقة دون تغيير.', rc22:'التجربة', rc23:'محادثة', rc24:'مستقلة', rc25:'لا توجد تجارب مطابقة', rc26:'التجميع حسب المسار الفعلي', rc27:'هذه تكاليف البوابة فقط، لا الفواتير المباشرة للمزود أو المفتاح الخاص.',
  rc0:'إيصالات المحادثة لهذه الجلسة', rc1:'التكاليف المعروفة بالدولار', rc2:'تكلفة كل نتيجة مختارة', rc3:'مفيدة', rc4:'تكلفة مجهولة', rc5:'تنزيل دون نص المحادثة', rc6:'مسح التقرير', rc7:'تمت التصفية', rc8:'خطأ',
  comparePrice:'سعر الاشتراك الشهري البديل بالدولار', difference:'الفرق بين الإنفاق المتوقع والاشتراك', compareNote:'القيمة الموجبة تعني أن التكلفة المتوقعة أعلى. قارن حجم الاستخدام والنماذج وحدود الاشتراك بشكل منفصل.',
  title:'استوديو الذكاء الاصطناعي', subtitle:'اختبر النماذج وأدر الإنفاق وسير العمل وعالج الملفات بمفتاح مشروعك.',
  playground:'مختبر النماذج', budget:'الميزانية ومساحة العمل', routing:'التوجيه والحالة', workflow:'استوديو سير العمل', documents:'استوديو المستندات', catalog:'كتالوج القوالب',
  key:'مفتاح API للمشروع',existingKey:'استخدام مفتاح موجود',newKey:'إنشاء مفتاح جديد',manualKey:'إدخال مفتاح يدويًا',selectProject:'اختر مشروعًا موجودًا',projectName:'اسم المشروع',allowedModels:'أنماط النماذج المسموحة',allowedHint:'مثل nabu-* أو nabu-fast, nabu-smart. يقتصر المفتاح على هذه الأنماط.',rateLimit:'الطلبات في الدقيقة',createAndConnect:'إنشاء وربط',createdSecret:'مفتاح API الجديد — انسخه للاستخدام خارج الاستوديو',secretOnce:'يظهر مرة واحدة فقط. يمكنك اختيار المشروع لاحقًا دون إدخال المفتاح.',done:'تم',disabledKey:'معطل',noExisting:'لا توجد مفاتيح نشطة. أنشئ واحدًا هنا.',refreshKeys:'تحديث المفاتيح',switchKey:'تغيير المفتاح', keyHelp:'اختر مشروعك أو أنشئ مفتاحًا محدود الصلاحيات هنا. تستخدم المفاتيح الموجودة جلسة تسجيل الدخول دون كشف السر، وتُحتسب التكلفة للمشروع المحدد.',
  connect:'ربط المفتاح', clearKey:'قطع الاتصال', keys:'إدارة مفاتيح API', connected:'المفتاح متصل', choose:'اختر نموذجًا', primary:'النموذج', compare:'نموذج للمقارنة', noCompare:'بلا نموذج ثانٍ',
  prompt:'طلبك', system:'تعليمات اختيارية', run:'تشغيل', running:'جارٍ التشغيل…', reset:'مسح النتائج', maxTokens:'أقصى رموز الإخراج', inputTokens:'رموز الإدخال المقدرة', outputTokens:'رموز الإخراج المقدرة',
  estimate:'تقدير السعر المعلن', estimateNote:'نطاق أسعار المسارات المسجلة، وقد يختلف السعر الفعلي والرموز والمسار البديل.',
  unknown:'غير معروف',strategy:'تفضيل التوجيه',byPrice:'أقل سعر تقديري',bySpeed:'أسرع استجابة مقاسة',byQuality:'أعلى تقييم شخصي',byProvider:'المزود المحدد',rating:'قيّم هذه الاستجابة',noMeasurements:'شغّل النماذج وقيّمها في المختبر أولًا.',sampleNote:'الزمن والتقييم من جلسة المتصفح الحالية؛ يغيّر الاقتراح نموذج المختبر فقط.',nearLimit:'قرب الحد',recent:'الطلبات المسجلة الأخيرة',denials:'طلبات رفضتها السياسة',recorded:'التكلفة المسجلة', elapsed:'زمن الاستجابة', cost:'تكلفة البوابة الفعلية', tokens:'الرموز', provider:'المزود / النموذج', result:'النتيجة', history:'سجل المحادثة', addStep:'إضافة خطوة', remove:'حذف', instructions:'تعليمات الخطوة', flowName:'اسم سير العمل', export:'تصدير سير العمل', import:'استيراد سير العمل',
  workflowNote:'تشغيل 1–5 خطوات بالترتيب بمفتاحك، وتحتسب تكلفة كل خطوة. الاستيراد لا يشغّل تلقائيًا.',
  source:'الإدخال', file:'الملف', ocr:'استخراج نص الصورة', pdfText:'استخراج PDF محليًا', pdfOCR:'استخراج نص PDF', transcription:'تحويل الصوت إلى نص', table:'استخراج الجداول', pages:'حد الصفحات (1–5)', docHelp:'الاستخراج المحلي لا يرسل الملف. تُرسل البيانات عند التشغيل الصريح فقط، وراجع النتائج.',
  healthNote:'حالة المسارات المهيأة وليست اختبار اتصال مباشر بالمزود. يقاس زمن الاستجابة بعد الطلب.',
  refresh:'تحديث', status:'الحالة', targets:'المسارات المتاحة', warnings:'التنبيهات', cheaper:'السعر المقدر الأقل', available:'المسارات المتاحة', routeNote:'الاقتراح مبني على الأسعار المتاحة وليس ضمانًا للجودة أو السرعة.',
  modelSettings:'إعدادات النماذج', flowSettings:'محرر الوكلاء والتدفقات', agents:'الوكلاء والتدفقات المتاحة', noData:'لا نتائج بعد.',
  project:'المشروع', workspace:'مجموعة مساحة العمل', daily:'الحد اليومي (دولار)', monthly:'الحد الشهري (دولار)', today:'اليوم (UTC)', thisMonth:'هذا الشهر (UTC)', save:'حفظ', saved:'تم الحفظ', tracked:'بداية التتبع', budgetNote:'تتوقف طلبات POST الجديدة بعد بلوغ الحد المسجل. قد تتجاوزه الطلبات الجارية. صفر يعطّل الحد. التتبع يبدأ عند إطلاق الميزة، وتدار الفرق المشتركة في القسم التالي.',
  emptyProjects:'أنشئ مفتاح مشروع أولًا.', forecasts:'تقدير الإنفاق الشهري', forecastNote:'تقدير بناءً على الاستهلاك المسجل خلال الشهر وليس فاتورة مؤكدة.',
  marketplaceNote:'شغّل القوالب والمهارات بمفتاحك. تُراجع قوالب المجتمع بواسطة المدير. البيع والعمولات والتحويلات غير مفعلة.',
  search:'بحث القوالب', templates:'القوالب', skills:'المهارات', required:'مطلوب', useSkill:'استخدم في المختبر', runTemplate:'تشغيل القالب', copy:'نسخ النص', download:'حفظ النتيجة', cancel:'إلغاء الطلب',
  noKey:'اربط مفتاح مشروع للتشغيل.', noModels:'لا توجد نماذج مسموح بها.', selectFile:'اختر ملفًا مدعومًا أولًا.', truncated:'تُعالج الصفحات الأولى المحددة فقط.', error:'فشل الطلب', limit:'تم بلوغ الحد', ok:'ضمن الحد', free:'بلا حد', projected:'تقدير الشهر', catalogError:'الكتالوج غير متاح',
 }
};
const tabs = [['playground','sparkles'],['budget','wallet'],['routing','route'],['workflow','flow'],['documents','book'],['catalog','box']];
const dollar = n => Number.isFinite(n) ? '$'+n.toFixed(n > .01 ? 3 : 6) : '—';
const textOf = (x,lang) => (lang==='fa'?x?.fa||x?.en:x?.en||x?.fa)||'';
const initialStep = {model:'',instruction:''};
function saveFile(name, text, type='text/plain') {
  const url = URL.createObjectURL(new Blob([text],{type}));
  const a=document.createElement('a');a.href=url;a.download=name;a.click();
  setTimeout(()=>URL.revokeObjectURL(url),1000);
}
function ModelSelect({value,onChange,models,empty}) {
  const t=useT(T);
  return <select className="input studio-model" dir="ltr" value={value} onChange={e=>onChange(e.target.value)}>
    <option value="">{empty || t('choose')}</option>
    {models.map(m=><option key={m} value={m}>{m}</option>)}
  </select>;
}
function Result({r,title,rating,onRate}) {
  const t=useT(T);
  if (!r) return null;
  return <article className="card studio-result"><div className="card-head"><h3 dir="auto">{title}</h3>{r.error?<span className="muted">{t('error')}</span>:null}</div>
    {r.error?<p className="banner-error" role="alert">{r.error}</p>:<>
      <div className="studio-metrics"><span>{t('elapsed')}: <b dir="ltr">{r.ms} ms</b></span><span>{t('tokens')}: <b>{r.tokens==null?'—':fmtInt(r.tokens)}</b></span><span>{t('cost')}: <b dir="ltr">{dollar(r.cost)}</b></span></div>
      {(r.provider||r.model)&&<p className="muted studio-upstream" dir="ltr">{r.provider} · {r.model}</p>}
      <pre className="studio-output" dir="auto">{answer(r)}</pre>{onRate&&<label className="studio-actions">{t('rating')}<select aria-label={t('rating')+' '+title} className="input" style={{width:'auto'}} value={rating||''} onChange={e=>onRate(Number(e.target.value))}><option value="">—</option>{[1,2,3,4,5].map(n=><option key={n}>{n}</option>)}</select></label>}
      <div className="studio-actions"><button type="button" className="btn btn-outline btn-sm" onClick={()=>navigator.clipboard?.writeText(answer(r))}>{t('copy')}</button><button type="button" className="btn btn-outline btn-sm" onClick={()=>saveFile('nabugate-output.txt',answer(r))}>{t('download')}</button></div>
    </>}
  </article>;
}
function Receipts({rows,update,busy}) {
  const t=useT(T);
  const [byRoute,setByRoute]=useState(false),[independentOnly,setIndependentOnly]=useState(false);
  if(!rows.length) return null;
  const report=totals(rows);
  const groups=comparisonRows(rows,{byRoute,independentOnly});
  const save=(content,type,filename)=>{
    const url=URL.createObjectURL(new Blob([content],{type}));
    const a=document.createElement('a');
    a.href=url;a.download=filename;a.click();
    setTimeout(()=>URL.revokeObjectURL(url),1000);
  };
  const download=()=>save(JSON.stringify({summary:report,comparison:comparisonRows(rows),actualRoutes:comparisonRows(rows,{byRoute:true}),requests:rows},null,2),'application/json','NabuGate-receipts.json');
  return <section className="card studio-form">
    <h3>{t('rc0')} ({rows.length})</h3>
    <div role="status">{t('rc1')} <bdi>{dollar(report.known)}</bdi> · {t('rc4')} {report.unknown} · {t('rc3')} {report.useful} · {t('rc2')} <bdi>{dollar(report.perOutput)}</bdi></div>
    <p className="muted">{t('rc27')}</p>
    <div style={{maxHeight:260,overflow:'auto'}}>
      {rows.map((r,i)=><div className="studio-actions" key={i}>
        <bdi>#{i+1} {r.alias} → {r.provider || '—'}/{r.model || '—'} · {dollar(r.costUSD)}</bdi>
        <span className="muted">{t('rc22')} {r.run??'—'} · {t(r.independent?'rc24':'rc23')}</span>
        {r.status==='completed'?<label><input type="checkbox" checked={r.useful} onChange={()=>update(old=>old.map((item,j)=>j===i?{...item,useful:!item.useful}:item))}/> {t('rc3')}</label>:t(r.status==='filtered'?'rc7':r.status==='cancelled'?'rc9':'rc8')}
      </div>)}
    </div>
    <h3>{t('rc10')}</h3><p className="muted">{t('rc18')}</p>
    <div className="studio-actions">
      <label><input type="checkbox" checked={byRoute} onChange={e=>setByRoute(e.target.checked)}/> {t('rc26')}</label>
      <label><input type="checkbox" checked={independentOnly} onChange={e=>setIndependentOnly(e.target.checked)}/> {t('rc13')}</label>
    </div>
    {groups.length===0?<p className="muted">{t('rc25')}</p>:<div className="ng-table-scroll"><table className="tbl ng-dense-table">
      <thead><tr><th>{t('rc11')}</th>{byRoute&&<th>{t('rc12')}</th>}<th>{t('rc14')}</th><th>{t('rc15')}</th><th>{t('rc7')}</th><th>{t('rc8')}</th><th>{t('rc9')}</th><th>{t('rc3')}</th><th>{t('rc1')}</th><th>{t('rc4')}</th><th>{t('rc2')}</th><th>{t('rc16')}</th></tr></thead>
      <tbody>{groups.map(g=><tr key={g.id}>
        <td dir="ltr">{g.alias}</td>{byRoute&&<td dir="ltr">{g.provider||'—'} / {g.model||'—'}</td>}
        <td>{g.attempts}</td><td>{g.completed}</td><td>{g.filtered}</td><td>{g.errors}</td><td>{g.cancelled}</td><td>{g.useful}</td>
        <td dir="ltr">{dollar(g.known)}</td><td>{g.unknown}</td><td dir="ltr">{dollar(g.perOutput)}</td>
        <td dir="ltr" title={t('rc17')}>{g.medianMs==null?'—':Math.round(g.medianMs)+' ms'} ({g.measured})</td>
      </tr>)}</tbody>
    </table></div>}
    <div className="studio-actions"><button type="button" className="btn btn-outline" onClick={download}>{t('rc5')}</button>
    <button type="button" className="btn btn-outline" onClick={()=>save(receiptsCSV(rows),'text/csv;charset=utf-8','NabuGate-receipts.csv')}>{t('rc19')}</button>
    <button type="button" className="btn btn-outline" disabled={busy} onClick={()=>update([])}>{t('rc6')}</button></div>
  </section>;
}

function BudgetPanel() {
  const [subscription,setSubscription]=useState('');
  const price=Number(subscription);
  const t=useT(T);const [rows,setRows]=useState([]);const [draft,setDraft]=useState({});const [notice,setNotice]=useState('');const [error,setError]=useState('');const [busy,setBusy]=useState('');
  const load=()=>api.studioProjects().then(r=>{const p=r.projects||[];setRows(p);setDraft(Object.fromEntries(p.map(x=>[x.name,{workspace:x.workspace,daily_budget_usd:x.daily_budget_usd,monthly_budget_usd:x.monthly_budget_usd}])))}).catch(e=>setError(e.message));
  useEffect(()=>{load()},[]);
  const update=(name,k,v)=>setDraft(d=>({...d,[name]:{...d[name],[k]:v}}));
  const save=async p=>{setBusy(p.name);setError('');setNotice('');try{
    const d=draft[p.name]; const r=await api.saveStudioProject(p.name,{workspace:d.workspace,daily_budget_usd:Number(d.daily_budget_usd),monthly_budget_usd:Number(d.monthly_budget_usd)});
    setRows(r.projects||[]);setNotice(t('saved'));
  }catch(e){setError(e.message)}finally{setBusy('')}};
  const date=new Date();const days=new Date(Date.UTC(date.getUTCFullYear(),date.getUTCMonth()+1,0)).getUTCDate();const projected=rows.reduce((n,p)=>n+(p.month_usd||0),0)/date.getUTCDate()*days;
  return <><div className="card"><div className="card-head"><h3>{t('forecasts')}</h3><button className="btn btn-outline btn-sm" onClick={load}>{t('refresh')}</button></div><h2 dir="ltr">{dollar(projected)}</h2><p className="muted">{t('forecastNote')}</p><p className="muted">{t('budgetNote')}</p>
    <label>{t('comparePrice')} <input type="number" dir="ltr" min="0" step="any" value={subscription} placeholder="0.00" onChange={e=>setSubscription(e.target.value)} /></label>
    {subscription!=='' && Number.isFinite(price) && price>=0 && <p role="status">{t('difference')} <bdi dir="ltr">{projected<price?'−':projected>price?'+':''}{dollar(Math.abs(projected-price))}</bdi></p>}
    <p className="muted">{t('compareNote')}</p></div>
    {notice&&<div className="banner-ok" role="status">{notice}</div>}{error&&<div className="banner-error" role="alert">{error}</div>}
    {!rows.length&&<div className="card"><p>{t('emptyProjects')}</p><button className="btn btn-primary" onClick={()=>navigate('tokens')}>{t('keys')}</button></div>}
    <div className="studio-grid">{rows.map(p=>{const d=draft[p.name]||{};const exceeded=(p.daily_budget_usd>0&&p.day_usd>=p.daily_budget_usd)||(p.monthly_budget_usd>0&&p.month_usd>=p.monthly_budget_usd);const near=(p.daily_budget_usd>0&&p.day_usd>=.8*p.daily_budget_usd)||(p.monthly_budget_usd>0&&p.month_usd>=.8*p.monthly_budget_usd);
      return <form className="card studio-form" key={p.name} onSubmit={e=>{e.preventDefault();save(p)}}>
        <div className="card-head"><h3 dir="auto">{p.name}</h3><span className="muted">{exceeded?t('limit'):near?t('nearLimit'):p.daily_budget_usd||p.monthly_budget_usd?t('ok'):t('free')}</span></div>
        <div className="studio-metrics"><span>{t('today')}: <b dir="ltr">{dollar(p.day_usd)}</b></span><span>{t('thisMonth')}: <b dir="ltr">{dollar(p.month_usd)}</b></span></div>
        <p className="muted">{t('tracked')}: {p.tracked_since||'—'}</p>
        <label>{t('workspace')}<input className="input" maxLength={80} value={d.workspace||''} onChange={e=>update(p.name,'workspace',e.target.value)}/></label>
        <div className="studio-grid"><label>{t('daily')}<input type="number" className="input" min="0" max="1000000" step=".01" value={d.daily_budget_usd??0} onChange={e=>update(p.name,'daily_budget_usd',e.target.value)}/></label>
        <label>{t('monthly')}<input type="number" className="input" min="0" max="1000000" step=".01" value={d.monthly_budget_usd??0} onChange={e=>update(p.name,'monthly_budget_usd',e.target.value)}/></label></div>
        <button className="btn btn-primary" disabled={!!busy}>{busy===p.name?t('running'):t('save')}</button>
      </form>})}</div>
  </>;
}
export default function Studio({admin=false}) {
  const t=useT(T);const {lang}=useI18n();
  const [tab,setTab]=useState('playground'), [keyInput,setKeyInput]=useState(''), [key,setKey]=useState('');
  const [models,setModels]=useState([]),[health,setHealth]=useState(null),[aliases,setAliases]=useState([]),[err,setErr]=useState(''),[busy,setBusy]=useState(false);
  const [model,setModel]=useState(''),[other,setOther]=useState(''),[prompt,setPrompt]=useState(''),[system,setSystem]=useState(''),[maxTokens,setMaxTokens]=useState(512),[estimateInput,setEstimateInput]=useState(1000),[estimateOutput,setEstimateOutput]=useState(512);
  const [receipts,setReceipts]=useState([]),[freshCompare,setFreshCompare]=useState(true);
  const runNumber=useRef(0);
  const [history,setHistory]=useState({}),[results,setResults]=useState([]),[observed,setObserved]=useState({}),[ratings,setRatings]=useState({}),[strategy,setStrategy]=useState('byPrice'),[preferredProvider,setPreferredProvider]=useState(''),[recent,setRecent]=useState([]),[skills,setSkills]=useState([]),[selectedSkills,setSelectedSkills]=useState([]);
  const [flowName,setFlowName]=useState(''),[steps,setSteps]=useState([{...initialStep}]),[source,setSource]=useState(''),[flowResults,setFlowResults]=useState([]);
  const [docMode,setDocMode]=useState('ocr'),[docModel,setDocModel]=useState(''),[file,setFile]=useState(null),[pageLimit,setPageLimit]=useState(3),[docResult,setDocResult]=useState('');
  const [templates,setTemplates]=useState([]),[q,setQ]=useState(''),[tpl,setTpl]=useState(null),[vars,setVars]=useState({}),[tplResult,setTplResult]=useState(null);
  const [keyMode,setKeyMode]=useState('existing'),[projectRows,setProjectRows]=useState([]),[projectName,setProjectName]=useState(''),[keyListLoading,setKeyListLoading]=useState(true),[keyListError,setKeyListError]=useState('');
  const [newName,setNewName]=useState(''),[newAllow,setNewAllow]=useState('nabu-*'),[newRate,setNewRate]=useState(60),[minted,setMinted]=useState(null);
  const active=useRef(null);
  const mounted=useRef(true);
  const refreshProjects=async()=>{
    setKeyListLoading(true);setKeyListError('');
    try{const r=await api.studioProjects();if(!mounted.current)return;const rows=r.projects||[];setProjectRows(rows);setProjectName(old=>rows.some(p=>p.name===old&&!p.disabled)?old:rows.find(p=>!p.disabled)?.name||'')}
    catch(e){if(mounted.current)setKeyListError(e.message)}
    finally{if(mounted.current)setKeyListLoading(false)}
  };
  useEffect(()=>{mounted.current=true;refreshProjects();return()=>{mounted.current=false}},[]);
  useEffect(()=>{api.aliases().then(r=>setAliases(r.aliases||[])).catch(e=>setErr(e.message));return()=>active.current?.abort()},[]);
  const byKind=useMemo(()=>Object.fromEntries(aliases.map(a=>[a.alias,a.kind])),[aliases]);
  const chatModels=useMemo(()=>models.filter(m=>!byKind[m]||['chat','models'].includes(byKind[m])),[models,byKind]);
  const audioModels=useMemo(()=>models.filter(m=>byKind[m]==='transcription'||health?.aliases?.some(a=>a.id===m&&a.kind==='transcription')),[models,byKind,health]);
  const priceRows=useMemo(()=>aliases.filter(a=>chatModels.includes(a.alias)).map(a=>({name:a.alias,range:estimateRange(a,estimateInput,estimateOutput)})).filter(x=>x.range).sort((a,b)=>a.range.max-b.range.max),[aliases,chatModels,estimateInput,estimateOutput]);
  const run=async fn=>{if(active.current)return;const ctrl=new AbortController();active.current=ctrl;setBusy(true);setErr('');try{await fn(ctrl.signal)}catch(e){if(e.name!=='AbortError')setErr(e.message)}finally{if(active.current===ctrl){active.current=null;setBusy(false)}}};
  const connectWith=async(k,signal)=>{
    if(!k)return;
    const list=await studioRequest(k,'/v1/models',{signal});
    const hs=await studioRequest(k,'/v1/health',{signal});
    const names=[...new Set((list.data.data||[]).map(m=>m.id).filter(Boolean))];
    setKey(k);setKeyInput('');setModels(names);setHealth(hs.data);setHistory({});setResults([]);setObserved({});setRatings({});setRecent([]);setReceipts([]);
    const h=hs.data.aliases||[];const chats=names.filter(m=>h.some(a=>a.id===m&&a.kind==='chat')||hs.data.agents?.includes(m)||hs.data.flows?.includes(m));
    const chosen=chats.find(m=>m==='nabu-fast')||chats[0]||names[0]||'';setModel(chosen);setOther('');setSteps([{model:chosen,instruction:''}]);setDocModel(names.includes('nabu-ocr-fa')?'nabu-ocr-fa':chosen);
    const [ts,ss]=await Promise.allSettled([studioRequest(k,'/v1/templates',{signal}),studioRequest(k,'/v1/skills',{signal})]);
    setTemplates(ts.status==='fulfilled'?ts.value.data.data||[]:[]);setSkills(ss.status==='fulfilled'?ss.value.data.data||[]:[]);setTpl(null);setSelectedSkills([]);
  };
  const connect=()=>run(async signal=>connectWith(keyInput.trim(),signal));
  const connectProject=()=>run(async signal=>{if(projectName)await connectWith({project:projectName},signal)});
  const createAndConnect=()=>run(async signal=>{
    const name=newName.trim();
    const allow=newAllow.split(/[\s,]+/).filter(Boolean);
    const rate=Number(newRate);
    if(!name||!allow.length||!Number.isInteger(rate)||rate<1||rate>600)return;
    const created=await api.createToken({name,allow,rateLimit:rate,allowedOrigins:[],providers:[]});
    if(!mounted.current)return;
    const savedName=created.token?.name||name;
    setMinted({name:savedName,secret:created.secret||''});setNewName('');setKeyMode('existing');
    await refreshProjects();setProjectName(savedName);
    if(!signal.aborted)await connectWith({project:savedName},signal);
  });
  const disconnect=()=>{active.current?.abort();setKey('');setKeyInput('');setModels([]);setHealth(null);setHistory({});setResults([]);setObserved({});setRatings({});setRecent([]);setReceipts([]);setFlowResults([]);setDocResult('');setTemplates([]);setSkills([]);setTpl(null);setTplResult(null);setSelectedSkills([]);setMinted(null);setKeyMode('existing');refreshProjects()};
  const chat=()=>run(async signal=>{
    const selected=[...new Set([model,other].filter(Boolean))];if(!key||!prompt.trim()||!selected.length)return;
    const out=[];const next={...history};setResults([]);
    const independent=freshCompare&&selected.length>1,run=++runNumber.current;
    for(const m of selected) {
      if(signal.aborted)break;
      const msgs=chatMessages(system,prompt,history[m],independent);
      try {const r=await studioRequest(key,'/v1/chat/completions',{body:{model:m,messages:msgs,max_tokens:Number(maxTokens),stream:false,...(selectedSkills.length?{nabu_skills:selectedSkills}: {})},signal});out.push({m,r});setObserved(x=>({...x,[m]:{ms:r.ms,cost:r.cost}}));if(!independent&&r.billing!=='filtered-no-charge')next[m]=[...(history[m]||[]).slice(-10),{role:'user',content:prompt.trim()},{role:'assistant',content:answer(r)}];}
      catch(e){if(e.name==='AbortError'){setReceipts(old=>[...old,receipt(m,{cancelled:true},{run,independent})]);break}out.push({m,r:{error:e.message}})}
      const row=receipt(m,out[out.length-1].r,{run,independent});
      setReceipts(old=>[...old,row]);
      setResults([...out]);setHistory({...next});
    }
    setPrompt('');
  });
  const workflow=()=>run(async signal=>{
    if(!validateFlow(steps)||!source.trim())return;
    let input=source.trim();const out=[];setFlowResults([]);
    for(let i=0;i<steps.length;i++){
      const s=steps[i];if(signal.aborted)break;
      try{const r=await studioRequest(key,'/v1/chat/completions',{body:{model:s.model,messages:[{role:'system',content:s.instruction},{role:'user',content:input}],max_tokens:1024,stream:false},signal});out.push({m:(i+1)+'. '+s.model,r});setFlowResults([...out]);input=answer(r).slice(0,60000)}
      catch(e){if(e.name!=='AbortError'){out.push({m:(i+1)+'. '+s.model,r:{error:e.message}});setFlowResults([...out])}break}
    }
  });
  const importFlow=async e=>{const f=e.target.files?.[0];e.target.value='';if(!f)return;try{if(f.size>100000)throw new Error('Workflow file exceeds 100 KB');const flow=safeFlow(JSON.parse(await f.text()));setFlowName(flow.name);setSteps(flow.steps);setFlowResults([])}catch(e){setErr(e.message)}};
  const processDoc=()=>run(async signal=>{
    if(!file)throw new Error(t('selectFile'));setDocResult('');
    const readImage=async image=>answer(await studioRequest(key,'/v1/chat/completions',{body:{model:docModel,messages:[{role:'user',content:[{type:'text',text:docMode==='table'?'Extract visible table cells accurately as Markdown tables. Do not invent missing values.':'Transcribe the visible text accurately in its original language. Preserve line breaks.'},{type:'image_url',image_url:{url:image}}]}],max_tokens:4096,stream:false},signal}));
    if(docMode==='transcription'){
      if(file.size>15*1024*1024)throw new Error('Audio must be under 15 MB');
      const form=new FormData();form.append('model',docModel);form.append('file',file);setDocResult(answer(await studioRequest(key,'/v1/audio/transcriptions',{body:form,signal})));return;
    }
    if(docMode==='pdfText'||docMode==='pdfOCR'||(docMode==='table'&&(file.type==='application/pdf'||/\.pdf$/i.test(file.name)))){
      const {readPDF}=await import('../studioPDF.js');const p=await readPDF(file,pageLimit,docMode!=='pdfText');const out=[];
      for(const page of p.pages){if(signal.aborted)break;out.push('--- '+page.number+' / '+p.total+' ---\n'+(docMode==='pdfText'?page.text:await readImage(page.image)));setDocResult(out.join('\n\n')+(p.total>p.pages.length?'\n\n'+t('truncated'):''))}
      return;
    }
    setDocResult(await readImage(await fileDataURL(file)));
  });
  const chooseTemplate=x=>{setTpl(x);setVars(Object.fromEntries((x.variables||[]).map(v=>[v.name,v.default||''])));setTplResult(null)};
  const runTpl=()=>run(async signal=>{setTplResult(await studioRequest(key,'/v1/templates/'+encodeURIComponent(tpl.name)+'/run',{body:{variables:vars},signal}))});
  const documentChoices=docMode==='transcription'?audioModels:chatModels;
  const changeMode=v=>{setDocMode(v);setDocResult('');setFile(null);setDocModel(v==='transcription'?audioModels[0]||'':models.includes('nabu-ocr-fa')?'nabu-ocr-fa':chatModels[0]||'')};
  const liveChat=(health?.aliases||[]).filter(a=>a.kind==='chat'&&!a.disabled&&a.live_targets>0&&chatModels.includes(a.id));
  const providerChoices=[...new Set(liveChat.flatMap(a=>a.providers||[]))].sort();
  const availableIds=new Set(liveChat.map(a=>a.id));
  const suggestions=strategy==='byPrice'?priceRows.filter(x=>availableIds.has(x.name)).map(x=>({name:x.name,detail:dollar(x.range.min)+' – '+dollar(x.range.max)})):
    strategy==='bySpeed'?Object.entries(observed).filter(([name])=>chatModels.includes(name)).sort((a,b)=>a[1].ms-b[1].ms).map(([name,x])=>({name,detail:x.ms+' ms'})):
    strategy==='byQuality'?Object.entries(ratings).filter(([name,n])=>chatModels.includes(name)&&n>0).sort((a,b)=>b[1]-a[1]).map(([name,n])=>({name,detail:n+'/5'})):
    liveChat.filter(a=>(a.providers||[]).includes(preferredProvider)).map(a=>({name:a.id,detail:(a.providers||[]).join(', ')}));
  const refreshHealth=()=>run(async signal=>{
    const hs=await studioRequest(key,'/v1/health',{signal});setHealth(hs.data);
    if(hs.data.project){try{const r=await api.recentRequests();setRecent((r.requests||[]).filter(x=>x.project===hs.data.project).slice(0,100))}catch{setRecent([])}}
  });
  const canRun=!!key&&!busy;
  return <Layout title={t('title')} subtitle={t('subtitle')}>
    <nav className="studio-tabs" aria-label={t('title')}>{tabs.map(([id,icon])=><button key={id} type="button" className={'btn '+(tab===id?'btn-primary':'btn-outline')} aria-pressed={tab===id} onClick={()=>setTab(id)}><Icon name={icon} size={16}/>{t(id)}</button>)}</nav>
    {err&&<div className="banner-error" role="alert">{err}</div>}
    {tab!=='budget'&&<section className="card studio-form"><div className="card-head"><h3>{t('key')}</h3><button className="btn btn-ghost btn-sm" onClick={()=>navigate('tokens')}>{t('keys')}</button></div><p className="muted">{t('keyHelp')}</p>
      {minted&&<div className="studio-step"><h3>{t('createdSecret')}</h3><p className="muted">{t('secretOnce')}</p><input className="input" dir="ltr" aria-label={t('createdSecret')} readOnly value={minted.secret}/><div className="studio-actions"><button className="btn btn-outline" type="button" onClick={()=>navigator.clipboard?.writeText(minted.secret)}>{t('copy')}</button><button className="btn btn-outline" type="button" onClick={()=>setMinted(null)}>{t('done')}</button></div></div>}
      {key?<div className="studio-actions"><Icon name="check" size={16}/><span>{t('connected')} · {health?.project||key?.project||''}</span><button className="btn btn-outline" disabled={busy} onClick={disconnect}>{t('switchKey')}</button></div>:<>
        <div className="studio-actions" role="group" aria-label={t('key')}>{[['existing','existingKey'],['new','newKey'],['manual','manualKey']].map(([mode,label])=><button type="button" key={mode} className={'btn '+(keyMode===mode?'btn-primary':'btn-outline')} aria-pressed={keyMode===mode} disabled={busy} onClick={()=>setKeyMode(mode)}>{t(label)}</button>)}</div>
        {keyMode==='existing'&&<><form className="studio-actions" onSubmit={e=>{e.preventDefault();connectProject()}}><select className="input studio-key" aria-label={t('selectProject')} value={projectName} disabled={busy||keyListLoading} onChange={e=>setProjectName(e.target.value)}><option value="">{t('selectProject')}</option>{projectRows.map(p=><option key={p.name} value={p.name} disabled={p.disabled}>{p.name} · {p.prefix||''}{p.disabled?' · '+t('disabledKey'):''}</option>)}</select><button className="btn btn-primary" disabled={busy||keyListLoading||!projectRows.some(p=>p.name===projectName&&!p.disabled)}>{t('connect')}</button><button type="button" className="btn btn-outline" disabled={busy||keyListLoading} onClick={refreshProjects}>{t('refreshKeys')}</button></form>{keyListError&&<p className="banner-error" role="alert">{keyListError}</p>}{!keyListLoading&&!keyListError&&!projectRows.some(p=>!p.disabled)&&<p className="muted">{t('noExisting')}</p>}</>}
        {keyMode==='new'&&<form className="studio-form" onSubmit={e=>{e.preventDefault();createAndConnect()}}><div className="studio-grid"><label>{t('projectName')}<input className="input" required maxLength={100} value={newName} onChange={e=>setNewName(e.target.value)}/></label><label>{t('rateLimit')}<input className="input" type="number" min="1" max="600" step="1" required value={newRate} onChange={e=>setNewRate(e.target.value)}/></label></div><label>{t('allowedModels')}<input className="input" required dir="ltr" maxLength={2000} value={newAllow} onChange={e=>setNewAllow(e.target.value)}/></label><p className="muted">{t('allowedHint')}</p><button className="btn btn-primary" disabled={busy||!newName.trim()||!newAllow.trim()}>{t('createAndConnect')}</button></form>}
        {keyMode==='manual'&&<form className="studio-actions" onSubmit={e=>{e.preventDefault();connect()}}><input aria-label={t('key')} className="input studio-key" type="password" autoComplete="off" spellCheck={false} value={keyInput} onChange={e=>setKeyInput(e.target.value)} placeholder="ng-…"/><button className="btn btn-primary" disabled={busy||!keyInput.trim()}>{t('connect')}</button></form>}
      </>}
      {busy&&<button className="btn btn-outline btn-sm" onClick={()=>active.current?.abort()}>{t('cancel')}</button>}
    </section>}
    {tab==='playground'&&<><form className="card studio-form" onSubmit={e=>{e.preventDefault();chat()}}><div className="studio-grid">
      <label>{t('primary')}<ModelSelect value={model} onChange={setModel} models={chatModels}/></label><label>{t('compare')}<ModelSelect value={other} onChange={setOther} models={chatModels.filter(m=>m!==model)} empty={t('noCompare')}/></label>
      <label>{t('maxTokens')}<input className="input" type="number" min="64" max="4096" step="1" required value={maxTokens} onChange={e=>setMaxTokens(e.target.value)}/></label>
      <label>{t('system')}<input className="input" maxLength={4000} value={system} onChange={e=>setSystem(e.target.value)}/></label></div>
      {other&&other!==model&&<><label><input type="checkbox" checked={freshCompare} onChange={e=>setFreshCompare(e.target.checked)} disabled={busy}/> {t('rc20')}</label>{freshCompare&&<p className="muted">{t('rc21')}</p>}</>}
      {selectedSkills.length>0&&<div className="studio-actions">{selectedSkills.map(s=><button type="button" key={s} className="btn btn-outline btn-sm" onClick={()=>setSelectedSkills(x=>x.filter(i=>i!==s))}>{s} ×</button>)}</div>}
      <label>{t('prompt')}<textarea className="input" rows="5" maxLength={30000} required value={prompt} onChange={e=>setPrompt(e.target.value)}/></label>
      <div className="studio-actions"><button className="btn btn-primary" disabled={!canRun||!model||!prompt.trim()}>{busy?t('running'):t('run')}</button><button type="button" className="btn btn-outline" disabled={busy} onClick={()=>{setHistory({});setResults([])}}>{t('reset')}</button></div></form>
      <Receipts rows={receipts} update={setReceipts} busy={busy}/>
      <div className="studio-grid">{results.map(({m,r})=><Result key={m} title={m} r={r} rating={ratings[m]} onRate={n=>setRatings(x=>({...x,[m]:n}))}/>)}</div>
      {Object.entries(history).map(([m,msgs])=><details className="card" key={m}><summary>{t('history')} · {m}</summary>{msgs.map((v,i)=><p className="studio-output" key={i} dir="auto"><b>{v.role}</b>: {v.content}</p>)}</details>)}
      <div className="card studio-form"><h3>{t('estimate')}</h3><div className="studio-grid"><label>{t('inputTokens')}<input className="input" type="number" min="0" value={estimateInput} onChange={e=>setEstimateInput(e.target.value)}/></label><label>{t('outputTokens')}<input className="input" type="number" min="0" value={estimateOutput} onChange={e=>setEstimateOutput(e.target.value)}/></label></div><p className="muted">{t('estimateNote')}</p>{[...new Set([model,other].filter(Boolean))].map(m=>{const e=estimateRange(aliases.find(a=>a.alias===m),estimateInput,estimateOutput);return <div className="row" key={m}><b dir="ltr">{m}</b><span dir="ltr">{e?dollar(e.min)+' – '+dollar(e.max):t('unknown')}</span></div>})}</div></>}
    {tab==='budget'&&<><BudgetPanel/><TeamsPanel/></>}
    {tab==='routing'&&<><div className="card studio-form"><div className="card-head"><h3>{t('status')}</h3><button className="btn btn-outline" disabled={!canRun} onClick={refreshHealth}>{t('refresh')}</button></div><p className="muted">{t('healthNote')}</p><h2>{health?.status||'—'}</h2><p>{t('targets')}: {health?health.aliases?.reduce((n,a)=>n+(a.live_targets||0),0)??0:'—'}</p><button className="btn btn-outline" onClick={()=>navigate('models')}>{t('modelSettings')}</button></div>
      <div className="studio-grid">{(health?.aliases||[]).map(a=><article className="card" key={a.id}><div className="card-head"><h3 dir="ltr">{a.id}</h3><span>{a.disabled?'disabled':a.live_targets+'/'+a.configured_targets}</span></div><p className="muted" dir="ltr">{(a.providers||[]).join(', ')}</p>{(a.warnings||[]).map((w,i)=><p key={i} className="muted">{w}</p>)}</article>)}</div>
      <div className="card studio-form"><h3>{t('strategy')}</h3><p className="muted">{t('routeNote')} {t('sampleNote')}</p><label>{t('strategy')}<select className="input" value={strategy} onChange={e=>setStrategy(e.target.value)}>{['byPrice','bySpeed','byQuality','byProvider'].map(v=><option key={v} value={v}>{t(v)}</option>)}</select></label>{strategy==='byProvider'&&<label>{t('provider')}<select className="input" value={preferredProvider} onChange={e=>setPreferredProvider(e.target.value)}><option value="">{t('choose')}</option>{providerChoices.map(p=><option key={p}>{p}</option>)}</select></label>}
      {!suggestions.length&&<p className="muted">{t('noMeasurements')}</p>}{suggestions.slice(0,10).map(x=><div className="row" key={x.name}><b dir="ltr" style={{overflowWrap:'anywhere'}}>{x.name}</b><span dir="ltr">{x.detail}</span><button className="btn btn-outline btn-sm" onClick={()=>{setModel(x.name);setOther('');setTab('playground')}}>{t('choose')}</button></div>)}</div>
      {recent.length>0&&<div className="card studio-form"><h3>{t('recent')}</h3><div className="studio-metrics"><span>{t('recent')}: {recent.length}</span><span>{t('denials')}: {recent.filter(x=>x.denied).length}</span><span>{t('recorded')}: <b dir="ltr">{dollar(recent.reduce((n,x)=>n+(Number(x.cost_usd)||0),0))}</b></span></div></div>}</>}
    {tab==='workflow'&&<><div className="card studio-form"><h3>{t('agents')}</h3><div className="studio-actions">{[...(health?.agents||[]),...(health?.flows||[])].map(m=><button key={m} className="btn btn-outline btn-sm" onClick={()=>{setModel(m);setTab('playground')}}>{m}</button>)}</div>{admin&&<button className="btn btn-outline" onClick={()=>navigate('agents')}>{t('flowSettings')}</button>}</div>
      <form className="card studio-form" onSubmit={e=>{e.preventDefault();workflow()}}><p className="muted">{t('workflowNote')}</p><label>{t('flowName')}<input className="input" value={flowName} maxLength={80} onChange={e=>setFlowName(e.target.value)}/></label><label>{t('source')}<textarea className="input" rows="3" maxLength={30000} value={source} onChange={e=>setSource(e.target.value)}/></label>
      {steps.map((s,i)=><div className="studio-step" key={i}><div className="card-head"><h3>{i+1}. {t('primary')}</h3><button type="button" className="btn btn-ghost btn-sm" disabled={steps.length===1||busy} onClick={()=>setSteps(x=>x.filter((_,j)=>j!==i))}>{t('remove')}</button></div><ModelSelect value={s.model} models={chatModels} onChange={v=>setSteps(x=>x.map((a,j)=>j===i?{...a,model:v}:a))}/><label>{t('instructions')}<textarea className="input" rows="3" maxLength={4000} value={s.instruction} onChange={e=>setSteps(x=>x.map((a,j)=>j===i?{...a,instruction:e.target.value}:a))}/></label></div>)}
      <div className="studio-actions"><button type="button" className="btn btn-outline" disabled={steps.length>=5||busy} onClick={()=>setSteps(x=>[...x,{model,instruction:''}])}>{t('addStep')}</button><button type="button" className="btn btn-outline" disabled={!validateFlow(steps)} onClick={()=>saveFile('nabugate-workflow.json',JSON.stringify(safeFlow({name:flowName,steps}),null,2),'application/json')}>{t('export')}</button><label className="btn btn-outline studio-import">{t('import')}<input type="file" accept=".json,application/json" onChange={importFlow} disabled={busy}/></label><button className="btn btn-primary" disabled={!canRun||!validateFlow(steps)||!source.trim()||steps.some(s=>!chatModels.includes(s.model))}>{busy?t('running'):t('run')}</button></div></form>
      <div className="studio-grid">{flowResults.map(({m,r})=><Result key={m} title={m} r={r}/>)}</div></>}
    {tab==='documents'&&<div className="card studio-form"><p className="muted">{t('docHelp')}</p><div className="studio-actions">{['ocr','pdfText','pdfOCR','table','transcription'].map(m=><button type="button" key={m} className={'btn '+(docMode===m?'btn-primary':'btn-outline')} disabled={busy} onClick={()=>changeMode(m)}>{t(m)}</button>)}</div>
      {docMode!=='pdfText'&&<label>{t('primary')}<ModelSelect value={docModel} onChange={setDocModel} models={documentChoices}/></label>}
      <label>{t('file')}<input key={docMode} className="input" type="file" accept={docMode==='transcription'?'audio/*':docMode==='pdfText'||docMode==='pdfOCR'?'.pdf,application/pdf':docMode==='table'?'image/png,image/jpeg,image/webp,.pdf,application/pdf':'image/png,image/jpeg,image/webp'} onChange={e=>{setFile(e.target.files?.[0]||null);setDocResult('')}} disabled={busy}/></label>
      {['pdfText','pdfOCR','table'].includes(docMode)&&<label>{t('pages')}<input className="input" type="number" min="1" max="5" value={pageLimit} onChange={e=>setPageLimit(e.target.value)}/></label>}
      <button type="button" className="btn btn-primary" disabled={busy||!file||(docMode!=='pdfText'&&(!key||!docModel))} onClick={processDoc}>{busy?t('running'):t('run')}</button>
      {docResult&&<><pre className="studio-output" dir="auto">{docResult}</pre><button className="btn btn-outline" onClick={()=>saveFile('nabugate-document.txt',docResult)}>{t('download')}</button></>}</div>}
    {tab==='catalog'&&<><CommunityCatalog admin={admin} models={chatModels} onUse={x=>{setModel(x.model);setOther('');setSystem(x.prompt);setHistory({});setResults([]);setTab('playground')}}/><div className="card studio-form"><p className="muted">{t('marketplaceNote')}</p><input className="input" placeholder={t('search')} value={q} onChange={e=>setQ(e.target.value)}/></div><div className="studio-grid">{templates.filter(x=>!q||[x.name,textOf(x.title,lang),textOf(x.description,lang)].join(' ').toLowerCase().includes(q.toLowerCase())).map(x=><article className="card studio-form" key={x.name}><h3>{textOf(x.title,lang)||x.name}</h3><p className="muted">{textOf(x.description,lang)}</p><span dir="ltr">{x.model}</span><button className="btn btn-outline" onClick={()=>chooseTemplate(x)}>{t('choose')}</button></article>)}</div>
      {tpl&&<form className="card studio-form" onSubmit={e=>{e.preventDefault();runTpl()}}><h3>{textOf(tpl.title,lang)||tpl.name}</h3>{(tpl.variables||[]).map(v=><label key={v.name}>{textOf(v.label,lang)||v.name}{v.options?.length?<select className="input" required={v.required} value={vars[v.name]||''} onChange={e=>setVars(x=>({...x,[v.name]:e.target.value}))}><option value="">{t('choose')}</option>{v.options.map(o=><option key={o}>{o}</option>)}</select>:<textarea className="input" rows={v.multiline?4:1} maxLength={20000} required={v.required} value={vars[v.name]||''} onChange={e=>setVars(x=>({...x,[v.name]:e.target.value}))}/>}</label>)}<button className="btn btn-primary" disabled={!canRun}>{t('runTemplate')}</button></form>}
      {tplResult&&<Result r={tplResult} title={tpl?.name||t('result')}/>}
      <h3>{t('skills')}</h3><div className="studio-grid">{skills.map(s=><article key={s.name} className="card studio-form"><h3>{textOf(s.title,lang)||s.name}</h3><p className="muted">{textOf(s.description,lang)}</p><button className="btn btn-outline" onClick={()=>{setSelectedSkills(x=>[...new Set([...x,s.name])]);setTab('playground')}}>{t('useSkill')}</button></article>)}</div></>}
  </Layout>;
}
