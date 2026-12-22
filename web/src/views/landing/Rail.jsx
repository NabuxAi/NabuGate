import { useRef, useState } from 'react';
import { fmtInt, useT } from '../../i18n/index.jsx';
import { usePage } from './scene.js';

/*
 * The road down the page: a station for each part, a light that travels between
 * them, and how much of the way is behind you. On a wide screen it stands at
 * the edge and is also the page's table of contents; on a phone only the thin
 * line under the header is left (Landing's .cn-bar).
 */

const T = {
  fa: { label: 'بخش‌های صفحه', done: '{n}٪ از مسیر' },
  en: { label: 'Page sections', done: '{n}% of the way' },
  ar: { label: 'أقسام الصفحة', done: '{n}% من الطريق' },
};

export default function Rail({ stops }) {
  const t = useT(T);
  const [here, setHere] = useState(0);
  const [percent, setPercent] = useState(0);
  const light = useRef(null);
  const bar = useRef(null);

  usePage((p) => {
    // A station is reached when its section comes up to reading height.
    const eye = window.innerHeight * 0.45;
    const tops = stops.map(([id]) => document.getElementById(id)?.getBoundingClientRect().top ?? Infinity);
    let i = 0;
    while (i + 1 < tops.length && tops[i + 1] <= eye) i += 1;
    const span = i + 1 < tops.length ? tops[i + 1] - tops[i] : Infinity;
    const between = Math.min(1, Math.max(0, (eye - tops[i]) / span));
    light.current.style.setProperty('--at', ((i + between) / (stops.length - 1)).toFixed(4));
    bar.current.style.setProperty('--at', p.toFixed(4));
    setHere(i);
    setPercent(Math.round(p * 100));
  });

  return (
    <>
      <span className="cn-bar" ref={bar} aria-hidden="true" />
      <nav className="cn-rail" aria-label={t('label')}>
        <div className="cn-rail-line">
          <i ref={light} aria-hidden="true" />
          {stops.map(([id, name], i) => (
            <a key={id} href={'#' + id} className={i === here ? 'on' : ''} aria-current={i === here ? 'true' : undefined}><span>{name}</span></a>
          ))}
        </div>
        <small aria-hidden="true">{t('done', { n: fmtInt(percent) })}</small>
      </nav>
    </>
  );
}
