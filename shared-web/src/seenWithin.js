// How long an engine is waited for, counted as the person sees the page. An engine takes what it is given at its next
// picture, and a page out of sight has none: waited for by the clock, what was typed there was taken for not written,
// and written a second time once it was. What a busy or a sleeping computer held the page back for counts little either.

/** The most one look at whether it is there counts for, however long till the next. */
const lookMs = 250;

/** Whether `there` comes true before the page was seen for `ms`, looked at after each `next`. */
export async function seenWithin(ms, there, next) {
  let seen = 0;
  for (let last = performance.now(); ; ) {
    if (await there()) return true;
    if (seen > ms) return false;
    await next();
    const now = performance.now();
    if (document.visibilityState === "visible") seen += Math.min(now - last, lookMs);
    last = now;
  }
}

/** Till the next picture is drawn, or about as long where the page isn't seen. */
export const frame = () => new Promise((done) => {
  const timer = setTimeout(done, 100);
  requestAnimationFrame(() => (clearTimeout(timer), done()));
});
