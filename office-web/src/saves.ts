// What an editor still has to put in the drive, the one way both editors
// (Word, Excel, PowerPoint and Hangul) keep count of it and save it: by itself,
// once the person pauses, and at once when they press Save. A change made while
// a save is on its way stays unsaved when that save is done, and a save that
// fails leaves its changes unsaved and is tried again, what is changed
// meanwhile kept on this device at each pause (leftSaves.ts). The drive keeps
// the automatic saves of a stretch of work as one version of the file, and each
// one pressed as its own (internal/drive/v3/editor.go saveFromEditor).

import type { Leaving } from "./AccountMenu";
import { endLetter, letterInDocument } from "./composing";
import type { Along } from "./enteredCells";
import { t } from "./i18n";
import { keeps, keptHere } from "./leftSaves";
import { pressed } from "./menus/keys";
import { tellUnsaved } from "./unsaved";
import { losesTab } from "@leafen/shared-web/tabRest";
import { signInEnded } from "@leafen/shared-web/commonSignIn";

/** "saving" from the first change on; "unsaved" only where the person kept the changes back. */
export type SaveState = "saved" | "saving" | "unsaved" | "failed";

export type Saves = {
  /** The file changed in the editor since the last save was handed over. */
  changed: () => void;
  /** The person is at it: a save by itself waits for a pause. */
  touched: () => void;
  /**
   * What kept a save by itself back is over — a cell being typed in was entered: one that is due is made now, in the
   * moment before the next key, not at that key, when the next cell has begun under the person's hands.
   */
  free: () => void;
  /**
   * Takes a save the editor hands over: `put` writes it to the drive, after
   * those before it, told whether the editor saves by itself, and answers
   * whether it did — false keeps the changes back, as the person chose,
   * until they press Save. Between two tries of one that failed it is told
   * to keep them on this device alone (`here`). `what` is what it saves,
   * where the editor has that as it hands the save over.
   */
  handed: (put: (byItself: boolean, here: boolean) => Promise<boolean>, what?: Uint8Array) => Promise<void>;
  /**
   * What the newest save handed over with what it saves has, where the drive hasn't said it has it — on its way, waiting
   * its turn, refused, kept back or on this device alone —; null for none.
   */
  unsaved: () => Uint8Array | null;
  now: () => SaveState;
  /** Has the editor hand over what is unsaved as it is now, and waits for that alone: the drive has it after. */
  takeNow: () => Promise<void>;
  /**
   * Saves what is unsaved and waits for it, a save the drive doesn't answer only a while (answerMost): whether the
   * drive has it all now. The person may be writing on meanwhile.
   */
  settle: () => Promise<boolean>;
  /**
   * The same as they leave the file, or press what is made of it as it is: the letter still being put together is ended
   * first, and in it. Never where they write on, whose letter it would break in two.
   */
  finish: () => Promise<boolean>;
  /** Saves nothing by itself any more. */
  stop: () => void;
};

const pause = (ms: number) => new Promise((resolve) => window.setTimeout(resolve, ms));

/** How long an editor asked to save may take to hand its save over. */
const handOver = 60_000;
/**
 * How long the person pauses before the editor saves by itself, and the
 * longest it waits for a pause; a file that takes long to save waits by how
 * long its last save took, so saving is never most of what the page does.
 */
const quietFor = 2_000;
const quietBySave = 2;
const mostFor = 20_000;
const mostBySave = 8;
/** After a save that failed, the next by itself: longer each time, up to a minute. */
const retryFirst = 5_000;
const retryMost = 60_000;
/** How long the Leafen app closing the page is kept waiting for the drive: what it hasn't by then is on this device. */
const closingMost = 12_000;
/**
 * How long whoever waits on what is unsaved (settle) waits for the drive to answer a save on its way, the longer for a
 * file whose last save took long: one the network or the drive leaves unanswered would hold them for good — the page
 * as access to the file is lost, signing out, a version restored. Past it they are told the drive hasn't it yet; the
 * save goes on, and is tried again where it fails.
 */
