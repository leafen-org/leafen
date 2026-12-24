// One save of an editor's, from the bytes its engine handed over to where they go: what the engine doesn't write back
// kept, and, where the save would still lose something, the person asked first — in a copy, over the file, or not at
// all. A person is asked once of each cell, and once of a save that couldn't be judged, however many saves come after.
import type { Keeping } from "./EditorDialogs";
import type { Kept, LostCell } from "./engine";

/** Where a save goes, `Locale` what is said with it of the workbook's locale, worked out as it was handed over. */
type Ways<Locale> = {
  keep: (handed: Uint8Array) => Promise<Kept>;
  ask: (lost: LostCell[]) => Promise<Keeping>;
  /** On this device, the drive not reached. */
  here: (kept: Uint8Array, byItself: boolean, locale: Locale) => Promise<boolean>;
  /** In a copy beside the file, the editor going on with it; false where it can't. */
  copy: (kept: Uint8Array, locale: Locale) => Promise<boolean>;
  /** Over the file, as its new version. */
  over: (kept: Uint8Array, byItself: boolean, locale: Locale) => Promise<void>;
  /** One that couldn't be saved: throws again what isn't for it to settle. */
  failed: (kept: Uint8Array, error: unknown) => Promise<void>;
  saved: () => void;
};

/** What saves an editor's bytes; it answers whether they are saved, or were settled another way. */
export function savesAsked<Locale>(ways: Ways<Locale>): (bytes: Uint8Array, locale: Locale, byItself: boolean, here: boolean) => Promise<boolean> {
  // The cells asked about whose save went through: asked about again only when another cell formatted in part is changed.
  const answered = new Set<string>();
  const named = ({ sheet, ref, was }: LostCell) => was ?? `${sheet}!${ref}`;
  // Whether the person was asked about a save that couldn't be judged, and it went through.
  let unjudged = false;
  return async (bytes, locale, byItself, here) => {
    const kept = await ways.keep(bytes);
    if (here) return ways.here(kept.bytes, byItself, locale);
    let how: Keeping = "original";
    const fresh = kept.lost.filter((cell) => !answered.has(named(cell)));
    if (fresh.length || (!kept.judged && !unjudged)) {
      how = await ways.ask(fresh);
      if (how === "cancel") return false;
    }
    try {
      if (how !== "copy") await ways.over(kept.bytes, byItself, locale);
      else if (!(await ways.copy(kept.bytes, locale))) return false;
    } catch (error: unknown) {
      await ways.failed(kept.bytes, error);
      return true;
    }
    ways.saved();
    for (const cell of kept.lost) answered.add(named(cell));
    if (!kept.judged) unjudged = true;
    return true;
  };
}
