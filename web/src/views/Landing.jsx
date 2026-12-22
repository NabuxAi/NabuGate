import { useEffect, useRef, useState } from 'react';
import * as api from '../api.js';
import Icon from '../components/Icon.jsx';
import CodeBlock from '../components/CodeBlock.jsx';
import { LangSwitch, Logo, ThemeToggle } from '../components/Brand.jsx';
import { fmtDigits, fmtInt, langHref, useI18n, useT } from '../i18n/index.jsx';
import { gatewayBase, siteOrigin } from '../origin.js';
import { IntroButton, IntroDialog, useIntro } from './IntroVideo.jsx';
import ClaudeAdvisor from './ClaudeAdvisor.jsx';
import Faq from './landing/Faq.jsx';
import Gate from './landing/Gate.jsx';
import PriceBoard from './landing/PriceBoard.jsx';
import Rail from './landing/Rail.jsx';
import Relay from './landing/Relay.jsx';
import TryLive from './landing/TryLive.jsx';
import { useEngagement } from './landing/engagement.js';
import { useMotion, useScene } from './landing/scene.js';
import '../styles/landing.css';

/*
 * The public home page: one walk, from the road outside the gate to the key
 * that opens it. The scroll moves the camera and never hides the words; with
 * reduced motion every scene is laid out finished, one under the other.
 *
 * Everything on it is either live (the demo, the model count, the prices) or a
 * fact the gateway enforces. No invented customer counts, uptime or discounts.
 */