const answerMost = 12_000;
const answerBySave = 4;

/**
 * `ask` asks the editor for its save, told whether it saves by itself, and answers false where the editor won't save
 * by itself now — a cell under the person's hands, which `may` hadn't heard of yet; `show` is told each state it comes
 * to; `may` says whether the editor may save by itself now — not while a cell is being typed in or a letter put
 * together, which saving would end; `along` is told as each save is handed over, and once the drive has it. A state
 * of "failed" comes with what the save failed by (saveFailure.ts). `unsent` where the file opened with what a page of it
 * left on this device (leftSaves.ts): it is said to be on its way from the first, as it goes once the editor has it.
 */
export function keepSaves(ask: (byItself: boolean) => Promise<unknown>, show: (state: SaveState, why?: unknown) => void, may: () => boolean = () => true, along?: Along,
  unsent = false): Saves {
  const self = {};
  const shown = (state: SaveState) => {
    tellUnsaved(self, state !== "saved" && !stopped);
    show(state, state === "failed" ? why : undefined);
  };
  let pending = false;
  let last: "done" | "kept back" | "failed" = "done";
  let failures = 0;
  let why: unknown;
  // When one that failed is tried again, and whether anything was changed since the last was handed over.
  let again = 0;
  let fresh = false;
  let running = 0;
  let taken = 0;
  let asking = false;
  // Asked for and not handed over in time: come late, it is still the editor's own.
  let owed = false;
  let newest: Uint8Array | null = null;
  let line = Promise.resolve();
  let timer = 0;
  let stopped = false;
  let lastTouch = 0;
  let firstChange = 0;
  let took = 0;
  const now = (): SaveState => {
    if (running) return "saving";
    if (last === "failed") return "failed";
    if (!pending) return "saved";
    return last === "kept back" ? "unsaved" : "saving";
  };
  const byItself = async () => {
    if (stopped || running || asking || !pending || last === "kept back") return;
    window.clearTimeout(timer);
    if (!may()) {
      timer = window.setTimeout(byItself, 500);
      return;
    }
    const before = taken;
    asking = true;
    if ((await ask(true).catch(() => undefined)) === false) {
      asking = false;
      timer = window.setTimeout(byItself, 500);
      return;
    }
    // The engines hand a save over after their command has answered; one
    // busy with a window of its own hands none, and is asked again.
    for (let waited = 0; waited < handOver && taken === before && !stopped; waited += 100) await pause(100);
    if (taken !== before) return;
    asking = false;
    owed = true;
    plan();
  };
  const plan = () => {
    window.clearTimeout(timer);
    if (stopped || running || asking || !pending || last === "kept back") return;
    const paused = Math.min(lastTouch + Math.max(quietFor, took * quietBySave), firstChange + Math.max(mostFor, took * mostBySave));
    const at = last !== "failed" ? paused : fresh ? Math.min(again, paused) : again;
    timer = window.setTimeout(byItself, Math.max(0, at - Date.now()));
  };
  const touched = () => {
    lastTouch = Date.now();
    if (pending && (last === "done" || fresh)) plan();
  };
  const free = () => {
    if (pending && last === "done") plan();
  };
  const changed = () => {
    lastTouch = Date.now();
    if (!fresh) firstChange = lastTouch;
    const heard = pending && (fresh || last !== "failed");
    fresh = true;
    if (heard) return;
    pending = true;
    shown(now());
    plan();
  };
  const handed: Saves["handed"] = (put, what) => {
    if (what) newest = what;
    const itself = asking || owed;
    const here = itself && last === "failed" && Date.now() < again;
    const mark = along?.handed() ?? 0;
    asking = owed = false;
    taken++;
    running++;
    pending = fresh = false;
    window.clearTimeout(timer);
    shown(now());
    line = line.then(async () => {
      const began = Date.now();
      const before = keeps();
      try {
        const done = await put(itself, here);
        if (!here) {
          last = done ? "done" : "kept back";
          failures = 0;
        }
      } catch (error) {
        last = "failed";
        why = error;
        again = Date.now() + Math.min(retryMost, retryFirst * 2 ** failures++);
      }
      took = Date.now() - began;
      // Kept whole on this device till the drive has it, it is as good as saved for what was kept of it apart.
      if (last === "done" || keeps() > before) along?.saved(mark);
      if (last === "done" && !here && what && newest === what) newest = null;
      running--;
      if (last !== "done") pending = true;
      else if (pending) firstChange = Math.max(firstChange, began);
      shown(now());
      plan();
    });
    return line;
  };
  const takeNow = async () => {
    again = 0;
    if (!pending) return;
    const before = taken;
    if (!asking) {
      asking = true;
      await ask(false).catch(() => undefined);
    }
    for (let waited = 0; waited < handOver && taken === before; waited += 50) await pause(50);
    if (taken !== before) return;
    asking = false;
    owed = true;
  };
  const settle = async () => {
    again = 0;
    while (running || pending) {
      if (!running) {
        const before = taken;
        asking = true;
        await ask(false).catch(() => undefined);
        for (let waited = 0; waited < handOver && taken === before; waited += 100) await pause(100);
        if (taken === before) {
          asking = false;
          owed = true;
          return false;
        }
      }
      const answered = await Promise.race([line.then(() => true), pause(Math.max(answerMost, took * answerBySave)).then(() => false)]);
      // Never past a save that failed, wasn't wanted or isn't answered; again for what was changed meanwhile.
      if (!answered || last !== "done") return false;
    }
    return true;
  };
  const finish = async () => {
    if (await endLetter()) changed();
    return settle();
  };
  // The network back, a save that failed is tried at once; the page left for
  // another, what is unsaved is saved without waiting for a pause.
  const online = () => {
    again = 0;
    if (last === "failed" && !running) void byItself();
  };
  const hidden = () => {
    if (document.visibilityState === "hidden" && (last === "done" || fresh)) void byItself();
  };
  // Closing the page over changes the drive hasn't is asked about by the browser.
  let goes = false;
  const leaving = (event: BeforeUnloadEvent) => {
    if (goes || (now() === "saved" && !letterInDocument())) return;
    // Gone to sign in anew, what this device keeps goes to the drive once its person is back (leftSaves.ts).
    if (signInEnded() && last !== "kept back" && keptHere() && !letterInDocument()) return;
    event.preventDefault();
  };
  // The Leafen app closing the page — it ends, or loads the page again — waits while the page asks it to (a
  // cancelable event, as the pages answer it): what the drive hasn't is saved first, then the page goes where
  // the app would have taken it. Left at once, the last changes went with the page. What the drive doesn't take goes
  // from this device the next time (leftSaves.ts); only what isn't there either is asked about.
  const appCloses = (event: Event) => {
    if (!event.cancelable || event.defaultPrevented || (now() === "saved" && !letterInDocument())) return;
    event.preventDefault();
    const how = event instanceof CustomEvent ? (event.detail as unknown) : null, reload = how === "reload";
    // A tab of the app's window was asked about before it closed, or the app ended (losesTab below).
    const asked = how === "tab-closes" || how === "tab-stays";
    // One that failed on the way had what was changed before it: what was since is handed over too.
    const all = finish().then((saved) => saved || !fresh || settle()).catch(() => false);
    void Promise.race([all, pause(closingMost)]).then((saved) => {
      if (!saved && !asked && (last === "kept back" || !keptHere()) && !window.confirm(t("save.leaveWithout"))) return;
      goes = true;
      if (reload) window.location.reload();
      else window.location.replace("about:blank");
    });
  };
  window.addEventListener("online", online);
  document.addEventListener("visibilitychange", hidden);
  window.addEventListener("beforeunload", leaving);
  window.addEventListener("leafen:app-closes-page", appCloses);
  // On its way to the drive it is waited for a moment; what the drive didn't take and this device hasn't is lost.
  const known = losesTab(() => {
    if (now() === "saved" || (last !== "kept back" && keptHere())) return false;
    if (running || last === "done") {
      if (!running) void byItself();
      return "soon";
    }
    return true;
  });
  const stop = () => {
    known();
    stopped = true;
    tellUnsaved(self, false);
    window.clearTimeout(timer);
    window.removeEventListener("online", online);
    document.removeEventListener("visibilitychange", hidden);
    window.removeEventListener("beforeunload", leaving);
    window.removeEventListener("leafen:app-closes-page", appCloses);
  };
  if (unsent) show("saving");
  return { changed, touched, free, handed, unsaved: () => newest, now, takeNow, settle, finish, stop };
}

