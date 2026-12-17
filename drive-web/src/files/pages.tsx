// A list read as far as it is looked at, every app's one way
// (shared-web/src/listPages.tsx): its first page at once, the next when the
// end of those shown comes near — never the whole of a long list to show its
// top. Its end says, in the drive's words, when a search found more than it
// lists.
import { ListEnd as End } from "@leafen/shared-web/listPages";
import { t } from "../i18n";

export { usePages, type Page, type Pages } from "@leafen/shared-web/listPages";

/** The end of a list: as it comes near the screen, the next page is read; the last says when it isn't all there is. */
export function ListEnd({ more, cut = false }: { more?: () => void; cut?: boolean }) {
  return <End more={more} cut={cut} cutNote={<p className="muted pad">{t("list.cut")}</p>} />;
}
