// The keyboard given to an editor that has its file, and what was pressed and typed till then (keptKeys.js) done in it
// in its order: a place pressed is gone to, and what was typed after it written there as if pressed there, so that each
// engine does with it what it does with any — begins a cell, enters it, breaks a line. What was typed after a place that
// isn't to be found is given back, for the person to say where: never written where the one before it was, or where the
// editor opens. A shortcut pressed among it is done in its turn, once the editor's menus are there to answer it, and what
// is typed after one that opens a box goes in the box. A person who is writing in a field of the page's by now — the
// file's name at its head — keeps the keys there: the editor has them once they are done with it.
import { clipboardEvent } from "./clipboardEvent.js";
import { inPageField, KEPT, leftPageField, opensMs, pressKey, writeInBox } from "./pageField.js";
import { frame, seenWithin } from "./seenWithin.js";
import { writeInSheet } from "./sheetTakes.js";

/** How long an engine may take to have the keyboard. */
const takesMs = 2_000;
/** How many pictures an engine's canvas may have the keys for before its field does: it has none while its caret is out of sight, as after Select all. */
const onCanvasMost = 12;
/** The keys that only move: a presentation turns to another slide by them where nothing is written. */
const moves = /^(?:Arrow|Page|Home$|End$)/u;
/** The shortcuts that change nothing in a file: printing, finding, saving. */
const looks = /^[pfs]$/iu;
/** Gives the keyboard to one of the engine's, which leaves it to a field that is written in while it asks for it itself (the package's writing-kept.js). */
const focusOn = (one) => HTMLElement.prototype.focus.call(one, { preventScroll: true });

export async function onePlace(control, kind) {
  const { blocks = [], sheets = [] } = (await control.execute("document.inspect").catch(() => null)) ?? {};
  if (kind === "docx") return blocks.length === 1 && blocks[0].type === "paragraph" && !blocks[0].text;
  return kind === "xlsx" && sheets.length === 1 && !sheets[0].usedRange;
}

