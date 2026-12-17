// Whether the page is being left: from the browser's "beforeunload" it cuts
// off what the page has out and refuses what the page asks for, until the
// next address shows (Safari and Firefox go on drawing this one till then).
// What failed so is no failure to show the reader: whoever meets it waits
// until the page proves to stay — shown again, pressed or typed in, its
// window in front again, or still here a while after (a link that only
// downloaded a file) —, and a page that goes takes the wait with it. The
// pages do the same (web/src/lib/pageLeaving.ts).
const STAYS_AFTER_MS = 10_000;

let hidden = false;
let asked: BeforeUnloadEvent | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;
let waiting: Array<() => void> = [];

function stays() {
  asked = null;
  clearTimeout(timer);
  const all = waiting;
  waiting = [];
  for (const go of all) go();
}

window.addEventListener("pagehide", () => { hidden = true; }, { capture: true });
window.addEventListener("pageshow", () => {
  hidden = false;
  stays();
});
window.addEventListener("beforeunload", (event) => {
  if (!event.isTrusted) return;
  asked = event;
  clearTimeout(timer);
  timer = setTimeout(() => { if (!hidden) stays(); }, STAYS_AFTER_MS);
}, { capture: true });
const used = (event: Event) => {
  if (event.isTrusted && asked && !hidden && (event.type !== "focus" || event.target === window)) stays();
};
for (const type of ["pointerdown", "keydown", "focus"]) window.addEventListener(type, used, { capture: true });

/** Whether the page is going; a "Leave site?" ask holds it. */
export function pageGoing(): boolean {
  if (hidden) return true;
  return asked !== null && !asked.defaultPrevented && !(typeof asked.returnValue === "string" && asked.returnValue !== "");
}

/** Settles once the page proves to stay; while it goes, never. */
export function whenPageStays(): Promise<void> {
  if (!pageGoing()) return Promise.resolve();
  return new Promise((go) => { waiting.push(go); });
}
