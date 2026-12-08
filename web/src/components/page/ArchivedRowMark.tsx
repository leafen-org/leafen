import { useTranslation } from "react-i18next";
import { ArchivedMarkIcon } from "@/icons/leafen";

/**
 * The archive box after an archived row's title in the lists that keep
 * showing it — the sidebar's recent pages and the library's — as Notion's
 * (seen 2026-12-08 in Chrome at 1440, dark, two tabs at different times): a
 * page archived itself, or a database a page's body holds whose block is
 * archived (DatabaseHead.archived), has its title in the tertiary text
 * colour and a filled 16px box in the disabled grey after it, centred on its
 * line — 6px after it in the sidebar, 5px in the library, whose row also
 * shows its icon at half strength; the rest of a library row stays as it
 * is. The page tree and the favorites leave such a row out, a page's copy
 * among the recent pages keeps its archived databases under it. A page of an
 * archived teamspace keeps its title and takes the box alone, with no words
 * or tip (`label` false), as Notion's recent pages mark it (seen 2026-11-14).
 */
export function ArchivedRowMark({ className, place, label = true }: { className: string; place: "tree" | "library"; label?: boolean }) {
  const { t } = useTranslation("pageTreeItem");
  return (
    <span className={className} title={label ? t("archived") : undefined} aria-label={label ? t("archivedPage") : undefined}
      aria-hidden={label ? undefined : true} {...{ [place === "tree" ? "data-tree-archived" : "data-library-archived"]: "" }}>
      <ArchivedMarkIcon size="small" aria-hidden="true" />
    </span>
  );
}
