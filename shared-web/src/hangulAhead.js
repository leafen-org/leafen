// What was pressed and typed over a Hangul file's pages while its studio came (keptKeys.js), given to the studio once it
// has the file. The pages stand where the studio draws them (hangulPlace.ts), so a place pressed is pressed again in the
// studio, scrolled as they were, where the same page stands there; where none does nothing is written, and what was
// typed there is given back. A shortcut pressed among it is done in its turn: the studio's own in it, and the page's by its
// menus, which the studio tells of it.
import { frame as picture, seenWithin } from "./seenWithin.js";
import { untold } from "./keptKeys.js";
import { pickedEnds, pickNow } from "./pickedEnds.js";
import { inPageField, leftPageField, opensMs, pressKey, writeInBox } from "./pageField.js";

/** The shortcuts that change nothing in a file: printing, finding, saving. */
const looks = /^[pfs]$/iu;
/** The pages being pressed now: where that is, is told as the press ends. */
const pressedNow = new WeakSet();

export function watchPages(root, press) {
  const stop = new AbortController(), at = { capture: true, signal: stop.signal };
  let before = pickNow();
  root.addEventListener("pointerdown", (event) => event.isTrusted && event.button === 0 && (pressedNow.add(root), (before = pickNow())), at);
  for (const kind of ["pointerup", "pointercancel"]) addEventListener(kind, () => void setTimeout(() => pressedNow.delete(root)), at);
  root.addEventListener("pointerup", (event) => {
    if (!event.isTrusted || event.button !== 0 || !(event.target instanceof Element)) return;
    const picked = before.still() ? null : pickedEnds(root), pageOf = (on) => (on instanceof Element ? on : on?.parentElement)?.closest(".hwp-page") ?? null;
    const page = pageOf(picked?.first ?? event.target), box = page?.getBoundingClientRect();
    const within = ({ x, y }) => ({ x: (x - box.left) / box.width, y: (y - box.top) / box.height });
    if (!page || !box) return press(untold);
    if (!picked) return press({ page, ...within({ x: event.clientX, y: event.clientY }) });
    // Picked from one page to another they aren't pressed in the studio, and nothing is done to them.
    press({ page: pageOf(picked.last) === page ? page : null, ...within(picked.from), to: within(picked.to), words: picked.words, picks: true });
  }, at);
  return () => (stop.abort(), void pressedNow.delete(root));
}

export async function blankHangul(studio) {
  if ((await studio.pageCount().catch(() => 0)) !== 1) return false;
  return !/<(?:text|image|path|line|poly\w+|ellipse|circle|use)\b/u.test(await studio.getPageSvg(0).catch(() => "<text"));
}

/** How long the studio may take to find the place and write there: it says so either way, and one that doesn't has gone. */
const writesMs = 10_000;
/** How long its frame may take to have the keyboard. */
const focusesMs = 1_000;

