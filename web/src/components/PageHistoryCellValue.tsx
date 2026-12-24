import { shownFileName } from "../../../shared-web/src/fileNames";
import { useContext } from "react";
import { FileText } from "@/icons/leafen";
import { useProductPages } from "@/components/product/productPagesContext";
import type { DbProperty, Page, TextSpan } from "@/lib/types";
import { untitledPageDisplayTitle } from "../lib/pageTitle";
import sheet from "./database/databaseSheet";
import { normalizeFileAttachments } from "./database/files";
import { PersonBadge, PersonValues } from "./database/PersonBadge";
import { propertyLink } from "./database/propertyLinks";
import { cellSpans } from "./database/richTextCellModel";
import { RichTextCellText } from "./database/RichTextCellText";
import { shortUrlParts, useUrlDisplay } from "./database/urlDisplay";
import { PageIconGlyph } from "./page/PageIcon";
import styles from "./PageHistoryCellValue.module.css";
import { HistoryValue, PAGE_HISTORY_PEOPLE_TYPES, pageHistoryPeople, type HistoryVersion, type PageHistoryProperty } from "./PageHistoryProperties";
import { PageHistoryRelationRows } from "./pageHistoryRelationRows";
import { ownWords } from "@/lib/textDirection";
import { ReadOwnWay } from "@/components/ReadOwnWay";

/**
 * A version's value as the database's own cell draws it, read only, as
 * the version preview draws its table and a row page's properties the
 * way the live ones are: a text with its
 * formatting, a relation's pages as the cell's chips (the page's icon, its
 * name at 500 over a faint line), files as the cell's file chips, a link
 * over a faint line, a box ticked or not; in a page's properties and a
 * table's cells (`chips`) several people or options in a line of their
 * chips 8px apart and 6px under one another as they wrap, with nothing
 * between them; any other kind as HistoryValue reads it
 * (option chips, dates, numbers, people, formulas). In a wiki's bar
 * (`pinned`) as the page's bar draws a value it can't change
 * (RowPagePropertyValue, PropValue): each person, and a value read as words,
 * in a field of its own, a relation's pages in the cell's box, so the pinned
 * values' rules (DatabaseRowProperties.module.css .rowPinnedValue) keep it
 * as the page's — one line cut short with "…", a list its first and "+ N".
 */
export function PageHistoryCellValue({ property, cell, version, pinned = false, chips = false }: {
  property: PageHistoryProperty;
  cell?: { value: unknown; spans?: unknown[] };
  version?: HistoryVersion;
  pinned?: boolean;
  /** Several people or options as one line of chips, as a page's properties and a table's cells show them. */
  chips?: boolean;
}) {
  const value = cell?.value;
  if (property.type === "relation") return <HistoryRelation value={value} pinned={pinned} />;
  if (property.type === "files") return <HistoryFiles value={value} />;
  if (property.type === "checkbox") {
    return (
      <span className={sheet.cellCheck} data-history-checkbox>
        <input type="checkbox" checked={value === true} readOnly tabIndex={-1} aria-label={property.name} />
      </span>
    );
  }
  if (pinned && PAGE_HISTORY_PEOPLE_TYPES.has(property.type)) return <PersonValues ids={pageHistoryPeople(value)} />;
  if (chips && PAGE_HISTORY_PEOPLE_TYPES.has(property.type)) {
    return <div className={styles.chips} data-history-people>{pageHistoryPeople(value).map((id) => <PersonBadge key={id} id={id} />)}</div>;
  }
  if ((pinned || chips) && (property.type === "select" || property.type === "multi_select" || property.type === "status")) {
    const options = <HistoryValue property={property} value={value} version={version} />;
    return pinned ? options : <div className={styles.chips} data-history-options>{options}</div>;
  }
  const words = <HistoryWords property={property} cell={cell} version={version} />;
  return pinned ? <span className={`${sheet.cardField} ${sheet.rowPropertyFieldValue}`}>{words}</span> : words;
}