/**
 * What an editor that hands its saves over with what they save leaves by (AccountMenu.tsx): what is unsaved, as `kept`
 * has it for a copy — what was changed and not handed over yet, behind a save the drive doesn't answer, handed over first.
 */
export function leavingBy(saves: Saves, letGo: () => Promise<void>, kept: (unsaved: Uint8Array) => Promise<{ bytes: Uint8Array; name: string }>): Leaving {
  const unsaved = async () => {
    await saves.takeNow();
    const handed = saves.unsaved();
    return handed && kept(handed);
  };
  return { settle: saves.settle, finish: saves.finish, letGo, unsaved };
}

/** Tells of the person's presses and typing anywhere on the page, and of letters being put together (Korean, Japanese, Chinese); answers how to stop. */
export function watchHands(touched: () => void, composing: (now: boolean) => void): () => void {
  const composes = (event: Event) => {
    composing(event.type !== "compositionend");
    touched();
  };
  const hands = ["keydown", "pointerdown", "input"];
  const letters = ["compositionstart", "compositionend"];
  for (const kind of hands) window.addEventListener(kind, touched, true);
  for (const kind of letters) window.addEventListener(kind, composes, true);
  return () => {
    for (const kind of hands) window.removeEventListener(kind, touched, true);
    for (const kind of letters) window.removeEventListener(kind, composes, true);
  };
}