const T = {
  fa: {
    brand: 'نبوگیت',
    navClaude: 'مشکل کلاود',
    navPrices: 'قیمت مدل‌ها',
    navTools: 'اتصال ابزارها',
    navTopup: 'شارژ',
    navDocs: 'مستندات',
    signIn: 'ورود',
    getStarted: 'شروع کنید',
    openConsole: 'رفتن به پنل',
    menu: 'منو',
    heroStrong: 'مشکل کلاود',
    heroLight: 'حل شد',
    heroSub: 'Claude Code، Claude Desktop و Codex را با یک کلید نبوگیت وصل کنید: بدون اکانت شخصی کلاود، بدون تحریم‌شکن و با پرداخت تومانی. همان کلید GPT، Gemini و DeepSeek را هم باز می‌کند.',
    guide: 'راهنمای اتصال Claude',
    scroll: 'برای عبور از دروازه، پایین بروید',
    throughTitle: 'از این‌جا به بعد، فقط یک کلید',
    through1: 'اکانت شخصی کلاود نمی‌سازید',
    through2: 'از اینترنت ایران وصل می‌شوید',
    through3: 'به‌اندازهٔ مصرف پول می‌دهید',
    liveModels: 'همین حالا {n} مدل و نام مستعار پشت این کلید است.',
    crossTitle: 'هرچه بین شما و کلاود بود، این‌جا خط خورد',
    was1: 'شمارهٔ مجازی برای ساخت اکانت', now1: 'ثبت‌نام با ایمیل، گوگل یا حساب نابو',
    was2: 'کارت ارزی یا واسطهٔ پرداخت', now2: 'درگاه بانکی، به تومان و با نرخ روز',
    was3: 'تحریم‌شکن و آی‌پی ثابت', now3: 'ابزار شما فقط با آدرس نبوگیت حرف می‌زند',
    was4: 'ترس از بسته‌شدن اکانت', now4: 'اکانت کلاودی به نام شما نیست که بسته شود',
    was5: 'سقف ۵ ساعته و هفتگی', now5: 'تا موجودی دارید، کار می‌کنید',
    was6: 'اشتراک ماهانه، حتی ماهی که کار نکردید', now6: 'فقط مصرف واقعی؛ موجودی منقضی نمی‌شود',
    claudeNote: 'نبوگیت دسترسی API است، نه اشتراک Claude.ai؛ همهٔ قابلیت‌های Claude Desktop را ندارد و در دسترس بودن همیشگی یک مدل را تضمین نمی‌کند.',
    devTitle: 'با همان ابزاری که الان باز است',
    devSub: 'تنظیم هر ابزار همین چند خط است. کلید خودتان را جای نمونه بگذارید.',
    devMore: 'راهنمای کامل هر ابزار',
    devTabs: 'ابزارها',
    videoTitle: 'ویدیو: اتصال Claude Desktop، قدم‌به‌قدم',
    wallTitle: 'پشت همان یک کلید',
    f1t: 'هر دو قالب OpenAI و Anthropic',
    f1b: 'فقط آدرس پایه عوض می‌شود. ابزارها، خروجی ساختاریافته، استریم و تصویر دست‌نخورده عبور می‌کنند.',
    f2t: 'همهٔ انواع مدل',
    f2b: 'گفت‌وگو، embedding، ساخت تصویر و ویدیو، گفتار، رونویسی و صدای زنده.',
    f3t: 'هزینهٔ هر درخواست پیداست',
    f3b: 'موجودی باقی‌مانده در هدر هر پاسخ می‌آید و هر درخواست در پنل با مدل، توکن و هزینه ثبت می‌شود.',
    f4t: 'متن گفت‌وگو در گزارش نمی‌ماند',
    f4b: 'گزارش فقط مدل، توکن، زمان و هزینه را نگه می‌دارد. ذخیرهٔ گفت‌وگو با خواست خودتان است و پاک می‌شود.',
    f5t: 'کلید خودتان را هم بیاورید',
    f5b: 'اگر از ارائه‌دهنده کلید دارید، همان را بفرستید؛ مصرف ثبت می‌شود و از موجودی چیزی کم نمی‌شود.',
    f6t: 'ایجنت و فلو، مثل یک مدل',
    f6b: 'یک دستیار آماده یا یک زنجیرهٔ چندمرحله‌ای را با یک درخواست معمولی صدا بزنید.',
    teamTitle: 'برای تیم، بدون دست‌به‌دست‌کردن کلید',
    team1: 'فضای کاری مشترک با سه نقش: مالک، مشارکت‌کننده و بیننده',
    team2: 'برای هر برنامه یک کلید جدا، با مدل‌ها، مبدأها و سقف درخواست خودش',
    team3: 'سقف خرج روزانه و ماهانه برای هر پروژه؛ از آن که گذشت، درخواست تازه رد می‌شود',
    team4: 'گزارش مصرف هر عضو؛ کلید و موجودی کسی به دیگری نشان داده نمی‌شود',
    howTitle: 'سه قدم تا اولین جواب',
    s1t: 'حساب بسازید', s1b: 'با ایمیل، گوگل یا حساب نابو.',
    s2t: 'موجودی اضافه کنید', s2b: 'از ۱ دلار، با درگاه بانکی و به تومان.',
    s3t: 'کلید بسازید و وصل شوید', s3b: 'کلید و آدرس پایه را در ابزارتان بگذارید.',
    priceTitle: 'هر وقت خواستید شارژ کنید',
    priceSub: 'اشتراک اجباری ندارد. مبلغ را خودتان انتخاب می‌کنید و هر درخواست به قیمت همان مدل از آن کم می‌شود.',
    pStarterB: 'برای آزمایش مدل‌ها و پروژه‌های کوچک',
    pProB: 'برای کدنویسی روزمره با Claude Code و Cursor',
    pTeamB: 'برای چند برنامه یا یک تیم',
    pCredit: 'موجودی',
    choose: 'انتخاب در پنل',
    priceNote: 'هر مبلغی از ۱ تا ۵٬۰۰۰ دلار. پرداخت به تومان با نرخ روز است و اطلاعات کارت به ما نمی‌رسد.',
    endLight: 'مشکل کلاود',
    endStrong: 'حل شد',
    endSub: 'کلیدتان را بسازید و همین امروز اولین درخواست را بفرستید.',
    tFrom: 'مبدأ', tFromV: 'ابزار شما',
    tTo: 'مقصد', tToV: 'همهٔ مدل‌ها',
    tCredit: 'شروع از', tExpiry: 'انقضای موجودی', tExpiryV: 'ندارد',
    readDocs: 'مطالعهٔ مستندات',
    railGate: 'دروازه', railTry: 'امتحان زنده', railFallback: 'مسیر جایگزین', railWall: 'امکانات', railTeam: 'تیم', railFaq: 'پرسش‌ها', railKey: 'کلید شما',
    footTag: 'یک کلید برای همهٔ مدل‌های هوش مصنوعی، سازگار با OpenAI و Anthropic.',
    footProduct: 'محصول', footDev: 'راهنماها', footAccount: 'حساب',
    footModels: 'مدل‌ها', footApi: 'مرجع API', footStatus: 'وضعیت سرویس', footSignup: 'ثبت‌نام', footPay: 'مشکلات پرداخت',
    rights: 'تمامی حقوق محفوظ است.',
  },
  en: {
    brand: 'NabuGate',
    navClaude: 'Claude access',
    navPrices: 'Model prices',
    navTools: 'Connect a tool',
    navTopup: 'Top up',
    navDocs: 'Docs',
    signIn: 'Sign in',
    getStarted: 'Get started',
    openConsole: 'Open console',
    menu: 'Menu',
    heroStrong: 'Every AI model.',
    heroLight: 'One API.',
    heroSub: 'Connect Claude Code, Claude Desktop, Codex or your own app with a single NabuGate key. The same key opens Claude, GPT, Gemini and DeepSeek, and you pay only for what you use.',
    guide: 'Connect Claude',
    scroll: 'Scroll to go through the gate',
    throughTitle: 'From here on, it’s one key',
    through1: 'No personal Claude account to create',
    through2: 'No VPN to keep running',
    through3: 'No bill for a month you didn’t use',
    liveModels: 'Right now {n} models and aliases are behind this key.',
    crossTitle: 'Everything between you and Claude, crossed out',
    was1: 'A phone number the sign-up will accept', now1: 'Sign up with email, Google or Nabu',
    was2: 'An international card, or a middleman', now2: 'The bank’s own payment page',
    was3: 'A VPN and an address that never changes', now3: 'Your tool only talks to NabuGate',
    was4: 'Waiting for the account to be banned', now4: 'No Claude account in your name to close',
    was5: '5-hour and weekly limits', now5: 'If you have balance, you can work',
    was6: 'A subscription, even in a month you didn’t work', now6: 'Only real usage; balance never expires',
    claudeNote: 'NabuGate is API access, not a Claude.ai subscription. It doesn’t include every Claude Desktop feature and can’t guarantee that a model is always available.',
    devTitle: 'In the tool you already have open',
    devSub: 'Each setup is a few lines. Put your own key where the sample is.',
    devMore: 'Full guide for every tool',
    devTabs: 'Tools',
    videoTitle: 'Video: connecting Claude Desktop, step by step',
    wallTitle: 'Behind the same key',
    f1t: 'Both OpenAI and Anthropic formats',
    f1b: 'Only the base URL changes. Tools, structured output, streaming and images pass through untouched.',
    f2t: 'Every kind of model',
    f2b: 'Chat, embeddings, image and video generation, speech, transcription and live voice.',
    f3t: 'The cost of each request is visible',
    f3b: 'The remaining balance comes back in a header on every response, and the console lists each request with its model, tokens and cost.',
    f4t: 'Your text stays out of the log',
    f4b: 'The log keeps the model, tokens, time and cost. Storing a conversation is your choice, and you can delete it.',
    f5t: 'Bring your own key too',
    f5b: 'If you have a key from a provider, send it: usage is recorded and nothing leaves your balance.',
    f6t: 'Agents and flows, called like a model',
    f6b: 'Run a ready-made assistant or a chain of several steps with one ordinary request.',
    teamTitle: 'For a team, without passing a key around',
    team1: 'A shared workspace with three roles: owner, contributor and viewer',
    team2: 'A separate key for each app, with its own models, origins and request limit',
    team3: 'Daily and monthly spending limits per project; past one, new requests are refused',
    team4: 'Usage by member; nobody sees another person’s key or balance',
    howTitle: 'Three steps to the first answer',
    s1t: 'Create an account', s1b: 'With email, Google or Nabu.',
    s2t: 'Add balance', s2b: 'From $1, on the bank’s secure page.',
    s3t: 'Make a key and connect', s3b: 'Put the key and the base URL in your tool.',
    priceTitle: 'Top up when you want to',
    priceSub: 'There is no forced subscription. You choose the amount, and each request is deducted at that model’s price.',
    pStarterB: 'To try models and small projects',
    pProB: 'For daily coding with Claude Code and Cursor',
    pTeamB: 'For several apps or a team',
    pCredit: 'balance',
    choose: 'Choose in console',
    priceNote: 'Any amount from $1 to $5,000. Card details never reach us.',
    endLight: 'Every AI model.',
    endStrong: 'One key.',
    endSub: 'Make your key and send the first request today.',
    tFrom: 'From', tFromV: 'Your tool',
    tTo: 'To', tToV: 'Every model',
    tCredit: 'Starts at', tExpiry: 'Balance expires', tExpiryV: 'Never',
    readDocs: 'Read the docs',
    railGate: 'The gate', railTry: 'Try it live', railFallback: 'Fallback', railWall: 'Features', railTeam: 'Teams', railFaq: 'Questions', railKey: 'Your key',
    footTag: 'One key for every AI model, compatible with OpenAI and Anthropic.',
    footProduct: 'Product', footDev: 'Guides', footAccount: 'Account',
    footModels: 'Models', footApi: 'API reference', footStatus: 'Service status', footSignup: 'Sign up', footPay: 'Payment issues',
    rights: 'All rights reserved.',
  },
  ar: {
    brand: 'نابوغيت',
    navClaude: 'الوصول إلى Claude',
    navPrices: 'أسعار النماذج',
    navTools: 'ربط الأدوات',
    navTopup: 'الشحن',
    navDocs: 'التوثيق',
    signIn: 'دخول',
    getStarted: 'ابدأ',
    openConsole: 'افتح اللوحة',
    menu: 'القائمة',
    heroStrong: 'كل نماذج الذكاء الاصطناعي',
    heroLight: 'واجهة واحدة',
    heroSub: 'اربط Claude Code وClaude Desktop وCodex أو تطبيقك بمفتاح نابوغيت واحد. المفتاح نفسه يفتح Claude وGPT وGemini وDeepSeek، وتدفع مقابل ما تستخدم فقط.',
    guide: 'دليل ربط Claude',
    scroll: 'مرّر للأسفل لتعبر البوابة',
    throughTitle: 'من هنا فصاعدًا، مفتاح واحد فقط',
    through1: 'لا تحتاج إلى حساب Claude شخصي',
    through2: 'لا تحتاج إلى VPN',
    through3: 'لا فاتورة عن شهر لم تستخدمه',
    liveModels: 'خلف هذا المفتاح الآن {n} نموذجًا واسمًا مستعارًا.',
    crossTitle: 'كل ما كان بينك وبين Claude شُطب هنا',
    was1: 'رقم هاتف يقبله التسجيل', now1: 'سجّل بالبريد أو غوغل أو حساب نابو',
    was2: 'بطاقة دولية أو وسيط للدفع', now2: 'صفحة الدفع الخاصة بالبنك',
    was3: 'VPN وعنوان لا يتغير', now3: 'أداتك تتحدث مع نابوغيت فقط',
    was4: 'القلق من حظر الحساب', now4: 'لا حساب Claude باسمك ليُغلق',
    was5: 'حدود كل ٥ ساعات وكل أسبوع', now5: 'ما دام لديك رصيد، تستطيع العمل',
    was6: 'اشتراك شهري حتى في شهر لم تعمل فيه', now6: 'الاستخدام الفعلي فقط؛ والرصيد لا ينتهي',
    claudeNote: 'نابوغيت وصول عبر API وليس اشتراك Claude.ai. لا يشمل كل مزايا Claude Desktop ولا يضمن توفّر نموذج بعينه دائمًا.',
    devTitle: 'في الأداة المفتوحة أمامك الآن',
    devSub: 'إعداد كل أداة بضعة أسطر. ضع مفتاحك مكان المثال.',
    devMore: 'دليل كامل لكل أداة',
    devTabs: 'الأدوات',
    videoTitle: 'فيديو: ربط Claude Desktop خطوة بخطوة',
    wallTitle: 'خلف المفتاح نفسه',
    f1t: 'صيغتا OpenAI وAnthropic معًا',
    f1b: 'يتغير عنوان الأساس فقط. تمر الأدوات والمخرجات المنظّمة والبث والصور كما هي.',
    f2t: 'كل أنواع النماذج',
    f2b: 'دردشة وتضمين وتوليد صور وفيديو وكلام وتفريغ وصوت مباشر.',
    f3t: 'تكلفة كل طلب ظاهرة',
    f3b: 'يعود الرصيد المتبقي في ترويسة كل رد، وتعرض اللوحة كل طلب بنموذجه ورموزه وتكلفته.',
    f4t: 'نصّك لا يبقى في السجل',
    f4b: 'يحفظ السجل النموذج والرموز والوقت والتكلفة. تخزين المحادثة باختيارك ويمكنك حذفها.',
    f5t: 'أحضر مفتاحك أيضًا',
    f5b: 'إن كان لديك مفتاح من مزوّد فأرسله: يُسجَّل الاستخدام ولا يُخصم شيء من رصيدك.',
    f6t: 'وكلاء وتدفقات تُستدعى كنموذج',
    f6b: 'شغّل مساعدًا جاهزًا أو سلسلة من عدة خطوات بطلب عادي واحد.',
    teamTitle: 'للفريق، دون تمرير المفتاح بين الأيدي',
    team1: 'مساحة عمل مشتركة بثلاثة أدوار: مالك ومساهم ومشاهد',
    team2: 'مفتاح منفصل لكل تطبيق بنماذجه ومصادره وحدّ طلباته',
    team3: 'حدّ إنفاق يومي وشهري لكل مشروع؛ بعد تجاوزه تُرفض الطلبات الجديدة',
    team4: 'استهلاك كل عضو؛ ولا يرى أحد مفتاح غيره أو رصيده',
    howTitle: 'ثلاث خطوات إلى أول رد',
    s1t: 'أنشئ حسابًا', s1b: 'بالبريد أو غوغل أو حساب نابو.',
    s2t: 'أضف رصيدًا', s2b: 'من دولار واحد في صفحة البنك الآمنة.',
    s3t: 'أنشئ مفتاحًا واتصل', s3b: 'ضع المفتاح وعنوان الأساس في أداتك.',
    priceTitle: 'اشحن متى أردت',
    priceSub: 'لا اشتراك إجباري. تختار المبلغ، ويُخصم كل طلب بسعر نموذجه.',
    pStarterB: 'لتجربة النماذج والمشاريع الصغيرة',
    pProB: 'للبرمجة اليومية مع Claude Code وCursor',
    pTeamB: 'لعدة تطبيقات أو لفريق',
    pCredit: 'رصيد',
    choose: 'اختر في اللوحة',
    priceNote: 'أي مبلغ من ١ إلى ٥٬٠٠٠ دولار. بيانات البطاقة لا تصل إلينا.',
    endLight: 'كل النماذج',
    endStrong: 'مفتاح واحد',
    endSub: 'أنشئ مفتاحك وأرسل أول طلب اليوم.',
    tFrom: 'من', tFromV: 'أداتك',
    tTo: 'إلى', tToV: 'كل النماذج',
    tCredit: 'يبدأ من', tExpiry: 'انتهاء الرصيد', tExpiryV: 'لا ينتهي',
    readDocs: 'اقرأ التوثيق',
    railGate: 'البوابة', railTry: 'تجربة حية', railFallback: 'المسار البديل', railWall: 'المزايا', railTeam: 'الفريق', railFaq: 'الأسئلة', railKey: 'مفتاحك',
    footTag: 'مفتاح واحد لكل نماذج الذكاء الاصطناعي، متوافق مع OpenAI وAnthropic.',
    footProduct: 'المنتج', footDev: 'الأدلة', footAccount: 'الحساب',
    footModels: 'النماذج', footApi: 'مرجع API', footStatus: 'حالة الخدمة', footSignup: 'تسجيل', footPay: 'مشكلات الدفع',
    rights: 'جميع الحقوق محفوظة.',
  },
};

