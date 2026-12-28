// A small picture the server draws as it is asked for: a file's in the
// drive's lists, a PDF's first page on a card. A busy server says "not yet"
// (503) of one that takes long, and it comes to whoever asks again, so its
// place asks again by itself while it is in sight, less often each time and
// a few times at most. An address is signed for some hours: one the server
// says has lapsed, in a page left open for the day or since the server was
// started again, is read anew where its place knows how, and the picture is
// shown from there. One the server has no picture of, or none for this person
// (any other refusal), is asked for no more.
import { useEffect, useRef, useState, type RefObject } from "react";

/** How long before each asking again, in ms: past the last, the picture is let go of until the page is opened anew. */
const WAITS = [3_000, 6_000, 12_000, 24_000, 48_000, 96_000];

/** Why the server refuses an address that lapsed (leafen-drive/drive/v3/thumbnails.go, contentlink.go). */
const LAPSED = "addressLapsed";

/** The addresses read in place of ones that lapsed, by the ones their places were given, while this page is open. */
const anew = new Map<string, string>();

/** Whether the end in an address, where it holds one, is past by this computer's clock: it is asked about at once then, as a server that is only busy isn't. */
const past = (address: string) => Number(/\.(\d{10})\.[\w-]+$/u.exec(address)?.[1] ?? Infinity) * 1000 < Date.now();

/** Whether the server refuses an address because it lapsed, and would give a new one to whoever still may see the file. */
export const lapsed = async (answer: Response): Promise<boolean> =>
  answer.status === 403 && ((await answer.json().catch(() => null)) as { error?: { errors?: { reason?: string }[] } } | null)?.error?.errors?.[0]?.reason === LAPSED;

type Asked = {
  address: string;
  /** Where it is shown from: the address, or the one read in its place. */
  src: string;
  state: "shown" | "late" | "none";
  /** How many times it was asked for again. */
  times: number;
};

/**
 * Whether the picture at `address` is shown, late or none, with what its <img>
 * needs: `src`, `times` as its key, so that it is read again, and `missed` for
 * its error. While it is late its `place` stands for it, watched for being in
 * sight. `read` reads the picture's address anew once it lapsed: undefined
 * where the person has none any more, rejected where that isn't known.
 */
export function useLatePicture(address: string | undefined, place: RefObject<Element | null>, read?: () => Promise<string | undefined>): {
  src: string | undefined; state: Asked["state"]; times: number; missed: () => void;
} {
  const [asked, setAsked] = useState<Asked | null>(null);
  const { src, state, times } = asked && asked.address === address ? asked : { src: address && (anew.get(address) ?? address), state: "shown", times: 0 } as const;
  const reading = useRef(read);
  reading.current = read;
  useEffect(() => {
    const box = place.current;
    if (!address || !src || state !== "late" || !box) return;
    if (times >= WAITS.length) return setAsked({ address, src, state: "none", times });
    const leaving = new AbortController();
    let due = 0;
    const later = (wait: number) => {
      window.clearTimeout(due);
      due = window.setTimeout(() => void ask(), wait);
    };
    const ask = async () => {
      if (document.hidden) return later(WAITS[0]);
      let next: Asked["state"] = "shown";
      let from = src;
      try {
        const answer = await fetch(src, { signal: leaving.signal });
        // Read whole, it is in the browser's store for its <img>.
        if (answer.ok) await answer.arrayBuffer();
        else if (await lapsed(answer)) {
          const found = await reading.current?.();
          if (found && found !== src) anew.set(address, from = found);
          else next = "none";
        } else next = answer.status === 503 || answer.status === 429 ? "late" : "none";
      } catch {
        // No word of why, as from a server out of reach: the <img> itself asks.
      }
      if (!leaving.signal.aborted) setAsked({ address, src: from, state: next, times: times + 1 });
    };
    const watch = new IntersectionObserver(([entry]) => {
      // Not all at the same moment: many are late together.
      if (entry.isIntersecting) later(times === 0 && past(src) ? Math.random() * 300 : WAITS[times] * (1 + Math.random() / 2));
      else window.clearTimeout(due);
    });
    watch.observe(box);
    return () => {
      leaving.abort();
      watch.disconnect();
      window.clearTimeout(due);
    };
  }, [address, src, state, times, place]);
  return { src, state, times, missed: () => address && src && setAsked({ address, src, state: "late", times }) };
}