/**
 * ⌘S, wherever on the page the keys are, and before the editor or the browser hears it: `save` has what isn't saved go
 * to the drive now, a version of its own, the letter being put together in it. With nothing changed there is nothing
 * to save, nor a version to make. Answers how to stop.
 */
export function watchSaveKeys(save: () => Promise<unknown>): () => void {
  const press = (event: KeyboardEvent) => {
    if (!pressed("Mod+S", event)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    void endLetter().then(save).catch(() => undefined);
  };
  window.addEventListener("keydown", press, true);
  return () => window.removeEventListener("keydown", press, true);
}

/**
 * Has a file open in an editor saved as it is worked on, and by the keys that save (watchSaveKeys). A change the engine
 * says nothing of — a comment's words written in its card, say — is found by asking it (`changed`), a moment after a hand
 * was last on the page, whether its file has changed since it was saved. Nothing is while something is only tried in the
 * file (`trying`). Answers what stops it.
 */
export function watchEdits(saves: Saves, { trying, changed, writing, composing, save }: {
  trying: () => boolean; changed: () => Promise<boolean>; writing: () => Promise<boolean>; composing: (now: boolean) => void; save: () => Promise<unknown>;
}): () => void {
  let later = 0;
  let stopped = false;
  const unwatch = watchHands(() => {
    if (trying()) return;
    saves.touched();
    window.clearTimeout(later);
    later = window.setTimeout(() => void changed().then((now) => now && !stopped && !trying() && saves.changed(), () => undefined), 1500);
  }, composing);
  const unwatchKeys = watchSaveKeys(async () => {
    if (!trying() && (saves.now() !== "saved" || (await changed()) || (await writing()))) await save();
  });
  return () => {
    stopped = true;
    window.clearTimeout(later);
    unwatchKeys();
    unwatch();
  };
}