const KEY = 'ng-xxxxxxxxxxxxxxxx';

function snippets(origin, base, hello) {
  return [
    { id: 'claude', label: 'Claude Code', file: 'terminal', code: `export ANTHROPIC_BASE_URL="${origin}"\nexport ANTHROPIC_API_KEY="${KEY}"\nexport ANTHROPIC_AUTH_TOKEN="${KEY}"\nexport ANTHROPIC_MODEL="nabu-claude-sonnet"\nclaude` },
    { id: 'codex', label: 'Codex', file: '~/.codex/config.toml', code: `model = "nabu-smart"\nmodel_provider = "nabugate"\n\n[model_providers.nabugate]\nname = "NabuGate"\nbase_url = "${base}"\nenv_key = "OPENAI_API_KEY"\nwire_api = "responses"` },
    { id: 'cursor', label: 'Cursor', file: 'Settings, Models', code: `OpenAI API Key           ${KEY}\nOverride OpenAI Base URL ${base}\nAdd model                nabu-smart` },
    { id: 'cline', label: 'Cline, Roo Code', file: 'settings', code: `API Provider : OpenAI Compatible\nBase URL     : ${base}\nAPI Key      : ${KEY}\nModel ID     : nabu-smart` },
    { id: 'python', label: 'Python', file: 'python', code: `from openai import OpenAI\n\nclient = OpenAI(base_url="${base}", api_key="${KEY}")\n\nr = client.chat.completions.create(\n    model="nabu-smart",\n    messages=[{"role": "user", "content": "${hello}"}],\n)\nprint(r.choices[0].message.content)` },
    { id: 'node', label: 'Node.js', file: 'node', code: `import OpenAI from "openai";\n\nconst client = new OpenAI({ baseURL: "${base}", apiKey: "${KEY}" });\n\nconst r = await client.chat.completions.create({\n  model: "nabu-smart",\n  messages: [{ role: "user", content: "${hello}" }],\n});` },
    { id: 'curl', label: 'cURL', file: 'bash', code: `curl ${base}/chat/completions \\\n  -H "Authorization: Bearer ${KEY}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"nabu-fast","messages":[{"role":"user","content":"${hello}"}]}'` },
  ];
}

