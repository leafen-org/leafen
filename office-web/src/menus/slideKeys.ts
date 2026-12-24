// The keys that take away from a presentation or add to it, with nothing chosen on the slide: its engine goes on
// holding a slide as chosen once the person is on the slide itself — the last one pressed in the list beside it, or
// turned to by a key —, and takes that one away by Delete, or adds one after it by Enter. So what is chosen is known
// here before such a key is the engine's: as it was last read, as the keys since are sure to have left it, or, where
// neither says, asked of the engine, the key held till it has answered. A slide is never taken away on a guess.
import { frame } from "../editorTakes";
import type { EngineControl } from "../engine";
import type { Chosen } from "./types";

/** The keys that turn to another slide with nothing chosen on the one shown. */
const turns = new Set(["PageUp", "PageDown", "Home", "End", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"]);
const pages = new Set(["PageUp", "PageDown"]);
const deletes = new Set(["Delete", "Backspace"]);

/** Words being written, something else on the slide, slides in the list, nothing, or a box of the engine's, which has the keys. */
type State = "words" | "some" | "slides" | "none" | "boxed";
const stateOf = ({ boxed, words, nothing, picked }: Chosen): State => (boxed ? "boxed" : words ? "words" : nothing ? "none" : picked ? "some" : "slides");
const plain = ({ metaKey, ctrlKey }: KeyboardEvent) => !metaKey && !ctrlKey;

/** What is chosen once the engine has had a key, where that is sure; `list`, with the person in the list of slides. */
function after(state: State | null, event: KeyboardEvent, list: boolean): State | null {
  const { key } = event;
  if (!state || !plain(event)) return null;
  if (state === "boxed") return key === "Enter" || key === "Escape" ? null : state;
  if (state === "words") return pages.has(key) || key === "Tab" || key === "Escape" ? null : state;
  return state === "none" && !list && turns.has(key) ? state : null;
}

/** `now` asks what is chosen, `anew` whatever was last read; `inBox` says whether a box of the engine's is sure to have the keys. */
export function guardSlides(now: (anew: boolean) => Promise<Chosen | null>, inBox: () => boolean, control: Pick<EngineControl, "execute" | "request">) {
  let state: State | null = null;
  // Whether the last key turned a page, away from what was chosen.
  let paged = false;
  let releasing = false;
  let held: KeyboardEvent[] = [];
  const given = new WeakSet<Event>();
  // A slide is taken away only by an answer to the key itself: something may have come on the slide without a key or a press, a picture let fall there.
  const asks = (key: string) => (deletes.has(key) && (!state || state === "slides")) || (key === "Enter" && !state && paged);
  const give = async (event: KeyboardEvent, to: State | null) => {
    // The engine hears keys by its canvas, whichever of the two has the keyboard, and words only through its field.
    const canvas = document.querySelector(".office-stage canvas:not([hidden])");
    const letter = event.key.length === 1 && plain(event);
    if (letter && to === "words") await control.execute("text.insert", { text: event.key }).catch(() => undefined);
    else if (letter && to === "boxed") {
      // The box has it a picture later than it would a key: by the second answer after it.
      for (const [method, params] of [["ui.ime", { commit: event.key }], ["ui.inspect"], ["ui.inspect"]] as const) await control.request(method, params).catch(() => undefined);
    } else for (const type of ["keydown", "keyup"]) {
      const again = new KeyboardEvent(type, event);
      given.add(again);
      canvas?.dispatchEvent(again);
    }
    await frame();
  };
  const release = async () => {
    if (releasing) return;
    releasing = true;
    for (let event = held[0]; event; event = held[0]) {
      const takes = deletes.has(event.key) || event.key === "Enter";
      const asked = asks(event.key) || (takes && !state);
      const chosen = asked ? await now(true) : null;
      if (held[0] !== event) continue;
      // Where the engine doesn't say, its field has the keys only for a box or for what is chosen.
      const to = chosen ? stateOf(chosen) : !asked ? state : event.target instanceof HTMLInputElement ? null : "none";
      held.shift();
      if (!takes || to !== "none") await give(event, to);
    }
    releasing = false;
  };
  return {
    /** What is chosen was read. */
    told: (chosen: Chosen) => void (state = stateOf(chosen)),
    /** Something came that may have changed it. */
    moved: () => void (state = null),
    /** Something was written through the engine's field, which has the keys only for words or for a box. */
    wrote: () => void (state ??= inBox() ? "boxed" : "words"),
    /** The engine has the key. */
    passed: (event: KeyboardEvent, list: boolean) => {
      state = after(state, event, list);
      paged = pages.has(event.key);
    },
    /** The person has pressed elsewhere, and what they had chosen is no longer what a key held would take. */
    letGo: () => void (held = []),
    /** Whether the key is kept from the engine: with nothing chosen for good, else till it is known, and those after it in their order. */
    keeps: (event: KeyboardEvent): boolean => {
      const { key } = event;
      if (given.has(event) || event.isComposing || event.keyCode === 229) return false;
      if (state === "words" && !(event.target instanceof HTMLInputElement)) state = null;
      if (!state && inBox()) state = "boxed";
      const waits = held.length > 0 ? plain(event) || /^[yz]$/iu.test(key) : asks(key);
      if (!waits && !(state === "none" && (deletes.has(key) || key === "Enter"))) return false;
      event.preventDefault();
      event.stopImmediatePropagation();
      // A key kept down comes again and again: once more is enough while the first waits.
      if (waits && !(event.repeat && held.length)) (held.push(event), void release());
      return true;
    },
  };
}
