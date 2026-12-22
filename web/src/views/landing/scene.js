import { useEffect, useRef, useState } from 'react';

/*
 * The landing page's one scroll clock.
 *
 * A scene is an element and a rule for turning its place on the screen into a
 * number from 0 to 1. Every scene shares one listener and one animation frame:
 * all the positions are read first, then everything is written, so a page of
 * scenes costs one layout per frame. The number eases toward where the page is,
 * which is what makes a wheel's steps read as camera movement; the page itself
 * scrolls natively and nothing here moves it.
 *
 * With nothing scrolling and every scene settled, no frame is requested.
 */

const RULES = {
  // A tall section around a sticky stage: 0 as the stage sticks, 1 as it lets go.
  pin: (r, vh) => -r.top / Math.max(1, r.height - vh),
  // From entering at the bottom of the screen to leaving at the top.
  pass: (r, vh) => (vh - r.top) / (vh + r.height),
  // Crossing the band of the screen where a reader's eye is.
  line: (r, vh) => (vh * 0.8 - r.top) / (vh * 0.32),
  // The whole page. Not measured as an element: <html> is one screen tall here.
  page: (r, vh) => window.scrollY / Math.max(1, document.documentElement.scrollHeight - vh),
};

const SETTLED = 0.0004;
const scenes = new Set();
let frame = 0;
let last = 0;
let watcher = null;

const clamp = (v) => (v < 0 ? 0 : v > 1 ? 1 : v);

function wake() {
  if (!frame) frame = requestAnimationFrame(tick);
}

function tick(now) {
  frame = 0;
  const vh = window.innerHeight;
  for (const s of scenes) s.to = clamp(RULES[s.rule](s.el.getBoundingClientRect(), vh));
  // The same glide at 60 and 120 frames a second.
  const ease = 1 - Math.exp(-Math.min(64, now - last) / 85);
  last = now;
  let moving = false;
  for (const s of scenes) {
    if (s.at === s.to) continue;
    // A scene's first frame lands where the page already is: opening a link to
    // the middle of the page does not play everything above it.
    s.at = s.at < 0 || Math.abs(s.to - s.at) < SETTLED ? s.to : s.at + (s.to - s.at) * ease;
    if (s.at !== s.to) moving = true;
    s.write(s.at);
  }
  if (moving) wake();
}

function add(scene) {
  if (!scenes.size) {
    window.addEventListener('scroll', wake, { passive: true });
    window.addEventListener('resize', wake);
    // The live tables and the demo change the page's height without a scroll.
    const page = document.querySelector('.lp');
    if (page && typeof ResizeObserver !== 'undefined') {
      watcher = new ResizeObserver(wake);
      watcher.observe(page);
    }
  }
  scenes.add(scene);
  wake();
  return () => {
    scenes.delete(scene);
    if (scenes.size) return;
    window.removeEventListener('scroll', wake);
    window.removeEventListener('resize', wake);
    watcher?.disconnect();
    watcher = null;
    cancelAnimationFrame(frame);
    frame = 0;
  };
}

const setVar = (el) => (p) => el.style.setProperty('--p', p.toFixed(4));

/*
 * Ties an element to the clock. Without `write` the number lands in the
 * element's --p. When `on` is false the element keeps the --p its stylesheet
 * gives it, which is always the finished picture.
 */
export function useScene(rule, { on = true, write } = {}) {
  const ref = useRef(null);
  const fn = useRef(write);
  fn.current = write;
  useEffect(() => {
    const el = ref.current;
    if (!on || !el) return undefined;
    const stop = add({ el, rule, at: -1, to: 0, write: (p) => (fn.current || setVar(el))(p, el) });
    return () => { stop(); el.style.removeProperty('--p'); };
  }, [rule, on]);
  return ref;
}

/* The page as a whole: 0 at the top, 1 at the bottom. */
export function usePage(write) {
  const fn = useRef(write);
  fn.current = write;
  useEffect(() => add({ el: document.documentElement, rule: 'page', at: -1, to: 0, write: (p) => fn.current(p) }), []);
}

const STILL = '(prefers-reduced-motion: reduce)';

/* False for a reader who asked for less motion, and it follows the setting. */
export function useMotion() {
  const [motion, setMotion] = useState(() => !window.matchMedia(STILL).matches);
  useEffect(() => {
    const q = window.matchMedia(STILL);
    const onChange = () => setMotion(!q.matches);
    q.addEventListener('change', onChange);
    return () => q.removeEventListener('change', onChange);
  }, []);
  return motion;
}

export function useMedia(query) {
  const [hit, setHit] = useState(() => window.matchMedia(query).matches);
  useEffect(() => {
    const q = window.matchMedia(query);
    const onChange = () => setHit(q.matches);
    onChange();
    q.addEventListener('change', onChange);
    return () => q.removeEventListener('change', onChange);
  }, [query]);
  return hit;
}