const CROSSED = [1, 2, 3, 4, 5, 6];
const PASSES = [[5, 'pStarterB'], [25, 'pProB'], [100, 'pTeamB']];
const BRICKS = [['f1', 'plug'], ['f2', 'layers'], ['f3', 'receipt'], ['f4', 'lock'], ['f5', 'key'], ['f6', 'flow']];

// The hosts whose footer links to the parent site's trust seal.
const TRUST_HOSTS = ['nabugate.ir', 'www.nabugate.ir', 'gate.nabuxai.ir'];

function Crossed({ was, now, motion }) {
  const ref = useScene('line', { on: motion });
  return (
    <li ref={ref} className="cn-cross">
      <del><span>{was}</span></del>
      <strong>{now}</strong>
    </li>
  );
}

function Hero({ t, lang, cta, ctaLabel, count, intro, motion }) {
  const { isRTL } = useI18n();
  const strong = <b>{t('heroStrong')}</b>;
  const light = <span>{t('heroLight')}</span>;
  const progress = useRef(0);
  const ref = useScene('pin', {
    on: motion,
    write: (p, el) => {
      progress.current = p;
      el.style.setProperty('--p', p.toFixed(4));
      // What the camera has passed cannot be clicked or tabbed to.
      el.dataset.beat = p < 0.27 ? 'road' : p < 0.55 ? 'arch' : 'vault';
    },
  });
  return (
    <section id="gate" className="cn-hero" ref={ref} data-beat="road">
      <div className="cn-stage cn-night">
        <Gate progress={progress} side={isRTL ? -1 : 1} motion={motion} />
        <div className="lp-container cn-open">
          <h1 className="cn-title">
            {lang === 'fa' ? <>{strong} {light}</> : <>{light} {strong}</>}
          </h1>
          <p className="cn-lead">{t('heroSub')}</p>
          <div className="cn-actions">
            <a href={cta} className="lp-btn lp-btn-primary lp-btn-lg">{ctaLabel}</a>
            <a href={langHref('/docs#claude-desktop', lang)} className="lp-btn lp-btn-outline lp-btn-lg">{t('guide')}</a>
            <IntroButton onClick={intro} />
          </div>
        </div>
        {motion && <p className="cn-hint"><Icon name="arrowDown" size={16} />{t('scroll')}</p>}
        <div className="lp-container cn-through">
          <h2 className="cn-h2">{t('throughTitle')}</h2>
          <ul>
            <li>{t('through1')}</li>
            <li>{t('through2')}</li>
            <li>{t('through3')}</li>
          </ul>
          {count > 0 && <p>{t('liveModels', { n: fmtInt(count) })}</p>}
        </div>
      </div>
    </section>
  );
}

