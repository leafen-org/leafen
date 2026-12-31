// The paste keys pressed where there is no text field, each with the paste the browser brings for it. That comes with the
// key, or after it: Chrome on a Mac has the page hear the key first and pastes once it was let by, half a second later and
// more on a busy computer. Others bring none for some of the keys — Safari and Firefox for the one with Shift on a Mac,
// Safari and the Mac app for either —, so there a press waits a while for its paste, and only then does the page paste what it
// has itself; the paste of that press, come after all, brings nothing more. One press is one paste, as it was asked when
// the key was pressed.

/** Chrome, and what is made of it, brings a paste for each of the keys, whenever it comes to it. */
const BRINGS_EACH = /Chrom(e|ium)\//u.test(navigator.userAgent);
/** How long a press waits elsewhere, in milliseconds. */
const COMES_WITHIN = 200;
/** How long a paste is still taken for a press: from the key, or elsewhere from when the page pasted itself or had nothing to. */
const COMES_LATE = BRINGS_EACH ? 10_000 : 2_000;

type Press<T> = { asked: T; until: number; pasted: boolean; timer: number };

const now = () => performance.now();

export type PressedPastes<T> = {
  /** A paste key was pressed. `instead` pastes where the browser brings none, and says whether it had anything to: with nothing, the press waits on. */
  press: (asked: T, instead: (asked: T) => boolean) => void;
  /** The browser's paste came: what its press asked, "pasted" where the page pasted for that press already, or null for one of no key heard here, as a menu's. */
  came: () => { asked: T } | "pasted" | null;
};

export function pressedPastes<T>(): PressedPastes<T> {
  let waiting: Press<T>[] = [];
  const letGo = () => { waiting = waiting.filter(({ until }) => until > now()); };
  return {
    press: (asked, instead) => {
      letGo();
      const press: Press<T> = { asked, until: BRINGS_EACH ? now() + COMES_LATE : Infinity, pasted: false, timer: 0 };
      waiting.push(press);
      if (BRINGS_EACH) return;
      // Counted from when it runs: a busy page may come to it late, its paste right behind.
      press.timer = window.setTimeout(() => {
        press.pasted = instead(asked);
        press.until = now() + COMES_LATE;
      }, COMES_WITHIN);
    },
    // In the order the keys were pressed, as the browser pastes.
    came: () => {
      letGo();
      const press = waiting.shift();
      if (!press) return null;
      window.clearTimeout(press.timer);
      return press.pasted ? "pasted" : { asked: press.asked };
    },
  };
}
