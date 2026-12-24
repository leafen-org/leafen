// Moving about the screen by the keys: into the box of the conversation a key
// led to; from one part of the screen to the next (F6: the rail, the list
// beside it, the conversation, the right pane); from day to day in a
// conversation; and along its tabs. useShortcuts.ts hears the keys and says
// which.
import { caretToEnd } from "./boxWords";
import { narrow } from "./phone";

const SECTIONS = [".m-rail", ".m-sidebar, .m-list-pane", ".m-view", ".m-thread"];
const CAN_FOCUS = 'button:not(:disabled), a[href], input:not(:disabled), textarea:not(:disabled), select, [contenteditable="true"], [tabindex]:not([tabindex="-1"])';
const shown = (element: Element) => element.getClientRects().length > 0 && getComputedStyle(element).visibility !== "hidden";

// The open conversation's own box, not a reply's on a page of threads; and the open thread's.
const BOX = ".m-view > .m-composer .m-editor", REPLY_BOX = ".m-thread .m-editor", SPLIT_BOX = ".m-split-pane .m-editor";

// The caret goes into the box's last line, never after it: a Korean, Chinese or Japanese word begun there is broken off
// after its first letter (하나 coming out as ㅎ나).
function intoBox(editor: HTMLElement) {
  editor.focus({ preventScroll: true });
  caretToEnd(editor);
}

/** Puts the focus in the box of the conversation being gone to — or, of a
 * thread opened from its message, in the reply's — once it is there: what comes on may be drawn a moment after the key. A screen that
 * takes the focus for a field of its own keeps it, and so does the reader
 * who goes on to something else. */
export function focusBox(where: "conversation" | "thread" | "split" = "conversation") {
  if (narrow()) return;
  const before = document.activeElement;
  const until = performance.now() + 1500;
  let put: HTMLElement | null = null;
  const look = () => {
    const now = document.activeElement;
    const free = !now || now === document.body || now === before || now === put;
    if (!free) return;
    const editor = document.querySelector<HTMLElement>(where === "thread" ? REPLY_BOX : where === "split" ? SPLIT_BOX : BOX);
    if (editor && now !== editor) intoBox((put = editor));
    if (performance.now() < until) requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}

/** Puts the focus on a message opened beside a list — in its conversation or its
 * thread —, or, of none, on what is beside it, once it is there; the reader who
 * goes on meanwhile keeps it. */
export function focusMessage(ts?: string) {
  const before = document.activeElement;
  const until = performance.now() + 3000;
  const look = () => {
    const now = document.activeElement;
    if (now && now !== document.body && now !== before) return;
    const to = ts ? [...document.querySelectorAll<HTMLElement>(`:is(.m-thread, .m-view) [role="listitem"][data-ts="${CSS.escape(ts)}"]`)].find(shown) : undefined;
    if (to) return to.focus({ preventScroll: true });
    if (performance.now() < until) requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}

// Where the focus was last in each part, to come back to.
const last = new Map<string, WeakRef<HTMLElement>>();

/** F6 and ⇧F6: the next part of the screen, or the one before. */
export function stepSection(by: number) {
  const parts = SECTIONS.map((name) => ({ name, at: [...document.querySelectorAll<HTMLElement>(name)].find(shown) })).filter((one) => one.at);
  if (parts.length === 0) return;
  const now = document.activeElement;
  const here = parts.findIndex((one) => one.at!.contains(now));
  if (here >= 0 && now instanceof HTMLElement) last.set(parts[here].name, new WeakRef(now));
  const next = parts[here < 0 ? (by > 0 ? 0 : parts.length - 1) : (here + by + parts.length) % parts.length];
  const kept = last.get(next.name)?.deref();
  const own = next.at!;
  const target = (kept?.isConnected && own.contains(kept) && shown(kept) ? kept : null)
    ?? own.querySelector<HTMLElement>('.m-editor, .m-rail-tab[aria-selected="true"], .m-row[aria-current="true"], [role="listitem"][tabindex="0"], [role="treeitem"][tabindex="0"]')
    ?? [...own.querySelectorAll<HTMLElement>(CAN_FOCUS)].find(shown);
  if (target?.matches(".m-editor")) intoBox(target);
  else target?.focus();
}

/** ⇧Page Up and ⇧Page Down: the day before in the conversation, or the one
 * after — past those read so far, the list's end, where more are read —, the
 * keys on its first message, or on the first in sight at the end. */
export function stepDay(by: number): boolean {
  const list = document.querySelector<HTMLElement>(".m-view .m-messages");
  if (!list) return false;
  const edge = list.getBoundingClientRect().top;
  const days = [...list.querySelectorAll<HTMLElement>(".m-day-rows:has(> .m-day)")].map((day) => ({ day, at: day.getBoundingClientRect().top - edge }));
  const next = by < 0 ? days.filter((one) => one.at < -4).at(-1) : days.find((one) => one.at > 12);
  if (next) next.day.scrollIntoView({ block: "start" });
  else list.scrollTop = by < 0 ? 0 : list.scrollHeight;
  const messages = [...(next?.day ?? list).querySelectorAll<HTMLElement>(".m-message")];
  (next ? messages[0] : messages.find((one) => one.getBoundingClientRect().top >= edge) ?? messages.at(-1))?.focus({ preventScroll: true });
  return true;
}

/** ↓ on the last of a list's messages goes into the box under it: for the list, after the message had the key. */
export function pastLast(event: { key: string; altKey: boolean; metaKey: boolean; ctrlKey: boolean; target: EventTarget; currentTarget: HTMLElement }) {
  const message = event.target;
  if (event.key !== "ArrowDown" || event.altKey || event.metaKey || event.ctrlKey || !(message instanceof HTMLElement) || !message.matches(".m-message")) return;
  if ([...event.currentTarget.querySelectorAll(".m-message")].at(-1) !== message) return;
  const editor = (message.closest(".m-thread") ?? message.closest(".m-view"))?.querySelector<HTMLElement>(message.closest(".m-thread") ? ".m-editor" : ":scope > .m-composer .m-editor");
  if (editor) intoBox(editor);
}

/** ⌃Page Down and ⌃Page Up: the conversation's next tab, or the one before. */
export function stepTab(by: number) {
  const tabs = [...document.querySelectorAll<HTMLElement>(".m-view .m-tabs [role='tab'][aria-selected]:not([aria-expanded])")].filter(shown);
  const at = tabs.findIndex((one) => one.getAttribute("aria-selected") === "true");
  if (tabs.length > 1) tabs[(Math.max(at, 0) + by + tabs.length) % tabs.length].click();
}
