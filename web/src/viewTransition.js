/*
 * The console moves between its views without loading a page (pushState in
 * nav.js, popstate in App.jsx), so the browser's crossfade between pages never
 * runs there. This asks for the same one within the page: the browser keeps a
 * picture of the old view, the update swaps the view in, and the two crossfade
 * with the timing index.html sets for both kinds (`data-instant-pages`).
 *
 * The update runs as it always did when the browser has no View Transitions or
 * the reader asked for less motion. update must change the DOM before it
 * returns (flushSync for a React state change), or the browser pictures the
 * old view twice.
 */
export function viewTransition(update) {
  const reduce = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  if (reduce || typeof document === 'undefined' || typeof document.startViewTransition !== 'function') {
    update();
    return;
  }
  // Back/Forward pressed again inside the crossfade skips this one, and the
  // browser rejects its `ready` for that: expected, not an error to report.
  document.startViewTransition(update).ready.catch(() => {});
}
