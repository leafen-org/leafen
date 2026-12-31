// When the box of a link comes and goes (linkBox.ts), where what a file only read shows links to somewhere and is no link
// of the browser's own: a sheet's cell, a picture, a shape. Pointed at a while, or pressed, it shows where it leads: an
// address, opened beside what is read, or a place in the file, gone to. What is pointed at is told by what draws the file
// (light-linked.js in the light view), on this page (the office's reading) or in a frame of it (frameLinks.ts).
import { copyText } from "./copyText";
import { linkIcons, showLinkBox, type LinkBox } from "./linkBox";
import { followOut, leadsOut } from "./linkOut";
import { officeReadingWords } from "./officeReadingWords";

/** What links, as it is told of: `to` an address as the file has it, or a `place` in the file. */
export type Linked = {
  /** What tells one that links from another. */
  key: unknown;
  to?: string;
  place?: { ref: string; words: string };
  /** Where it stands on the page; null once it is out of sight. */
  at: () => DOMRect | null;
  /** Goes to its place. */
  go: () => void;
};
export type LinkBoxes = {
  /** The pointer rests on it, or, null, on none. */
  over: (link: Linked | null) => void;
  /** It was pressed, or, null, something else was; by the keys, its box has them till it closes. */
  press: (link: Linked | null, byKeys?: boolean) => void;
  /** Opens its address beside what is read; where the browser opens nothing, its box, to be pressed there. */
  follow: (link: Linked) => void;
  /** Escape was pressed: whether that closed a box pressed open, and does nothing else. */
  escape: () => boolean;
  /** What links stands elsewhere now. */
  moved: () => void;
  close: () => void;
};

// How long the pointer rests on a link before its box comes, and is away from both before that goes.
const restMs = 250;
const awayMs = 300;

/** What a link's box shows; null for one that leads nowhere a page may go. */
function shownOf({ to = "", place, go }: Linked) {
  if (place) return { words: place.words, icon: place.ref.startsWith("#") ? linkIcons.place : linkIcons.sheet, go, copies: null };
  const way = leadsOut(to);
  return way && { words: way === "mail" ? to.trim().replace(/^mailto:/iu, "") : to, icon: linkIcons[way], href: to, copies: to };
}

/**
 * The boxes of what links in one place read, `read` its element, in the words of `language`. A press in one that is `told`
 * of here all the same closes none.
 */
export function linkBoxes(read: () => HTMLElement | null, language: string, told = false): LinkBoxes {
  let shown: { box: LinkBox; link: Linked; pressed: boolean } | null = null;
  // The one to be shown once its words have come, which only a file with a link that is met asks for.
  let wanted: Linked | null = null;
  let asked: ReturnType<typeof officeReadingWords> | null = null;
  const words = () => (asked ??= officeReadingWords(language));
  let coming = 0;
  let going = 0;
  // Whether the pointer is in the box, which a frame's word of its leaving the link may come after.
  let inside = false;
  // What had the keys before the box did.
  let from: HTMLElement | null = null;
  const enter = (box: HTMLElement) => {
    if (box.contains(document.activeElement)) return;
    from = document.activeElement as HTMLElement | null;
    box.querySelector<HTMLElement>("a, button")?.focus({ preventScroll: true });
  };
  const stay = () => window.clearTimeout(going);
  const unwant = () => {
    window.clearTimeout(coming);
    wanted = null;
  };
  const leave = () => {
    unwant();
    stay();
    going = window.setTimeout(() => shown && !shown.pressed && shown.box.close(), awayMs);
  };
  const escape = () => {
    const byPress = Boolean(shown?.pressed);
    shown?.box.close();
    return byPress;
  };
  // While a box is shown, what else on the page is pressed closes it, and so does Escape, which is its alone while it was pressed open.
  const pressed = (event: PointerEvent) => {
    if (!shown?.box.box.contains(event.target as Node) && !(told && read()?.contains(event.target as Node))) shown?.box.close();
  };
  const keyed = (event: KeyboardEvent) => {
    if (event.key === "Escape" && escape()) (event.preventDefault(), event.stopImmediatePropagation());
  };
  const moved = () => shown?.box.stand(shown.link.at());
  const show = async (link: Linked, byPress: boolean, byKeys = false) => {
    if (shown && shown.link.key === link.key) {
      shown.pressed ||= byPress;
      if (byKeys) enter(shown.box.box);
      return stay();
    }
    shown?.box.close();
    wanted = link;
    const said = await words();
    const [leads, at] = [shownOf(link), link.at()];
    if (wanted !== link || !leads || !at) return;
    wanted = null;
    const { copies, ...given } = leads;
    const copy = { name: "copy", label: said.linkCopy, icon: linkIcons.copy, press: () => copyText(copies ?? ""), done: said.linkCopied };
    // Out of what is read, whose own looks are the file's; in the window it is read in, which has the page's presses and keys.
    const host = read()?.closest<HTMLElement>("dialog, [role=dialog]") ?? document.body;
    const box = showLinkBox(host, at, { ...given, lines: copies === null ? [] : [copy] }, () => {
      shown = null;
      inside = false;
      // Gone with the keys in it, it gives them back.
      if (document.activeElement === document.body) from?.focus({ preventScroll: true });
      from = null;
      window.removeEventListener("pointerdown", pressed, true);
      window.removeEventListener("keydown", keyed, true);
      window.removeEventListener("resize", moved);
      window.removeEventListener("scroll", moved, true);
    });
    shown = { box, link, pressed: byPress };
    if (byKeys) enter(box.box);
    stay();
    box.box.addEventListener("pointerenter", () => ((inside = true), stay()));
    box.box.addEventListener("pointerleave", () => ((inside = false), leave()));
    window.addEventListener("pointerdown", pressed, true);
    window.addEventListener("keydown", keyed, true);
    window.addEventListener("resize", moved);
    window.addEventListener("scroll", moved, { capture: true, passive: true });
  };
  return {
    over(link) {
      if (!link) return void (inside || leave());
      unwant();
      if (shown?.link.key === link.key) return stay();
      void words();
      coming = window.setTimeout(() => !shown?.pressed && void show(link, false), restMs);
    },
    press(link, byKeys) {
      unwant();
      if (link) void show(link, true, byKeys);
      else shown?.box.close();
    },
    follow(link) {
      unwant();
      if (link.to !== undefined && followOut(link.to) === "blocked") void show(link, true);
    },
    escape,
    moved,
    close() {
      unwant();
      shown?.box.close();
    },
  };
}
