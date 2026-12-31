// What a person types over a file while its editor still opens in this screen,
// kept from the first key till the editor has it (keptKeys.js, by which the
// office's own editors keep theirs), what Leafen kept of it before the screen
// was there first (frame-keys.js). It counts as unsaved meanwhile, so that
// Leafen asks before it closes the window on it.
import { hasKeys, whenGivenKeys, whenTyped } from "./frame-keys.js";
import { keepKeys, wordsOf } from "./keptKeys.js";

/** Once the keys come to this screen. */
export const keysCome = () => new Promise((come) => {
  if (hasKeys()) return come();
  whenGivenKeys(come);
  addEventListener("focus", come, { once: true });
});

const after = (ms) => new Promise((done) => setTimeout(done, ms));
/** How long after what Leafen's window kept the keys may come, where it gives them. */
const givenMs = 200;
/** How long after the keys it may tell what it kept, or of one that still came to it: a browser has a key heard before a message. */
const toldMs = 500;

/** How long the editor may take to say that what it was given changed its file. */
const saysMs = 1_000;

/** As much of what was typed as tells which it is. */
const cut = (words) => ([...words].length > 24 ? `${[...words].slice(0, 24).join("")}…` : words);

/**
 * Keeps the keys over `stage`, as keptKeys.js does by the rest of what is
 * given. `words` are Leafen's of it (typedAhead, screen-words.js). `say` has
 * the bar say what became of a key, as keptKeys.js tells it, with the words
 * for it: the question where it goes, or that a paste has to wait. `unsaved`
 * hears whether anything is kept, or on its way to the editor, as that changes, `put` that some of it is in
 * the file now, and `over` that no more is kept. `fromWindow` takes what was
 * typed over Leafen's window before the screen was there too. The keys it
 * answers say what they still ask (`asks`), and are the editor's only once
 * Leafen's window has told what it kept (`told`): someone who types on has no
 * moment between two keys in which it gives them, and the editor may have the
 * file by then. What comes after all that goes in as the rest did.
 */
export function keepWhileOpening(stage, { words, say, unsaved, put = () => undefined, ended, fromWindow = false, windowOver = () => false, ...rest }) {
  let waits = false, asked = "", gone = false, handing = false, any = false;
  let taker = null, later = Promise.resolve(), tellIt = () => undefined;
  const told = fromWindow ? new Promise((resolve) => { tellIt = resolve; }) : Promise.resolve();
  const tell = (now) => {
    any ||= handing && now;
    if (now !== waits) unsaved(waits = now);
  };
  const keys = keepKeys(stage, (what, typed) => {
    if (what === "where") asked = typed ? (words.where ?? "").replace("{{words}}", () => cut(typed)) : "";
    say(what, what === "where" ? asked : what === "nothing" ? words.notYet : "");
  }, {
    label: words.field, ...rest, windowOver: () => !hasKeys() || windowOver(),
    ahead: {
      // What the editor was given a moment ago may be in it or not: closed by then, the window would go with it, unasked.
      keep: (kept) => tell(wordsOf(kept).length > 0 || (handing && any)),
      done: () => any && put(),
      stop: () => {
        gone = true;
        ended();
        if (any) setTimeout(tell, saysMs, false);
        else tell(false);
      },
    },
  });
  if (fromWindow) {
    whenTyped((kept, late) => {
      // Where they come, that tells it (below).
      void after(givenMs).then(() => hasKeys() || tellIt());
      if (!gone) (late ? keys.after : keys.before)(kept);
      else if (taker && kept.length) later = later.then(() => taker(kept)).then(put, () => undefined);
    });
    // The browser may tell of the keys before the window tells what it kept, and one pressed into has them without it.
    void keysCome().then(() => after(toldMs)).then(tellIt);
  }
  const { hand } = keys;
  return Object.assign(keys, {
    asks: () => (!gone && keys.waits() ? asked : ""),
    told: () => told,
    hand: (take, drawn) => hand((kept, rests) => {
      handing = true;
      taker = take;
      any ||= wordsOf(kept).length > 0;
      return Promise.resolve(take(kept, rests)).finally(() => { handing = false; });
    }, drawn),
  });
}