// Bars drawn from the address itself, so each deployment's pass is its own.
const bars = (text) => [...text].flatMap((c) => { const n = c.charCodeAt(0); return [1 + (n % 3), 1 + ((n >> 2) % 3)]; });

function Pass({ t, base, cta, ctaLabel, motion }) {
  const ref = useScene('pass', { on: motion });
  const host = base.replace(/^https?:\/\//, '');
  return (
    <div className="cn-pass" ref={ref}>
      <div className="cn-pass-main">
        <div className="cn-pass-top"><Logo size={34} /><span>{t('brand')}</span></div>
        <dl>
          <div className="wide"><dt>{t('tFrom')}</dt><dd>{t('tFromV')}</dd></div>
          <div className="wide"><dt>{t('tTo')}</dt><dd>{t('tToV')}</dd></div>
          <div><dt>{t('tCredit')}</dt><dd><bdi dir="ltr">{fmtDigits('$1')}</bdi></dd></div>
          <div><dt>{t('tExpiry')}</dt><dd>{t('tExpiryV')}</dd></div>
        </dl>
        <code dir="ltr">{host}</code>
      </div>
      <div className="cn-pass-stub">
        <span className="cn-bars" aria-hidden="true">{bars(host).map((w, i) => <i key={i} style={{ flexGrow: w }} />)}</span>
        <code dir="ltr">ng-••••••••••••</code>
        <a href={cta} className="lp-btn lp-btn-lg cn-pass-cta">{ctaLabel}</a>
      </div>
    </div>
  );
}

export default function Landing({ signedIn = false }) {
  const t = useT(T);
  const { lang } = useI18n();
  useEngagement('home', lang);
  const motion = useMotion();
  const intro = useIntro();
  const [models, setModels] = useState([]);
  const [menu, setMenu] = useState(false);
  const [tab, setTab] = useState('claude');
  const [scrolled, setScrolled] = useState(false);
  const [passed, setPassed] = useState(false);

  useEffect(() => {
    api.publicModels().then((names) => setModels(Array.isArray(names) ? names : [])).catch(() => {});
    const onScroll = () => {
      setScrolled(window.scrollY > 8);
      // The header wears the night colours for as long as the gate is under it.
      setPassed(document.getElementById('gate').getBoundingClientRect().bottom < 72);
    };
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  const base = gatewayBase();
  const hello = lang === 'ar' ? 'مرحبا!' : lang === 'fa' ? 'سلام!' : 'Hello!';
  const snips = snippets(siteOrigin(), base, hello);
  const snip = snips.find((s) => s.id === tab) || snips[0];

  const cta = signedIn ? '/panel/' : '/panel/login';
  const topup = signedIn ? '/panel/plans' : '/panel/login';
  const ctaLabel = signedIn ? t('openConsole') : t('getStarted');
  const guideLang = ['fa', 'ar'].includes(lang) ? lang : 'en';

  const nav = [
    ['#iran-claude', t('navClaude')],
    ['#prices', t('navPrices')],
    ['#developers', t('navTools')],
    ['#pricing', t('navTopup')],
    [langHref('/docs', lang), t('navDocs')],
  ];
  const stops = [
    ['gate', t('railGate')], ['iran-claude', t('navClaude')], ['try', t('railTry')], ['fallback', t('railFallback')],
    ['prices', t('navPrices')], ['developers', t('navTools')], ['features', t('railWall')], ['team', t('railTeam')],
    ['pricing', t('navTopup')], ['faq', t('railFaq')], ['key', t('railKey')],
  ];
  const night = passed ? '' : ' cn-night';

  return (
    <div className={'lp' + (motion ? ' is-moving' : '')}>
      <IntroDialog open={intro.open} onClose={intro.close} />

      <header className={'lp-header' + night + (scrolled ? ' scrolled' : '') + (menu ? ' open' : '')}>
        <div className="lp-container lp-header-in">
          <a href={langHref('/', lang)} className="lp-logo" aria-label="NabuGate">
            <Logo size={34} />
            <span>{t('brand')}</span>
          </a>
          <nav className="lp-nav">
            {nav.map(([href, label]) => <a key={href} href={href}>{label}</a>)}
          </nav>
          <div className="lp-actions">
            <LangSwitch size="sm" />
            <ThemeToggle />
            {!signedIn && <a href="/panel/login" className="lp-btn lp-btn-ghost lp-hide-sm">{t('signIn')}</a>}
            <a href={cta} className="lp-btn lp-btn-primary lp-hide-sm">{ctaLabel}</a>
            <button type="button" className="icon-btn lp-menu-btn" onClick={() => setMenu((m) => !m)} aria-expanded={menu} aria-label={t('menu')}>
              <Icon name={menu ? 'x' : 'menu'} size={18} />
            </button>
          </div>
        </div>
        {menu && (
          <div className="lp-mobile-menu">
            {nav.map(([href, label]) => <a key={href} href={href} onClick={() => setMenu(false)}>{label}</a>)}
            <div className="lp-mobile-cta">
              {!signedIn && <a href="/panel/login" className="lp-btn lp-btn-outline">{t('signIn')}</a>}
              <a href={cta} className="lp-btn lp-btn-primary">{ctaLabel}</a>
            </div>
          </div>
        )}
      </header>
      <div className={night.trim()}><Rail stops={stops} /></div>

      <main>
        <Hero t={t} lang={lang} cta={cta} ctaLabel={ctaLabel} count={models.length} intro={intro.replay} motion={motion} />

        <section id="iran-claude" className="lp-section cn-crossed">
          <div className="lp-container">
            <h2 className="cn-h2">{t('crossTitle')}</h2>
            <ol>
              {CROSSED.map((n) => <Crossed key={n} was={t('was' + n)} now={t('now' + n)} motion={motion} />)}
            </ol>
            <div className="cn-crossed-foot">
              <p>{t('claudeNote')}</p>
              <a href={langHref('/docs#claude-code', lang)} className="lp-btn lp-btn-outline lp-btn-lg">{t('guide')}</a>
            </div>
          </div>
        </section>

        <TryLive lang={lang} signedIn={signedIn} />

        <Relay motion={motion} />

        <PriceBoard />
        <ClaudeAdvisor signedIn={signedIn} />

        <section id="developers" className="lp-section">
          <div className="lp-container">
            <header className="cn-head">
              <h2 className="cn-h2">{t('devTitle')}</h2>
              <p>{t('devSub')}</p>
            </header>
            <div className="cn-tools">
              <div className="cn-tools-code">
                <div className="cn-tabs" role="group" aria-label={t('devTabs')}>
                  {snips.map((s) => (
                    <button key={s.id} type="button" aria-pressed={snip.id === s.id} onClick={() => setTab(s.id)} dir="ltr">{s.label}</button>
                  ))}
                </div>
                <CodeBlock key={snip.id} code={snip.code} label={snip.file} />
                <a href={langHref('/docs#env', lang)} className="cn-link">{t('devMore')}</a>
              </div>
              <figure className="cn-film">
                <video controls playsInline preload="none" poster={`/guide/claude-desktop-${guideLang}.jpg`} src={`/guide/claude-desktop-${guideLang}.mp4`} aria-label={t('videoTitle')} />
                <figcaption>{t('videoTitle')}</figcaption>
              </figure>
            </div>
          </div>
        </section>

        <section id="features" className="lp-section">
          <div className="lp-container">
            <h2 className="cn-h2">{t('wallTitle')}</h2>
            <div className="cn-wall">
              {BRICKS.map(([k, icon]) => (
                <article key={k} className="cn-brick">
                  <Icon name={icon} size={24} stroke={1.5} />
                  <h3>{t(k + 't')}</h3>
                  <p>{t(k + 'b')}</p>
                </article>
              ))}
            </div>
          </div>
        </section>

        <section id="team" className="lp-section cn-team">
          <div className="lp-container">
            <h2 className="cn-h2">{t('teamTitle')}</h2>
            <ul>{[1, 2, 3, 4].map((n) => <li key={n}>{t('team' + n)}</li>)}</ul>
          </div>
        </section>

        <section id="how" className="lp-section cn-how">
          <div className="lp-container">
            <h2 className="cn-h2">{t('howTitle')}</h2>
            <ol>
              {[1, 2, 3].map((n) => (
                <li key={n}><span aria-hidden="true">{fmtInt(n)}</span><h3>{t(`s${n}t`)}</h3><p>{t(`s${n}b`)}</p></li>
              ))}
            </ol>
          </div>
        </section>

        <section id="pricing" className="lp-section">
          <div className="lp-container">
            <header className="cn-head">
              <h2 className="cn-h2">{t('priceTitle')}</h2>
              <p>{t('priceSub')}</p>
            </header>
            <div className="cn-topups">
              {PASSES.map(([amount, blurb]) => (
                <a key={amount} href={topup}>
                  <strong><bdi dir="ltr">{fmtDigits('$' + amount)}</bdi> <small>{t('pCredit')}</small></strong>
                  <span>{t(blurb)}</span>
                  <em>{t('choose')}</em>
                </a>
              ))}
            </div>
            <p className="cn-note">{t('priceNote')}</p>
          </div>
        </section>

        <Faq />

        <section id="key" className="lp-cta-wrap cn-end">
          <div className="lp-container">
            <div className="cn-end-copy">
              <h2 className="cn-title"><span>{t('endLight')}</span>{' '}<b>{t('endStrong')}</b></h2>
              <p className="cn-lead">{t('endSub')}</p>
              <a href={langHref('/docs', lang)} className="cn-link">{t('readDocs')}</a>
            </div>
            <Pass t={t} base={base} cta={cta} ctaLabel={ctaLabel} motion={motion} />
          </div>
        </section>
      </main>

      <footer className="lp-footer">
        <div className="lp-container">
          <div className="lp-footer-top">
            <div className="lp-footer-brand">
              <a href={langHref('/', lang)} className="lp-logo"><Logo size={32} /><span>{t('brand')}</span></a>
              <p>{t('footTag')}</p>
              {TRUST_HOSTS.includes(window.location.hostname) && <a data-nabux-parent-trust href="https://nabuxai.ir/#enamad" className="cn-trust">اطلاعات اعتماد وب‌سایت اصلی نابوکس</a>}
            </div>
            <div className="lp-footer-cols">
              <div>
                <h3>{t('footProduct')}</h3>
                <a href="#features">{t('railWall')}</a>
                <a href="#prices">{t('navPrices')}</a>
                <a href={langHref('/docs#models', lang)}>{t('footModels')}</a>
                <a href="/healthz">{t('footStatus')}</a>
              </div>
              <div>
                <h3>{t('footDev')}</h3>
                <a href={langHref('/docs#claude-code', lang)} dir="ltr">Claude Code</a>
                <a href={langHref('/docs#claude-desktop', lang)} dir="ltr">Claude Desktop</a>
                <a href={langHref('/docs#codex', lang)} dir="ltr">Codex</a>
                <a href={langHref('/docs#api-reference', lang)}>{t('footApi')}</a>
              </div>
              <div>
                <h3>{t('footAccount')}</h3>
                <a href="/panel/login">{t('signIn')}</a>
                <a href="/panel/login">{t('footSignup')}</a>
                <a href={langHref('/docs#payment-issues', lang)}>{t('footPay')}</a>
              </div>
            </div>
          </div>
          <div className="lp-footer-bottom">
            <span>© {fmtDigits(new Date().getFullYear())} NabuGate. {t('rights')}</span>
            <div className="lp-footer-controls"><LangSwitch size="sm" /><ThemeToggle /></div>
          </div>
        </div>
      </footer>
    </div>
  );
}
