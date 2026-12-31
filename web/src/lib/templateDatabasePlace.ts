import { blockAnchor } from "./blockAddress";
import { pageHref } from "./navigation";

/** Where the band over a template goes by its database's name (TemplateEditingBanner). */
export type TemplateDatabasePlace = {
  href: string;
  /** Shows the database where it stands under the template's window, by closing that; none where it is to be gone to. */
  show?(): void;
};

/** The database a template is of: a full-page one's page, an inline one where it stands on the page holding it (`blockId`). */
export function templateDatabaseHref(pageId: string, blockId?: string | null) {
  return pageHref(pageId) + blockAnchor(pageId, blockId);
}
