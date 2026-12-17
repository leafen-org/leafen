import { useMemo, useRef, useState } from "react";
import { afterNextPaint } from "@/lib/afterPress";
import { PageIconGlyph } from "../page/PageIcon";
import type { FilterPageMaker } from "./filterPageMaker";
import type { FilterPick } from "./filterPickLists";
import { FILTER_PAGE_CHIP_ICON } from "./filterThisPage";

// A page still being made here, its chip shown before it has an id.
const MAKING = "\u0000making:";

/** Whether a chosen pick is a page still being made here: its chip shows, its "×" not yet working. */
export const isMakingPick = (id: string) => id.startsWith(MAKING);

const BLANK_PAGE = { icon: "", iconType: "none" as const, kind: "page" as const, hasContent: false };

/** A page made here: the empty document, drawn at the size of where it is drawn as the related database's pages. */
function madePagePick(id: string, label: string): FilterPick {
  return {
    id, label, page: true,
    icon: (place) => <PageIconGlyph page={BLANK_PAGE} emojiBox={place === "chip" ? 16 : 20}
      size={place === "chip" ? FILTER_PAGE_CHIP_ICON : place === "row" ? 20 : 22} />,
  };
}

const NONE: ReadonlySet<string> = new Set();

/**
 * The pages a relation filter's field makes where its search finds none
 * (useFilterPageMaker), a computer's pill, rule and colour value and a
 * phone's sheet alike: pressed, the page's chip shows at once under its
 * words, and the page is made past that frame and chosen. A page made here
 * is named by its words until the database's rows name it, and stays out of
 * the list until the next choice made or taken back (`relist`), the list
 * keeping the pages it showed.
 */
export function useFilterPageMaking({ maker, chosen, onChange }: {
  maker: FilterPageMaker | null | undefined;
  chosen: readonly string[];
  /** The chosen pages with the one made at their end. */
  onChange(ids: string[]): void;
}) {
  const [made, setMade] = useState<readonly FilterPick[]>([]);
  const [unlisted, setUnlisted] = useState<ReadonlySet<string>>(NONE);
  const count = useRef(0);
  const latest = useRef({ chosen, onChange });
  latest.current = { chosen, onChange };
  const making = useMemo(() => made.filter((pick) => isMakingPick(pick.id)), [made]);
  return {
    /** Pages made here, to name the chosen by before their rows come. */
    made,
    /** The chips of pages still being made, after the chosen. */
    making,
    /** Pages made here that the list leaves out for now. */
    unlisted,
    /** A choice made or taken back: the pages made here are listed again. */
    relist() { if (unlisted.size) setUnlisted(NONE); },
    make(words: string) {
      if (!maker) return;
      const key = `${MAKING}${count.current++}`;
      setMade((list) => [...list, madePagePick(key, words)]);
      afterNextPaint(() => void maker.make(words).then((id) => {
        setMade((list) => list.flatMap((pick) => pick.id !== key ? [pick] : id ? [madePagePick(id, words)] : []));
        if (!id) return;
        setUnlisted((ids) => new Set(ids).add(id));
        latest.current.onChange([...latest.current.chosen.filter((item) => item !== id), id]);
      }, () => setMade((list) => list.filter((pick) => pick.id !== key))));
    },
  };
}
