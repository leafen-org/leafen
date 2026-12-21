// What was pressed and typed over a Hangul file's pages while its studio came (keptKeys.ts), given to the studio once it
// has the file. The pages stand where the studio draws them (hangulPlace.ts), so a place pressed is pressed again in the
// studio, scrolled as they were, where the same page stands there; where none does nothing is written.
import type { Kept, Taken } from "./keptKeys";

type Pressed = { page: HTMLElement; x: number; y: number };

/** Tells `press` each place pressed on a page drawn in `root`: the page, and how far across and down it in its own size; null beside them. */
export function watchPages(root: HTMLElement, press: (place: object | null) => void): () => void {
  const stop = new AbortController();
  root.addEventListener("pointerup", (event) => {
    if (!event.isTrusted || event.button !== 0 || !(event.target instanceof Element)) return;
    const page = event.target.closest<HTMLElement>(".hwp-page");
    const box = page?.getBoundingClientRect();
    press(page && box ? ({ page, x: (event.clientX - box.left) / box.width, y: (event.clientY - box.top) / box.height } satisfies Pressed) : null);
  }, { capture: true, signal: stop.signal });
  return () => stop.abort();
}

/** How long the studio may take to find the place and write there. */
const writesMs = 5_000;
/** How long its frame may take to have the keyboard. */
const focusesMs = 1_000;

/** Gives the studio the keyboard, and writes in it what was kept, each word at the place pressed before it. */
export function studioTakes(frame: HTMLIFrameElement, root: HTMLElement): (kept: Kept[]) => Promise<Taken> {
  const write = (at: object | null, words: Kept[]) => new Promise<boolean>((done) => {
    const ended = (written: boolean) => {
      window.clearTimeout(timer);
      window.removeEventListener("message", heard);
      done(written);
    };
    const heard = (event: MessageEvent) => {
      const said = event.data as { leafenStudio?: string; done?: boolean } | null;
      if (event.source === frame.contentWindow && said?.leafenStudio === "written") ended(Boolean(said.done));
    };
    const timer = window.setTimeout(ended, writesMs, false);
    window.addEventListener("message", heard);
    frame.contentWindow?.postMessage({ leafenStudio: "write", at, kept: words, scroll: { left: root.scrollLeft, top: root.scrollTop } }, "*");
  });
  /** The place as it stands now, in the studio's frame, which stands where the pages do. */
  const standing = ({ page, x, y }: Pressed) => {
    const box = page.getBoundingClientRect(), on = root.getBoundingClientRect();
    const [left, top] = [box.x - on.x, box.y - on.y];
    return { x: left + x * box.width, y: top + y * box.height, page: { x: left, y: top, width: box.width, height: box.height } };
  };
  return async (kept) => {
    let there = true;
    let dropped = false;
    do {
      const pressed = typeof kept[0] === "object" && "place" in kept[0] ? (kept.shift() as { place: Pressed | null }) : null;
      const next = kept.findIndex((one) => typeof one === "object" && "place" in one);
      const words = kept.splice(0, next < 0 ? kept.length : next);
      if (pressed) there = Boolean(pressed.place?.page.isConnected) && (await write(standing(pressed.place!), words));
      else if (there) there = await write(null, words);
      dropped ||= !there && words.length > 0;
    } while (kept.length);
    // Let be seen first: a frame that isn't takes no focus, and a key pressed before it has it went nowhere.
    if (there) frame.parentElement?.style.setProperty("visibility", "visible");
    // It has the keys only a moment after it is given them, and one pressed in between comes to the page still, at the
    // frame: that is kept too, and written, till the studio has answered with no more come.
    for (const end = performance.now() + focusesMs; there; ) {
      const words = kept.splice(0).filter((one) => typeof one === "string" || "key" in one);
      if (document.activeElement !== frame) frame.focus({ preventScroll: true });
      const given = document.activeElement === frame;
      await write(null, words);
      if ((given && !kept.length) || performance.now() > end) break;
    }
    return { there, dropped };
  };
}
