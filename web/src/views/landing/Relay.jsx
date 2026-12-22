import { useCallback, useEffect, useRef } from 'react';
import { useI18n, useT } from '../../i18n/index.jsx';
import { useMedia, useScene } from './scene.js';

/*
 * Fallback, shown happening: scrolling carries one request to a gate that is
 * shut, over it to the next one, and the answer back. The three sentences are
 * always on the page; the scroll only decides which one is being acted out.
 */

const T = {
  fa: {
    title: 'یک مسیر بسته شد؟ درخواست شما از مسیر بعدی می‌رود',
    s1: 'درخواست با یک نام وارد می‌شود، مثلاً nabu-smart. پشت این نام چند ارائه‌دهنده ایستاده‌اند.',
    s2: 'اولی قطع است یا به محدودیت نرخ خورده؟ نبوگیت همان لحظه سراغ بعدی می‌رود.',
    s3: 'اولین مسیر سالم جواب می‌دهد. تلاش‌های ناموفق هزینه‌ای ندارند و لازم نیست چیزی در کد شما عوض شود.',
    app: 'برنامهٔ شما',
    picture: 'مسیر یک درخواست: دروازهٔ اول خطای ۴۲۹ می‌دهد، دروازهٔ دوم جواب می‌دهد و پاسخ به برنامهٔ شما برمی‌گردد.',
  },
  en: {
    title: 'One route closed? Your request takes the next one',
    s1: 'A request arrives under one name, such as nabu-smart. Several providers stand behind that name.',
    s2: 'The first is down or rate limited? NabuGate moves to the next one right away.',
    s3: 'The first healthy route answers. Failed attempts cost nothing, and nothing changes in your code.',
    app: 'Your app',
    picture: 'The route of one request: the first gate returns 429, the second one answers, and the response returns to your app.',
  },
  ar: {
    title: 'أُغلق أحد المسارات؟ طلبك يسلك المسار التالي',
    s1: 'يصل الطلب باسم واحد مثل nabu-smart، وخلف هذا الاسم عدة مزوّدين.',
    s2: 'الأول متوقف أو بلغ حدّ المعدّل؟ ينتقل نابوغيت فورًا إلى التالي.',
    s3: 'يجيب أول مسار سليم. المحاولات الفاشلة لا تكلّف شيئًا، ولا يتغير شيء في شيفرتك.',
    app: 'تطبيقك',
    picture: 'مسار طلب واحد: البوابة الأولى تعيد الخطأ 429، والثانية تجيب، ثم يعود الرد إلى تطبيقك.',
  },
};

const WIDE = { w: 1000, h: 440, start: 70, gates: [330, 610, 880], r: 82, spring: 210, base: 350 };
const NARROW = { w: 600, h: 400, start: 46, gates: [196, 384, 536], r: 56, spring: 200, base: 310 };

const part = (p, a, b) => Math.min(1, Math.max(0, (p - a) / (b - a)));
const glide = (v) => v * v * (3 - 2 * v);

export default function Relay({ motion }) {
  const t = useT(T);
  const { isRTL } = useI18n();
  const g = useMedia('(max-width: 720px)') ? NARROW : WIDE;
  // The picture runs in reading order, so it is mirrored in place: only the
  // coordinates flip, never the lettering.
  const x = (v) => (isRTL ? g.w - v : v);
  const door = (i, r) => {
    const c = x(g.gates[i]);
    return `M${c - r} ${g.base}V${g.spring}A${r} ${r} 0 0 1 ${c + r} ${g.spring}V${g.base}`;
  };
  const road = g.base - 48;
  const back = g.base + 44;
  const stop = g.gates[0] - g.r - 14;
  const over = g.spring - g.r - 46;
  const [one, two] = g.gates;
  const going = `M${x(g.start)} ${road}H${x(stop)}C${x(stop - 46)} ${road} ${x(one - g.r - 20)} ${over} ${x(one)} ${over}S${x(two - g.r - 34)} ${road} ${x(two)} ${road}`;
  const coming = `M${x(two)} ${back}H${x(g.start)}`;

  const path = useRef(null);
  const answer = useRef(null);
  const ball = useRef(null);
  const reply = useRef(null);

  const seen = useRef(motion ? 0 : 1);
  const act = useCallback((p, el) => {
    seen.current = p;
    const out = path.current;
    const total = out.getTotalLength();
    const first = stop - g.start;
    const at = p < 0.42
      ? first * glide(part(p, 0.04, 0.3))
      : first + (total - first) * glide(part(p, 0.42, 0.68));
    const pt = out.getPointAtLength(at);
    ball.current.setAttribute('transform', `translate(${pt.x} ${pt.y})`);
    out.style.strokeDasharray = `${at} ${total}`;
    const home = glide(part(p, 0.74, 0.96));
    const len = answer.current.getTotalLength();
    const b = answer.current.getPointAtLength(len * home);
    reply.current.setAttribute('transform', `translate(${b.x} ${b.y})`);
    reply.current.style.opacity = home > 0 ? 1 : 0;
    answer.current.style.strokeDasharray = `${len * home} ${len}`;
    el.dataset.step = p < 0.3 ? '1' : p < 0.66 ? '2' : '3';
  }, [g, stop]);

  const ref = useScene('pin', { on: motion, write: act });
  // Another width or direction redraws the paths; put the actors back on them.
  // With motion off this is the only call, and it draws the finished picture.
  useEffect(() => { act(motion ? seen.current : 1, ref.current); }, [act, motion, isRTL, ref]);

  return (
    <section id="fallback" className="cn-relay" ref={ref}>
      <div className="cn-relay-stage">
        <div className="lp-container cn-relay-in">
          <h2 className="cn-h2">{t('title')}</h2>
          <svg className="cn-relay-art" viewBox={`0 0 ${g.w} ${g.h}`} role="img" aria-label={t('picture')}>
            <line className="ground" x1="0" x2={g.w} y1={g.base} y2={g.base} />
            {g.gates.map((c, i) => (
              <g key={c} className={'door door-' + (i + 1)}>
                <path className="fill" d={door(i, g.r)} />
                <path d={door(i, g.r)} />
                <path d={door(i, g.r - 13)} />
                <path d={door(i, g.r - 26)} />
              </g>
            ))}
            <g className="bars">
              {[-1, 0, 1].map((k) => <line key={k} x1={x(one) + k * (g.r / 3)} x2={x(one) + k * (g.r / 3)} y1={g.spring - 22} y2={g.base} />)}
            </g>
            <path className="trail" d={going} />
            <path className="gone" ref={path} d={going} />
            <path className="trail" d={coming} />
            <path className="gone back" ref={answer} d={coming} />
            <text className="code no" x={x(one)} y={g.spring - g.r - 16}>429</text>
            <text className="code yes" x={x(two)} y={g.spring - g.r - 16}>200</text>
            <text className="who" x={x(g.start - 24)} y={back + 34}>{t('app')}</text>
            <circle className="home" cx={x(g.start)} cy={road} r="9" />
            <g ref={reply} className="reply"><circle r="8" /></g>
            <g ref={ball} className="ball"><circle className="halo" r="26" /><circle r="10" /></g>
          </svg>
          <ol className="cn-beats">
            <li>{t('s1')}</li>
            <li>{t('s2')}</li>
            <li>{t('s3')}</li>
          </ol>
        </div>
      </div>
    </section>
  );
}
