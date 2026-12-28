// The links of a file the pages' preview draws in its frame (internal/app/documentpreview preview.js), followed by the
// page around it: the frame, with no origin and no leave to open anything, tells what was pressed or pointed at in it and
// where that stands, and this page judges the address (linkOut.ts), opens it beside itself, and shows the box of one
// that has no look of a link (linkBoxes.ts). An address the browser opens nothing for by a press in the frame, as Safari
// does not, is shown in that box, to be pressed here.
import { linkBoxes, type Linked } from "./linkBoxes";
import { followOut } from "./linkOut";

const SAID = "leafen:document-preview:link";

/** What the frame tells of a link: `how` it was met, and where it leads and stands in the frame. */
type Told = {
  type: string; how?: unknown;
  link?: { key?: unknown; to?: unknown; place?: { ref?: unknown; words?: unknown }; at?: { left: number; top: number; width: number; height: number } | null } | null;
};
export type FrameLinks = {
  /** Hears what the frame said; whether it was of a link. */
  hear: (told: { type: string }) => boolean;
  /** Escape was pressed in the frame: whether it closed a link's box, and does nothing else. */
  escape: () => boolean;
  stop: () => void;
};

/** Follows the links told by `frame`, in the words of `language`. */
export function frameLinks(frame: () => HTMLIFrameElement | null, language: string): FrameLinks {
  const boxes = linkBoxes(frame, language);

  // Where each stands in the frame as it last said, which moves as the frame's own page is scrolled.
  const places = new Map<unknown, NonNullable<Told["link"]>["at"]>();
  const onPage = (key: unknown): DOMRect | null => {
    const [at, element] = [places.get(key), frame()];
    if (!at || !element?.isConnected) return null;
    const box = element.getBoundingClientRect();
    const [across, down] = [box.width / element.offsetWidth || 1, box.height / element.offsetHeight || 1];
    return new DOMRect(box.left + (element.clientLeft + at.left) * across, box.top + (element.clientTop + at.top) * down, at.width * across, at.height * down);
  };
  const tell = (what: "go" | "left", more = {}) => frame()?.contentWindow?.postMessage({ type: `${SAID}-${what}`, ...more }, "*");
  // Not every browser tells the frame the pointer left it for this page, or for a box over it.
  const left = ({ target }: PointerEvent) => {
    if (target === frame()) return;
    window.removeEventListener("pointermove", left, true);
    tell("left");
  };
  const linkOf = (told: Told["link"]): Linked | null => {
    if (!told) return null;
    const { key, to, place, at } = told;
    places.set(key, at && [at.left, at.top, at.width, at.height].every(Number.isFinite) ? at : null);
    const ref = String(place?.ref ?? "");
    const go = () => tell("go", { ref });
    return { key, at: () => onPage(key), go, ...(place ? { place: { ref, words: String(place.words ?? "") } } : { to: String(to ?? "") }) };
  };
  return {
    hear(message) {
      if (message.type !== SAID) return false;
      const { how, link: told } = message as Told;
      const link = linkOf(told);
      if (how === "open") link?.to !== undefined && followOut(link.to) === "blocked" && boxes.press(link);
      else if (how === "over") {
        boxes.over(link);
        if (link) window.addEventListener("pointermove", left, true);
      }
      else if (how === "press") boxes.press(link);
      else if (how === "moved") boxes.moved();
      else if (how === "away") boxes.close();
      return true;
    },
    escape: boxes.escape,
    stop() {
      window.removeEventListener("pointermove", left, true);
      boxes.close();
    },
  };
}