export function studioTakes(frame, root, onePlace, stands = async () => undefined) {
  /** `more`, something was typed after a shortcut; `pages` is told that the shortcut is one of the page's. */
  const write = async (at, words, more = false, pages = () => undefined) => {
    let written = null;
    const heard = ({ source, data }) => {
      if (source !== frame.contentWindow) return;
      if (data?.leafenStudio === "written") written = Boolean(data.done);
      else if (data?.leafenStudio === "key") pages();
    };
    addEventListener("message", heard);
    frame.contentWindow?.postMessage({ leafenStudio: "write", at, kept: words, more, scroll: { left: root.scrollLeft, top: root.scrollTop } }, "*");
    await seenWithin(writesMs, () => written !== null, picture);
    removeEventListener("message", heard);
    return written === true;
  };
  /** The place as it stands now, in the studio's frame, which stands where the pages do. */
  const standing = ({ page, x, y, to, words }) => {
    const box = page.getBoundingClientRect(), on = root.getBoundingClientRect();
    const [left, top] = [box.x - on.x, box.y - on.y], at = (place) => ({ x: left + place.x * box.width, y: top + place.y * box.height });
    return { ...at({ x, y }), ...(to ? { to: at(to), words } : {}), page: { x: left, y: top, width: box.width, height: box.height } };
  };
  return async (kept, rests = async () => undefined) => {
    let there = true;
    // What is typed next goes to the box a shortcut opens, in its order (keptKeys.js).
    kept.toBox = false;
    const left = [];
    /** Does a shortcut; answers whether what is typed after it may be for a box it opens of the page's. */
    const command = async (one) => {
      // The page's menus tell the studio which shortcuts are theirs.
      await stands();
      let pages = inPageField(frame);
      if (pages) pressKey(document.activeElement, one.command);
      else {
        // A box it opens has the keys only in a frame that has them, and is seen.
        frame.parentElement?.style.setProperty("visibility", "visible");
        frame.focus({ preventScroll: true });
        await write(null, [one], kept.length > 0, () => (pages = true));
      }
      return pages;
    };
    /** Writes what is kept, each word at the place pressed before it; with nothing kept, has the studio's own field take the keys. */
    const put = async () => {
      do {
        if (typeof kept[0] === "object" && "command" in kept[0]) {
          const one = kept.shift();
          // What is cut (keptKeys.js) is on the clipboard already, where a script in the studio's frame couldn't put it.
          if (one.command.cut) {
            if (there) await write(null, [{ key: "Delete", shiftKey: false }]);
            continue;
          }
          // Where the last press is isn't known here, nor what it picked: it would be done to something else.
          if (there || looks.test(one.command.key)) kept.toBox = await command(one);
          continue;
        }
        const box = () => inPageField(frame);
        if (kept.toBox && !(typeof kept[0] === "object" && "place" in kept[0]) && (box() || (kept.length && (await seenWithin(opensMs, box, picture))))) {
          if (kept.length) writeInBox(kept.shift());
          await picture();
          continue;
        }
        kept.toBox = false;
        // The studio takes the keys as it writes: from a person writing in a field of the page's, it waits for them to leave it.
        if (inPageField(frame)) (await stands(), await leftPageField(frame));
        const pressed = typeof kept[0] === "object" && "place" in kept[0] ? kept.shift() : null;
        const next = kept.findIndex((one) => typeof one === "object" && ("place" in one || "command" in one));
        const words = kept.splice(0, next < 0 ? kept.length : next);
        const place = pressed?.place;
        if (place && "untold" in place) there = (await onePlace()) && (await write(null, words));
        else if (pressed) there = Boolean(place?.page?.isConnected) && (await write(standing(place), words));
        else if (there) there = (await write(null, words)) || !words.length;
        if (!there) left.push(...words);
      } while (kept.length);
    };
    // A press under way ends first, over the pages it began on, which tell its place.
    while (pressedNow.has(root)) await picture();
    if (kept.length || !inPageField(frame)) await put();
    // Let be seen first: a frame that isn't takes no focus, and a key pressed before it has it went nowhere.
    if (there) frame.parentElement?.style.setProperty("visibility", "visible");
    // It has the keys only a moment after it is given them, and one pressed in between comes to the page still, at the
    // frame, and a press to its pages: those are kept too, and written, till the studio has answered with no more come.
    for (const end = performance.now() + focusesMs; there && (kept.length || !inPageField(frame)); ) {
      // A letter begun where the keys are kept is made whole there first.
      if (document.activeElement !== frame && !kept.length) await rests();
      if (document.activeElement !== frame) frame.focus({ preventScroll: true });
      const given = document.activeElement === frame;
      while (pressedNow.has(root)) await picture();
      await put();
      if ((given && !kept.length) || performance.now() > end) break;
    }
    // Before the keys are let go of: the menus' shortcuts are answered from the first key on.
    await stands();
    return { there, left };
  };
}