/** A value read as words: a text with its formatting, a link, or as HistoryValue reads it. */
function HistoryWords({ property, cell, version }: {
  property: PageHistoryProperty;
  cell?: { value: unknown; spans?: unknown[] };
  version?: HistoryVersion;
}) {
  const value = cell?.value;
  if (property.type === "rich_text") {
    const spans = cellSpans(cell?.spans as TextSpan[] | undefined, value);
    if (spans) return <ReadOwnWay><RichTextCellText spans={spans} /></ReadOwnWay>;
  }
  if (property.type === "url" || property.type === "email" || property.type === "phone") {
    return <HistoryLink property={property} value={typeof value === "string" ? value : ""} />;
  }
  const read = <HistoryValue property={property} value={value} version={version} />;
  return OWN_WORDS_TYPES.has(property.type) ? <ReadOwnWay>{read}</ReadOwnWay> : read;
}

/** The types whose value is words a person wrote, or made of them. */
const OWN_WORDS_TYPES: ReadonlySet<string> = new Set(["title", "rich_text", "formula", "rollup"]);

/**
 * A relation's pages the reader may see, each as the cell's chip, its icon as
 * the server read it with its name: a related row is seldom in the page list,
 * and one without an icon of its own is the empty page while its body holds
 * nothing, as the table's chip draws it.
 */
function HistoryRelation({ value, pinned }: { value: unknown; pinned: boolean }) {
  const { titles, icons } = useContext(PageHistoryRelationRows);
  const workspaceId = useProductPages()?.workspaceId;
  const ids = (Array.isArray(value) ? value.map(String) : []).filter((id) => id in titles);
  if (ids.length === 0) return null;
  return (
    <span className={pinned ? `${styles.chips} ${sheet.relationChips}` : styles.chips} data-readonly={pinned ? "true" : undefined}
      data-history-relation>
      {ids.map((id) => {
        const icon = icons[id];
        const page = { id, icon: icon?.icon ?? "", iconType: (icon?.iconType || "none") as Page["iconType"],
          hasContent: icon?.hasContent === true, workspaceId };
        return (
          <span key={id} className={sheet.relationChip} data-row-relation-chip>
            <span className={sheet.relationPageIcon} aria-hidden="true">
              <PageIconGlyph page={page} size={18} fallback="file" />
            </span>
            <span className={sheet.relationChipLink}>
              <span className={sheet.relationChipName} {...ownWords()}>{titles[id] || untitledPageDisplayTitle("page")}</span>
            </span>
          </span>
        );
      })}
    </span>
  );
}

/** Files as the cell's chips: the file's icon and its name. */
function HistoryFiles({ value }: { value: unknown }) {
  const files = normalizeFileAttachments(value);
  if (files.length === 0) return null;
  return (
    <span className={styles.chips} data-history-files>
      {files.map((file) => (
        <span key={file.id} className={sheet.fileChip}>
          <span className={sheet.fileChipLink}>
            <span className={sheet.fileThumb}><FileText size="regular" aria-hidden="true" /></span>
            <span className={sheet.fileName} {...ownWords()}>{shownFileName(file.name)}</span>
          </span>
        </span>
      ))}
    </span>
  );
}

/** A link's value as the cell shows it, over a faint line; a URL short, as the property shows it. */
function HistoryLink({ property, value }: { property: PageHistoryProperty; value: string }) {
  const display = useUrlDisplay(property as { config?: { showFullUrl?: unknown } | null });
  if (!value.trim()) return null;
  const short = property.type === "url" && !display.full;
  const parts = short ? shortUrlParts(value) : null;
  const words = parts ? <>{parts.host}{parts.path ? <span className={sheet.urlPath}>{parts.path}</span> : null}</> : value;
  return (
    <span className={sheet.linkValue} data-url-short={short ? "" : undefined}>
      {propertyLink(property.type as DbProperty["type"], value) ? <span className={sheet.linkText}>{words}</span> : words}
    </span>
  );
}
