import type { PropertyType } from "@/lib/types";
import { useUniqueIdDimmed, type UniqueIdDimmed } from "@/lib/databaseUniqueIdState";
import type { NewPropertySource } from "./tableAddPropertyModel";
import { useWikiSource } from "./wikiSourceShape";

const NONE: readonly PropertyType[] = [];
const VERIFICATION: readonly PropertyType[] = ["verification"];

/**
 * The one rule every new-property type list follows for the kinds a data
 * source takes one of — a table's "+" and its "insert left/right", a page's
 * "속성 추가" (a wiki page's under "⋯" too), the view settings' "새 속성" and a
 * layout's new property —: "ID" dimmed with why (useUniqueIdDimmed), at
 * once in a wiki the page list names; "Verification" left out where the
 * data source shows one (Deleted properties don't
 * count: sending the pair there brings it back), and, where an ordinary
 * database shows the Owner of its pair alone. A wiki's two-column lists —
 * its table's "+" and "insert left/right" (`grid`) — offer none at all; its
 * one-column lists — the settings' "새 속성", a page's "속성 추가" — offer one
 * once its own Verification is in Deleted properties, its Owner there or
 * not (the new one takes it). Without a source nothing is dimmed or left
 * out.
 */
export function useNewPropertyTypeRule(source: NewPropertySource | undefined, open: boolean, grid = false) {
  const wiki = useWikiSource(source?.dataSourceId);
  const asked = useUniqueIdDimmed(source?.dataSourceId, source?.has ?? false, open && Boolean(source));
  const idDimmed: UniqueIdDimmed = source && wiki ? "wiki" : asked;
  /** The types no list offers, the same array while they stay the same. */
  const wikiSource = idDimmed === "wiki";
  const leftOut = source && (source.verification || (wikiSource ? grid : source.verificationOwner)) ? VERIFICATION : NONE;
  return { idDimmed, leftOut };
}
