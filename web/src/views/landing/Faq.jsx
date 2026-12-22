import Icon from '../../components/Icon.jsx';
import { langHref, useI18n, useT } from '../../i18n/index.jsx';

/*
 * Every answer here is something the gateway does or the docs say. What it does
 * not promise is said as plainly: no unlimited use, no guarantee about a
 * vendor's decisions.
 */

const T = {
  fa: {
    title: 'پرسش‌هایی که پیش از شروع می‌پرسند',
    sub: 'جوابتان این‌جا نیست؟ مستندات هر مورد را با جزئیات توضیح می‌دهد.',
    docs: 'مستندات کامل',
    q1: 'نبوگیت دقیقاً چه کار می‌کند؟',
    a1: 'یک آدرس و یک کلید به شما می‌دهد که مدل‌های Anthropic، OpenAI، Google و بقیه پشت آن هستند. ابزار یا برنامهٔ شما به نبوگیت وصل می‌شود و نبوگیت درخواست را به ارائه‌دهنده می‌رساند.',
    q2: 'برای استفاده از کلاود، اکانت Claude.ai لازم دارم؟',
    a2: 'نه. Claude Code و Claude Desktop با کلید نبوگیت کار می‌کنند و هزینه از موجودی نبوگیت شما کم می‌شود.',
    q3: 'ممکن است اکانتم بسته شود؟',
    a3: 'شما با حساب شخصی وارد کلاود نمی‌شوید، پس حسابی به نام شما نزد Anthropic نیست که بسته شود. در دسترس بودن هر مدل به ارائه‌دهندهٔ آن هم بستگی دارد و کسی نمی‌تواند آن را تضمین کند؛ برای همین پشت نام‌ها مسیر جایگزین گذاشته‌ایم.',
    q4: 'تحریم‌شکن لازم است؟',
    a4: 'نه. ابزار شما فقط با آدرس نبوگیت حرف می‌زند و ارتباط با ارائه‌دهنده از سرورهای نبوگیت برقرار می‌شود.',
    q5: 'این همان اشتراک Claude.ai است؟',
    a5: 'نه. نبوگیت دسترسی API است: به‌اندازهٔ مصرف پول می‌دهید. قابلیت‌هایی که فقط در اشتراک Claude.ai هستند جزو آن نیستند.',
    q6: 'با کدام ابزارها کار می‌کند؟',
    a6: 'Claude Code و Claude Desktop از مسیر Anthropic یعنی /v1/messages وصل می‌شوند. Codex، Cursor، Cline، Roo Code، Continue و SDKهای OpenAI از مسیر /v1. برای هرکدام راهنمای جدا داریم.',
    q7: 'هزینه چطور حساب می‌شود؟',
    a7: 'هر درخواست به قیمت همان مدل، به‌ازای توکن ورودی و خروجی، از موجودی دلاری شما کم می‌شود. موجودی باقی‌مانده در هدر هر پاسخ می‌آید و گزارش هر درخواست در پنل هست.',
    q8: 'سقف ۵ ساعته یا هفتگی دارد؟',
    a8: 'نه. تا وقتی موجودی دارید می‌توانید درخواست بفرستید. اگر بخواهید، خودتان می‌توانید برای هر کلید سقف درخواست بگذارید.',
    q9: 'موجودی‌ام منقضی می‌شود؟',
    a9: 'نه. موجودی شارژشده تاریخ انقضا ندارد و اگر مدتی استفاده نکنید، چیزی از آن کم نمی‌شود.',
    q10: 'چطور پرداخت کنم؟',
    a10: 'از ۱ تا ۵٬۰۰۰ دلار، از درگاه بانکی و به تومان با نرخ روز. اطلاعات کارت را در صفحهٔ بانک وارد می‌کنید و به ما نمی‌رسد.',
    q11: 'اگر پول کم شد و حسابم شارژ نشد؟',
    a11: 'فاکتور پیش از رفتن به بانک به نام حساب شما ثبت می‌شود و پنل وضعیتش را دوباره از درگاه می‌پرسد. پولی که تأیید نشود ظرف ۷۲ ساعت به کارت برمی‌گردد.',
    q12: 'با همین موجودی از GPT و Gemini هم می‌توانم استفاده کنم؟',
    a12: 'بله. موجودی برای همهٔ مدل‌هاست؛ فقط نام مدل را در درخواست عوض می‌کنید.',
    q13: 'گفت‌وگوهایم ذخیره می‌شود؟',
    a13: 'گزارش درخواست‌ها فقط مدل، تعداد توکن، زمان و هزینه را نگه می‌دارد، نه متن را. متن گفت‌وگو فقط وقتی ذخیره می‌شود که خودتان با conversation_id بخواهید، و می‌توانید پاکش کنید.',
    q14: 'می‌توانم آن را در ربات یا برنامهٔ خودم بگذارم؟',
    a14: 'بله. API با قالب OpenAI و Anthropic سازگار است. برای هر برنامه یک کلید جدا بسازید و مدل‌ها، مبدأها و سقف درخواستش را محدود کنید.',
    q15: 'اگر کلیدم لو رفت؟',
    a15: 'همان کلید را در پنل باطل کنید؛ بقیهٔ کلیدها کار خودشان را می‌کنند. متن کامل کلید فقط یک بار، موقع ساختن، نمایش داده می‌شود.',
    q16: 'بدون ثبت‌نام می‌شود امتحان کرد؟',
    a16: 'بله، بخش امتحان زندهٔ همین صفحه در هر ساعت پنج سؤال را جواب می‌دهد.',
  },
  en: {
    title: 'What people ask before they start',
    sub: 'Not here? The docs explain each of these in detail.',
    docs: 'Full documentation',
    q1: 'What does NabuGate do, exactly?',
    a1: 'It gives you one URL and one key with models from Anthropic, OpenAI, Google and others behind them. Your tool or app connects to NabuGate, and NabuGate takes the request to the provider.',
    q2: 'Do I need a Claude.ai account to use Claude?',
    a2: 'No. Claude Code and Claude Desktop work with a NabuGate key, and the cost comes out of your NabuGate balance.',
    q3: 'Can my account be banned?',
    a3: 'You don’t sign in to Claude with a personal account, so there is no account in your name at Anthropic to close. Whether a model is available also depends on its provider, and nobody can guarantee that; it is why the names have other routes behind them.',
    q4: 'Do I need a VPN?',
    a4: 'No. Your tool only talks to NabuGate’s address; the connection to the provider is made from NabuGate’s servers.',
    q5: 'Is this a Claude.ai subscription?',
    a5: 'No. NabuGate is API access: you pay for what you use. Features that exist only in a Claude.ai subscription are not part of it.',
    q6: 'Which tools does it work with?',
    a6: 'Claude Code and Claude Desktop connect through the Anthropic route, /v1/messages. Codex, Cursor, Cline, Roo Code, Continue and the OpenAI SDKs connect through /v1. Each one has its own guide.',
    q7: 'How is the cost worked out?',
    a7: 'Each request is deducted from your dollar balance at that model’s price for input and output tokens. The remaining balance comes back in a header on every response, and each request is listed in the console.',
    q8: 'Is there a 5-hour or weekly limit?',
    a8: 'No. You can send requests for as long as you have balance. If you want one, you can set a request limit on each key yourself.',
    q9: 'Does my balance expire?',
    a9: 'No. Credit you add has no expiry date, and nothing is taken from it while you are not using it.',
    q10: 'How do I pay?',
    a10: 'Any amount from $1 to $5,000, on the bank’s secure page. You enter your card details there; they never reach us.',
    q11: 'What if I’m charged and my balance doesn’t change?',
    a11: 'The invoice is recorded on your account before you leave for the bank, and the console asks the gateway about it again. A charge that is never confirmed goes back to your card within 72 hours.',
    q12: 'Can I use GPT and Gemini with the same balance?',
    a12: 'Yes. The balance covers every model; you only change the model name in the request.',
    q13: 'Are my conversations stored?',
    a13: 'The request log keeps the model, token count, time and cost, not the text. A conversation is stored only if you ask for it with a conversation_id, and you can delete it.',
    q14: 'Can I put it in my own bot or app?',
    a14: 'Yes. The API speaks both the OpenAI and the Anthropic format. Make a separate key for each app and limit its models, origins and request rate.',
    q15: 'What if a key leaks?',
    a15: 'Revoke that key in the console; the others keep working. A key’s full text is shown once, when you create it.',
    q16: 'Can I try it without signing up?',
    a16: 'Yes. The live demo on this page answers five questions an hour.',
  },
  ar: {
    title: 'ما يسأله الناس قبل البدء',
    sub: 'ليس هنا؟ يشرح التوثيق كل حالة بالتفصيل.',
    docs: 'التوثيق الكامل',
    q1: 'ماذا يفعل نابوغيت بالضبط؟',
    a1: 'يعطيك عنوانًا واحدًا ومفتاحًا واحدًا خلفهما نماذج Anthropic وOpenAI وGoogle وغيرها. تتصل أداتك أو تطبيقك بنابوغيت، ونابوغيت يوصل الطلب إلى المزوّد.',
    q2: 'هل أحتاج إلى حساب Claude.ai لاستخدام Claude؟',
    a2: 'لا. يعمل Claude Code وClaude Desktop بمفتاح نابوغيت، وتُخصم التكلفة من رصيدك في نابوغيت.',
    q3: 'هل يمكن أن يُحظر حسابي؟',
    a3: 'أنت لا تدخل إلى Claude بحساب شخصي، فلا يوجد حساب باسمك لدى Anthropic ليُغلق. توفّر أي نموذج يعتمد أيضًا على مزوّده ولا يستطيع أحد ضمانه؛ لهذا وضعنا خلف الأسماء مسارات بديلة.',
    q4: 'هل أحتاج إلى VPN؟',
    a4: 'لا. أداتك تتحدث مع عنوان نابوغيت فقط، والاتصال بالمزوّد يتم من خوادم نابوغيت.',
    q5: 'هل هذا اشتراك Claude.ai؟',
    a5: 'لا. نابوغيت وصول عبر API: تدفع مقابل ما تستخدم. المزايا الموجودة في اشتراك Claude.ai وحده ليست جزءًا منه.',
    q6: 'مع أي أدوات يعمل؟',
    a6: 'يتصل Claude Code وClaude Desktop عبر مسار Anthropic أي /v1/messages. وتتصل Codex وCursor وCline وRoo Code وContinue وحزم OpenAI عبر /v1. لكل أداة دليل خاص.',
    q7: 'كيف تُحسب التكلفة؟',
    a7: 'يُخصم كل طلب من رصيدك بالدولار بسعر ذلك النموذج لرموز الإدخال والإخراج. يعود الرصيد المتبقي في ترويسة كل رد، ويظهر كل طلب في اللوحة.',
    q8: 'هل هناك حدّ كل ٥ ساعات أو أسبوعي؟',
    a8: 'لا. يمكنك إرسال الطلبات ما دام لديك رصيد. وإن أردت، تستطيع وضع حدّ للطلبات على كل مفتاح.',
    q9: 'هل ينتهي رصيدي؟',
    a9: 'لا. الرصيد الذي تشحنه بلا تاريخ انتهاء، ولا يُخصم منه شيء حين لا تستخدمه.',
    q10: 'كيف أدفع؟',
    a10: 'أي مبلغ من ١ إلى ٥٬٠٠٠ دولار في صفحة البنك الآمنة. تُدخل بيانات البطاقة هناك ولا تصل إلينا.',
    q11: 'ماذا لو خُصم المبلغ ولم يُشحن حسابي؟',
    a11: 'تُسجَّل الفاتورة على حسابك قبل الذهاب إلى البنك، وتسأل اللوحة البوابة عنها مجددًا. المبلغ الذي لا يتأكد يعود إلى بطاقتك خلال ٧٢ ساعة.',
    q12: 'هل أستخدم GPT وGemini بالرصيد نفسه؟',
    a12: 'نعم. الرصيد لكل النماذج؛ تغيّر اسم النموذج في الطلب فقط.',
    q13: 'هل تُخزَّن محادثاتي؟',
    a13: 'يحفظ سجل الطلبات النموذج وعدد الرموز والوقت والتكلفة، لا النص. لا تُخزَّن المحادثة إلا إذا طلبت ذلك بـ conversation_id، ويمكنك حذفها.',
    q14: 'هل أضعه في روبوتي أو تطبيقي؟',
    a14: 'نعم. تتوافق الواجهة مع صيغتي OpenAI وAnthropic. أنشئ مفتاحًا لكل تطبيق وحدّد نماذجه ومصادره وعدد طلباته.',
    q15: 'ماذا لو تسرّب مفتاح؟',
    a15: 'ألغِ ذلك المفتاح في اللوحة وتبقى بقية المفاتيح عاملة. يظهر النص الكامل للمفتاح مرة واحدة عند إنشائه.',
    q16: 'هل أجرّبه دون تسجيل؟',
    a16: 'نعم. العرض الحي في هذه الصفحة يجيب عن خمسة أسئلة كل ساعة.',
  },
};

const COUNT = 16;

export default function Faq() {
  const t = useT(T);
  const { lang } = useI18n();
  return (
    <section id="faq" className="lp-section">
      <div className="lp-container cn-faq">
        <header className="cn-head">
          <h2 className="cn-h2">{t('title')}</h2>
          <p>{t('sub')}</p>
          <a href={langHref('/docs', lang)} className="lp-btn lp-btn-outline"><Icon name="book" size={16} />{t('docs')}</a>
        </header>
        <div className="cn-faq-list">
          {Array.from({ length: COUNT }, (_, i) => i + 1).map((n) => (
            <details key={n}>
              <summary>{t('q' + n)}<Icon name="plus" size={18} /></summary>
              <p>{t('a' + n)}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