export async function editorTakes(control, canvas, kind, kept, show, windowOver = () => false, stands = async () => undefined, rests = async () => undefined) {
  /** Whether the keys are the page's now, a window's over it or a field's in it. */
  const away = () => windowOver() || inPageField(canvas);
  /** The unseen field the engine is written in through, beside its canvas, once it has the keyboard and takes words. */
  const field = async () => {
    let into = null, pictures = 0, given = false;
    await seenWithin(takesMs, () => {
      const on = document.activeElement;
      if (on instanceof HTMLInputElement && on.parentElement === canvas.parentElement) into = on;
      if (into || away()) return true;
      // From its canvas the engine goes to its field itself, once it has one: asked back to it, the two went to and fro.
      if (on === canvas) return ++pictures > onCanvasMost;
      // Straight to the engine's field, where it has one by now: from one field to another an input method goes on, and
      // through the canvas its first letter was written apart. It may not be seen yet, and takes no focus till it is.
      focusOn([...canvas.parentElement?.children ?? []].find((one) => one instanceof HTMLInputElement) ?? canvas);
      given = true;
      return false;
    }, frame);
    // It hears a key only from the picture on in which it has seen that it has them.
    if (given && into) (await frame(), await frame());
    return into;
  };
  /**
   * Finds a place with the keys still where they are kept: an engine pressed takes them at once, and one the person pressed
   * meanwhile was heard there before what they had pressed it for was picked, and before what they had typed.
   */
  const shown = async (place) => {
    if (away() || !document.activeElement?.matches(KEPT)) return show(place);
    const engine = [canvas, ...canvas.parentElement?.querySelectorAll(":scope > input") ?? []].map((one) => [one, Object.getOwnPropertyDescriptor(one, "focus")]);
    for (const [one] of engine) one.focus = () => undefined;
    try {
      return await show(place);
    } finally {
      for (const [one, own] of engine) own ? Object.defineProperty(one, "focus", own) : delete one.focus;
    }
  };
  // A presentation writes only in an object's text: pressed elsewhere, the keys do nothing there.
  const writes = async () => kind !== "pptx"
    || Boolean((await control.execute("document.inspect").catch(() => null))?.selection?.text);
  /** Gives the engine the keys, but where the page has them. */
  const take = async () => {
    if (away()) return;
    if (await writes()) await field();
    else if (!away()) focusOn(canvas);
  };
  /** Does a shortcut where the keys are; answers whether what is typed after it may be for a box it opens: the page's menus answered it. */
  const command = async (one) => {
    await stands();
    await take();
    let heard = false;
    const hears = () => (heard = true);
    canvas.addEventListener("keydown", hears, { once: true });
    // The engine hears a key told to it on its canvas alone, whichever of the two has the keyboard; and a cut (keptKeys.js),
    // where the browser tells of one, not of its keys: it puts what it cuts on the clipboard itself, as it is written.
    if (one.cut) canvas.dispatchEvent(clipboardEvent("cut"));
    else pressKey(away() ? document.activeElement ?? canvas : canvas, one);
    canvas.removeEventListener("keydown", hears);
    await control.pastes?.settled();
    // The engine hears it as it next draws, and what it is asked before that is done first.
    await frame();
    await frame();
    // The menus answer their own before the editor hears them, and what they open comes a while after.
    return !heard;
  };
  let there = true;
  // What is typed next goes to the box a shortcut opens, in its order: `toBox` says so to who keeps the keys, which are
  // heard in the box itself only once nothing before them waits (keptKeys.js).
  kept.toBox = false;
  const left = [];
  for (let given = false; !given || kept.length; given = true) {
    for (let one = kept.shift(); one !== undefined; one = kept.shift()) {
      if (typeof one !== "string" && "command" in one) {
        // Where the last press is isn't known here, nor what it picked: it would be done to something else.
        if (there || looks.test(one.command.key)) kept.toBox = await command(one.command);
        continue;
      }
      if (kept.toBox && (typeof one === "string" || !("place" in one)) && !away()) {
        // It waits among what is kept: what is typed on meanwhile, in the box itself too, comes after it.
        kept.unshift(one);
        kept.toBox = await seenWithin(opensMs, away, frame);
        one = kept.shift();
      }
      if (kept.toBox && (typeof one === "string" || !("place" in one))) {
        writeInBox(one);
        await frame();
        continue;
      }
      kept.toBox = false;
      // Written while the person is in a field of the page's, it would take the keys from under their hands: its place is known, and it waits.
      if (inPageField(canvas)) (await stands(), await leftPageField(canvas));
      if (typeof one !== "string" && "place" in one) {
        there = await shown(one.place);
        continue;
      }
      if (kind === "xlsx") {
        there = there && (await writeInSheet(control, one));
        if (!there) left.push(one);
        continue;
      }
      if (kind === "pptx" && there && typeof one !== "string" && moves.test(one.key) && !(await writes())) {
        await take();
        pressKey(canvas, one);
        await frame();
        continue;
      }
      const writing = there && (await writes()), into = writing ? await field() : null;
      // With no field, its caret out of sight, the engine still takes keys, and all but a sheet words by its command.
      const bare = writing && !into && !away() && document.activeElement === canvas && (typeof one !== "string" || kind !== "xlsx");
      // A key just told may have the engine kept from what comes till that is done (keys-held.js), and be shown its field
      // as it was: words put there meanwhile it would never be told of.
      await control.pastes?.settled();
      if (!into && !bare) {
        left.push(one);
        continue;
      }
      // Keys are heard by the canvas, whichever of the two has the keyboard; words by the field.
      if (typeof one !== "string") pressKey(canvas, one);
      // A presentation's field keeps what was written through it, and what it is given anew is taken to be in place of that.
      else if (kind === "pptx" || !into) {
        if (!(await control.execute("text.insert", { text: one }).then(() => true, () => false))) left.push(one);
      }
      else {
        // Put after what it was given before: the word processor takes what has changed in it, not all that is there.
        into.value += one;
        into.dispatchEvent(new InputEvent("input", { data: one, inputType: "insertText", bubbles: true }));
      }
      // Each in a picture of its own, as a person's keys come.
      await frame();
    }
    // Before the keys are let go of: one pressed between that and the menus' coming was the engine's own.
    await stands();
    // A letter begun where they are kept is made whole there, and what was written there comes with the keys.
    if (!kept.length) await rests();
    if (there && !kept.length) await take();
  }
  return { there, left };
}
