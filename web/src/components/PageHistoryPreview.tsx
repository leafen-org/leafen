import { type CSSProperties, Fragment, type ReactNode, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { AudioIcon, ChevronUp, FileText, ImageIcon, PdfFileIcon, VideoIcon } from "@/icons/leafen";
import { useProductPages } from "@/components/product/productPagesContext";
import type { PageHistoryRowMark, PageHistoryTextPart } from "@/lib/pageHistoryChanges";
import { markAttributes } from "@/lib/blockMarkerFormats";
import { pageHistoryRowLayout } from "@/lib/pageHistoryRowLayout";
import {
  pageHistoryPreviewCallouts,
  pageHistoryPreviewRowGroups,
  pageHistoryPreviewRows,
  pageHistoryPreviewRowsWithRemoved,
  type PageHistoryPreviewItem,
} from "@/lib/pageHistoryRows";
import { pageHistoryRowsWithMovedFrom, type PageHistoryMoves } from "@/lib/pageHistoryMoves";
import type { PageHistoryBlock, PageHistoryDatabase, PageHistorySnapshotResponse } from "@/pageHistoryWire.generated";
import type { BlockType, TextSpan } from "@/lib/types";
import { calloutGlyphSize, storedBlockIcon } from "./editor/blockIconModel";
import { blockColorStyle } from "./editor/blockHandleModel";
import { blockTypeReadPlaceholder } from "./editor/blockItemLabels";
import { fileKindIcon, fileRowKindOf } from "./editor/fileKindIcon";
import { EmojiGlyph, PageIconGlyph } from "./page/PageIcon";
import { PageHistoryDatabaseName, PageHistoryDatabaseTools, PageHistoryInlineDatabaseTable, severalSources, usePhoneHistory, viewTabsShown } from "./PageHistoryInlineDatabase";
import { PageHistoryPhoneActions } from "./PageHistoryPhoneViews";
import { usePageHistoryAddedViews } from "./pageHistoryShownTab";
import { PageHistoryDatabasePage } from "./PageHistoryDatabasePage";
import { historyMediaShown, PageHistoryMedia } from "./PageHistoryMedia";
import mediaStyles from "./PageHistoryMedia.module.css";
import rowStyles from "./PageHistoryDatabaseRow.module.css";
import { PageHistoryProperties, type PageHistoryProperty } from "./PageHistoryProperties";
import type { PageHistoryMarks } from "./usePageHistoryMarks";
import { PageHistoryCover, PageHistoryIcon } from "./PageHistoryCover";
import { PageHistoryMovedFrom } from "./PageHistoryMovedFrom";
import { PageHistoryCommented } from "./PageHistoryCommented";
import { PageHistoryNoAccess, PageHistoryPageLine } from "./PageHistoryPageLine";
import { usePageHistoryChangeAuthor } from "./PageHistoryChangeAuthor";
import { usePageHistoryColumnRoom } from "./usePageHistoryColumnRoom";
import { pagePresenceColor } from "@/lib/pagePresenceModel";
import { PageHistoryWikiOtherChanges, PageHistoryWikiProperties } from "./PageHistoryWikiProperties";
import type { PageHistoryWikiBar } from "./usePageHistoryProperties";
import { pageHistoryPreviewColors, pageHistoryRowColorProps } from "./pageHistoryPreviewColors";
import { RichTextCellText } from "./database/RichTextCellText";
import {
  blockPreviewSpans, blockPreviewText, FILE_BLOCK_TYPES, fileBlockSize, previewSpansBetween, tableRowPreviewCells,
} from "./pageHistoryPreviewText";
import styles from "./PageHistoryPreview.module.css";
import changeMarks from "./PageHistoryChangeMarks.module.css";
import fontStyles from "./PageHistoryPreviewFont.module.css";
import { untitledPageDisplayTitle } from "../lib/pageTitle";
import { plainTitleOf, titleWithClosedMentions } from "@/lib/closedMentions";
import { pageMapOf } from "@/lib/pageIndex";
import { EquationPreview } from "./editor/EquationPreview";
import { useSidebarLayout } from "./shell/AppShell";
import { TEXT_DIRECTION_BLOCK_TYPES, ownWords, versionLineWords } from "@/lib/textDirection";

// A file block reads as its row on the page: the block's icon, the file's
// name and its size.
const FILE_BLOCK_ICONS = { file: FileText, image: ImageIcon, pdf: PdfFileIcon, video: VideoIcon, audio: AudioIcon } as const;

// Text blocks the preview leaves as an empty line when they hold no
// text; other blocks with nothing to show say so.
const TEXT_BLOCK_TYPES = new Set([
  "paragraph", "heading_1", "heading_2", "heading_3", "heading_4", "bulleted_list_item", "numbered_list_item", "to_do",
  "toggle", "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4", "quote", "callout", "code",
]);

// A callout's own words stand at its box's start with their own spacing, not
// the place its box takes among the rows (placeOf), which they would inherit.
const OWN_LINE = {
  "--history-indent": "0px", "--history-top-cut": "0px", "--history-bottom-cut": "0px", "--history-over": "0px", "--history-under": "0px",
} as CSSProperties;

// A toggle's caret, a toggle heading's too, turned down while it is open, as
// the preview draws it as the page shows it.
const TOGGLE_TYPES = new Set(["toggle", "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4"]);

/**
 * A version of a page as it read then: its cover, icon, title, properties and body,
 * with what it changed marked in its makers' colors when given.
 */
export function PageHistoryPreview({
  preview, title, properties, wiki, databases: given, loading, onLoadMore, changes, rowChanges, renamedProperties, changedDatabases,
  removedFrom, titleParts, changedValues, fullPageDatabase, currentDatabases, marks, returnedBlocks, untitled, moved, commented,
}: {
  preview: PageHistorySnapshotResponse | null;
  title: string;
  /** The version had no name: `title` is the untitled placeholder. */
  untitled?: boolean;
  /** The blocks the version moved, each with a line where it stood (pageHistoryMoves.ts). */
  moved?: PageHistoryMoves;
  properties?: readonly PageHistoryProperty[];
  /** A wiki page's bar, whose properties stand side by side under its title as its page shows them. */
  wiki?: PageHistoryWikiBar;
  databases: readonly PageHistoryDatabase[];
  loading: boolean;
  onLoadMore?: () => void;
  changes?: ReadonlyMap<string, readonly PageHistoryTextPart[]>;
  /** The blocks a restore brought back, tinted whole (pageHistoryComparison). */
  returnedBlocks?: ReadonlySet<string>;
  /** The blocks a discussion was started on, a speech bubble at their end (pageHistoryCommentedBlocks). */
  commented?: ReadonlySet<string>;
  /** What the version changed in each database table's rows, by its key (pageHistoryTableKey). */
  rowChanges?: ReadonlyMap<string, readonly PageHistoryRowMark[]>;
  /** Each database table's properties the version renamed, by its key. */
  renamedProperties?: ReadonlyMap<string, ReadonlySet<string>>;
  /** The databases whose own properties, views or rows' order the version changed, by their blocks. */
  changedDatabases?: ReadonlySet<string>;
  /** The entry before's blocks, whose blocks this version deleted show where they stood. */
  removedFrom?: readonly PageHistoryBlock[];
  /** The title's words the version added and took out, when it changed the title: outlined and marked as a block's. */
  titleParts?: readonly PageHistoryTextPart[];
  /** A database page's properties whose values the version changed, each outlined as a change. */
  changedValues?: ReadonlySet<string>;
  /** Whether the page is a full-page database, whose own database shows as its body. */
  fullPageDatabase?: boolean;
  /** The databases as they are now, which a restore keeps: each inline one shows so, saying it, and the version's others are left out. */
  currentDatabases?: readonly PageHistoryDatabase[];
  /** Each changed thing's color, and who made it and when, said over a change the pointer is on. */
  marks?: PageHistoryMarks;
}) {
  const { t } = useTranslation(["updatesPanel", "common", "wikiView", "blockItem"]);
  const databases = usePageHistoryAddedViews(given), phoneHistory = usePhoneHistory();
  const articleRef = useRef<HTMLElement>(null);
  usePageHistoryColumnRoom(articleRef);
  const { phone } = useSidebarLayout(true), headed = !fullPageDatabase || phone;
  const author = usePageHistoryChangeAuthor(articleRef, marks);
  const colorVar = (color: string | undefined) => color ? { "--history-change-color": color } as CSSProperties : undefined;
  // A page block shows its page's icon and name; one made elsewhere keeps its name only on the page.
  const pagesById = pageMapOf(useProductPages()?.pages ?? []);
  // The version's rows as the editor lays them out (pageHistoryRowLayout):
  // where each stands, its marker, its spacing, and closed toggles' children
  // left out.
  const { rows, layouts } = useMemo(() => {
    // A restore keeping the databases as they are leaves away those the page
    // doesn't hold now, a linked view too.
    const now = currentDatabases ? new Set(currentDatabases.map((database) => database.blockId)) : null;
    const away = new Set(now ? databases.filter((database) => !database.later && !now.has(database.blockId)).map((database) => database.blockId) : []);
    const after = (preview?.blocks ?? []).filter((block) => !away.has(block.id));
    const kept = new Set(after.map((block) => block.id));
    const blocks = [...after, ...(removedFrom ?? []).filter((block) => !kept.has(block.id))];
    const laid = pageHistoryRowLayout(removedFrom ? pageHistoryPreviewRowsWithRemoved([...removedFrom], after) : pageHistoryPreviewRows(after), blocks);
    return { rows: moved ? pageHistoryRowsWithMovedFrom(laid.rows, laid.layouts, moved.before, moved.ids) : laid.rows, layouts: laid.layouts };
  }, [currentDatabases, databases, moved, preview?.blocks, removedFrom]);
  const workspaceId = pagesById.get(preview?.pageId ?? "")?.workspaceId;
  const databaseOf = useMemo(() => {
    const now = new Map((currentDatabases ?? []).filter((database) => !database.fullPage).map((database) => [database.blockId, database]));
    return new Map(databases.map((database) => [database.blockId, database.fullPage ? database : now.get(database.blockId) ?? database]));
  }, [currentDatabases, databases]);
  const keptNow = useMemo(() => new Set((currentDatabases ?? []).map((database) => database.blockId)), [currentDatabases]);
  const colors = useMemo(() => pageHistoryPreviewColors(rows, layouts, [...(removedFrom ?? []), ...(preview?.blocks ?? [])]),
    [layouts, preview?.blocks, removedFrom, rows]);
  return (
    <>
    {/* A full-page database's version shows its name and views, its cover and icon on a phone alone. */}
    {preview?.cover && headed ? <PageHistoryCover preview={preview} /> : null}
    <article ref={articleRef} className={`${styles.historyPreviewDocument} ${changeMarks.document} ${fontStyles.font}`}
      data-history-full-page-database={fullPageDatabase ? "true" : undefined}
      // The version's own font and small text (PageHistoryPreviewFont.module.css).
      data-font={preview?.font && preview.font !== "default" ? preview.font : undefined}
      data-small-text={preview?.smallText ? "true" : undefined}
      onMouseOver={author.onMouseOver} onMouseLeave={author.onMouseLeave}>
      {author.chip}
      {preview?.icon && headed ? <PageHistoryIcon preview={preview} database={fullPageDatabase} /> : null}
      <h1 {...versionLineWords(title)} data-history-untitled={untitled ? "true" : undefined} data-history-changed={titleParts ? "true" : undefined}
        style={titleParts ? colorVar(marks?.color({ title: true })) : undefined}>
        {titleParts && titleParts.filter((part) => part.change !== "removed").map((part) => part.text).join("") === title.trim()
          ? <span className={styles.historyPreviewBlockText}>{changedText(titleParts, null)}</span> : title}
        {titleParts ? null : <PageHistoryWikiOtherChanges wiki={wiki} properties={properties} values={preview?.values}
          pageId={preview?.pageId} title={preview?.title} changed={changedValues} />}
      </h1>
      {properties && preview?.values ? (wiki ? <PageHistoryWikiProperties wiki={wiki} properties={properties} values={preview.values} pageId={preview.pageId}
        title={preview.title} changed={changedValues} changeColor={marks?.color()} />
        : <PageHistoryProperties properties={properties} values={preview.values} pageId={preview.pageId} title={preview.title}
          changed={changedValues} changeColor={marks?.color()} />) : null}
      {/* A version with no blocks shows its title alone. */}
      <div className={styles.historyPreviewBlocks} data-history-preview-blocks>
        {pageHistoryPreviewRowGroups(pageHistoryPreviewCallouts(rows)).map((group) => group.removed ? (
          <RemovedContent key={`removed:${group.rows[0].block.id}`} blockIds={group.rows.map((row) => row.block.id)}>
            {group.rows.map((row) => blockRow(row, 0))}
          </RemovedContent>
        ) : blockRow(group.row, 0))}
        {preview?.hasMore && preview.nextCursor && onLoadMore ? (
          <button type="button" className={styles.historyLoadMore} disabled={loading} onClick={onLoadMore}>
            {t("wikiView:loadMore")}
          </button>
        ) : null}
      </div>
    </article>
    </>
  );

  /**
   * Where a row stands and how it spaces (pageHistoryRowLayout), from `base`,
   * the start of the box it is drawn in.
   */
  function placeOf(id: string, base: number) {
    const layout = layouts.get(id);
    return {
      "--history-indent": `${(layout?.indent ?? 0) - base}px`,
      "--history-top-cut": `${layout?.topCut ?? 0}px`,
      "--history-bottom-cut": `${layout?.bottomCut ?? 0}px`,
      "--history-over": `${layout?.over ?? 0}px`,
      "--history-under": `${layout?.under ?? 0}px`,
    } as CSSProperties;
  }

  function blockRow({ block, depth, removed, inside }: PageHistoryPreviewItem, base: number, boxed = false, inBox = false, named = block.type): ReactNode {
    if (block.type === "moved_from") {
      return <PageHistoryMovedFrom key={block.id} blockId={block.id.slice("moved-from:".length)} style={{ ...placeOf(block.id, base), "--history-depth": depth } as CSSProperties} />;
    }
    if (block.type === "callout") return calloutRow({ block, depth, removed, inside }, base);
    if (block.type === "divider") {
      return <hr key={block.id} className={styles.historyPreviewDivider} data-history-block={block.id} style={placeOf(block.id, base)} />;
    }
    // A simple table shows as its rows, each a line of cells, under it.
    if (block.type === "table") return null;
    if (block.type === "table_row") {
      return (
        <div key={block.id} className={styles.historyPreviewTableRow} data-history-block={block.id} data-type="table_row"
          style={placeOf(block.id, base)}>
          {tableRowPreviewCells(block).map((cell, index) => <span key={index} className={styles.historyPreviewTableCell} {...ownWords()}>{cell || "\u200b"}</span>)}
        </div>
      );
    }
    if (historyMediaShown(block)) {
      const changed = !removed && changes?.has(block.id);
      return (
        <div key={block.id} className={`${styles.historyPreviewBlock} ${mediaStyles.media}`} data-history-block={block.id}
          data-type={block.type} data-history-media="true" data-history-changed={changed ? "true" : undefined}
          style={{ ...placeOf(block.id, base), ...(changed ? colorVar(marks?.color({ block: block.id })) : {}) }}>
          <PageHistoryMedia block={block} blocks={preview?.blocks ?? []} pageId={preview?.pageId ?? ""} workspaceId={workspaceId ?? ""} />
          {commented?.has(block.id) ? <PageHistoryCommented /> : null}
        </div>
      );
    }
    // A button reads as its outlined chip, its icon and name, muted and not
    // to be pressed.
    if (block.type === "button") {
      const changed = !removed && changes?.has(block.id);
      const icon = storedBlockIcon(block);
      const name = typeof block.content.label === "string" ? block.content.label.trim() : "";
      return (
        <div key={block.id} className={styles.historyPreviewBlock} data-history-block={block.id} data-type="button"
          data-history-changed={changed ? "true" : undefined}
          style={{ ...placeOf(block.id, base), ...(changed ? colorVar(marks?.color({ block: block.id })) : {}) }}>
          <span className={styles.historyPreviewButton}>
            {icon ? <PageIconGlyph page={{ ...icon, workspaceId }} size={16} emojiBox={18} fallback="" /> : null}
            <span className={styles.historyPreviewButtonName}>{name || t("blockItem:button.newButton")}</span>
          </span>
        </div>
      );
    }
    const database = removed ? undefined : databaseOf.get(block.id);
    if (fullPageDatabase && database && !database.fullPage && depth === 0) {
      return (
        <PageHistoryDatabasePage key={block.id} database={database} rowChanges={rowChanges}
          renamedProperties={renamedProperties} changed={changedDatabases?.has(database.blockId)}
          colorOf={marks?.color} workspaceId={workspaceId} />
      );
    }
    const pageBlock = block.type === "child_page" || block.type === "link_to_page";
    const marker = layouts.get(block.id)?.marker;
    // A file shows the mark the page's file row shows for its kind (fileKindIcon).
    const FileIcon = block.type === "file"
      ? fileKindIcon(fileRowKindOf(String(block.content.name ?? ""), String(block.content.contentType ?? "")))
      : FILE_BLOCK_TYPES.has(block.type) ? FILE_BLOCK_ICONS[block.type as keyof typeof FILE_BLOCK_ICONS] : null;
    const fileSize = fileBlockSize(block);
    const page = pageBlock ? pagesById.get(String(block.content.childPageId ?? block.id)) : undefined;
    const text = database ? (database.versionTitle !== undefined ? titleWithClosedMentions(database.versionTitle).trim() : plainTitleOf(database)) || untitledPageDisplayTitle("database")
      : pageBlock ? "" : blockPreviewText(block);
    const parts = removed ? undefined : changes?.get(block.id);
    // The text reads as on the page: its formatting, mentions and equations.
    const spans = database ? null : blockPreviewSpans(block);
    const rich = spans && text && spans.map((span) => span.text).join("").trim() === text ? spans : null;
    const { style: colorStyle, ...colorMarks } = pageHistoryRowColorProps(database ? undefined : colors.get(block.id));
    // A linked one closed to the reader is a line that says so, as its place on the page does.
    const closed = database?.closed === true;
    const inlineDatabase = database && !database.fullPage && !closed ? database : undefined;
    // One on the page's own line, not in a toggle, a list or a callout's box,
    // takes the row the preview gives a database (PageHistoryDatabaseRow.module.css).
    const ownRow = inlineDatabase && !inBox && base === 0 && depth === 0 && (layouts.get(block.id)?.indent ?? 0) === 0 ? "true" : undefined;
    const row = (
        <div
          className={inlineDatabase ? `${styles.historyPreviewBlock} ${rowStyles.name}` : styles.historyPreviewBlock}
          {...colorMarks}
          // A line of words reads as on its page; a page's, a file's and a database's row stand as the frame does.
          {...(TEXT_DIRECTION_BLOCK_TYPES.has(block.type) || block.type === "code" ? versionLineWords(text, block.content) : undefined)}
          data-history-block={block.id}
          data-type={database ? (database.fullPage ? "full_page_database" : "inline_database") : block.type}
          data-history-changed={parts && !inlineDatabase && !boxed ? "true" : undefined}
          data-history-returned={parts && !inlineDatabase && !boxed && returnedBlocks?.has(block.id) ? "true" : undefined}
          data-history-file={FileIcon ? "true" : undefined}
          data-history-page-line={(pageBlock && !database) || database?.fullPage || closed ? "true" : undefined}
          data-history-database-row={ownRow}
          style={{
            ...placeOf(block.id, base),
            "--history-depth": depth,
            ...colorStyle,
            ...(parts ? colorVar(marks?.color({ block: block.id })) : {}),
          } as CSSProperties}
        >
          {colors.get(block.id)?.rails.map((rail, index) => (
            <span key={`rail:${index}`} className={styles.historyPreviewQuoteRail} data-place={rail.place} aria-hidden="true"
              style={{ "--history-rail-back": `${rail.back}px`, "--history-rail-end": `${rail.end}px`,
                color: rail.color ?? "var(--text-default)" } as CSSProperties} />
          ))}
          {/* A page's line, or a full-page database's with its table, as the
              preview draws it: the icon 1px in, the name 5px past it. */}
          {pageBlock && !database ? <PageHistoryPageLine block={block} pageId={preview?.pageId ?? ""} page={page} />
            : closed ? <PageHistoryNoAccess words={t("blockItem:database.noAccess")} /> : database?.fullPage ? (
            <span className={styles.historyPreviewPageIcon} aria-hidden="true" data-history-page-icon>
              <PageIconGlyph page={page ?? { icon: "", iconType: "none", kind: "database" }} size={18} emojiBox={22} />
            </span>
          ) : null}
          {FileIcon ? (
            <span className={styles.historyPreviewPageIcon} aria-hidden="true" data-history-file-icon>
              <FileIcon size="regular" />
            </span>
          ) : null}
          {marker ? (
            <span className={styles.historyPreviewMarker} data-roman={marker.roman || undefined} {...markAttributes(marker.text)}
              style={marker.width === 24 ? undefined : { flexBasis: marker.width === "auto" ? "auto" : `${marker.width}px` }}>{marker.text}</span>
          ) : null}
          {block.type === "to_do" && (
            <span
              className={styles.historyPreviewCheckbox}
              data-checked={block.content.checked === true ? "true" : undefined}
            >
              {block.content.checked === true ? "✓" : ""}
            </span>
          )}
          {TOGGLE_TYPES.has(block.type) ? (
            <span className={styles.historyPreviewMarker} data-toggle-caret data-open={block.content.collapsed === true ? undefined : "true"}>▸</span>
          ) : null}
          {block.type === "quote" && <span className={styles.historyPreviewQuote} aria-hidden="true" />}
          {closed || (pageBlock && !database) ? null : <span className={styles.historyPreviewBlockText} {...(database ? ownWords() : undefined)}
            data-empty-name={text || parts?.length || removed ? undefined : blockTypeReadPlaceholder(named as BlockType)}>
            {/* An equation block is drawn as its page draws it, not as its TeX, changed or not (its outline says so). */}
            {block.type === "equation" && text ? <EquationPreview className={styles.historyPreviewEquation} expression={text} />
              : inlineDatabase && severalSources(inlineDatabase) ? <PageHistoryDatabaseName database={inlineDatabase} fallback={text} />
              : parts?.length && (!database || parts.some((part) => part.change)) ? changedText(parts, rich)
              : rich ? <RichTextCellText spans={previewSpansBetween(rich, 0, text.length)} />
              : text || (TEXT_BLOCK_TYPES.has(block.type) ? "\u200b" : t("updatesPanel:versions.emptyBlock"))}
            {!removed && commented?.has(block.id) ? <PageHistoryCommented /> : null}
          </span>}
          {fileSize ? <span className={styles.historyPreviewFileSize} data-history-file-size>{fileSize}</span> : null}
          {inlineDatabase && phoneHistory ? <PageHistoryPhoneActions database={inlineDatabase} pageId={preview?.pageId ?? ""} /> : null}
          {/* An inline database's tools stand at its name's end, those of one under a bar of tabs at its tabs' end. */}
          {inlineDatabase && !viewTabsShown(inlineDatabase) ? <PageHistoryDatabaseTools /> : null}
        </div>
    );
    if (!inlineDatabase) return <Fragment key={block.id}>{row}</Fragment>;
    // An inline database is one block, its name and its table, which the
    // preview outlines whole and counts as a change when the version changed
    // its words or the database itself.
    const changedDatabase = Boolean(parts) || changedDatabases?.has(block.id);
    const indent = { "--history-indent": `${(layouts.get(block.id)?.indent ?? 0) - base}px` } as CSSProperties;
    return (
      <div key={block.id} className={changeMarks.database} data-history-changed={changedDatabase ? "true" : undefined} data-history-database-row={ownRow}
        data-history-returned={returnedBlocks?.has(block.id) ? "true" : undefined}
        style={changedDatabase ? colorVar(marks?.color({ block: block.id })) : undefined}>
        {row}
        {keptNow.has(inlineDatabase.blockId) ? (
          <div style={indent} className={styles.historyPreviewDatabase}>
            <p className={styles.historyPreviewDatabaseNow} data-history-database-now>{t("updatesPanel:versions.databaseShowsCurrent")}</p>
          </div>
        ) : null}
        <div style={indent} className={`${styles.historyPreviewDatabase} ${rowStyles.table}`} data-history-database-row={ownRow}>
          <PageHistoryInlineDatabaseTable
            database={inlineDatabase} rowChanges={rowChanges} colorOf={marks?.color}
            renamedProperties={renamedProperties} workspaceId={workspaceId}
          />
        </div>
      </div>
    );
  }

  /**
   * A callout as the preview draws it, as its editor does: a box, its background color's or lined,
   * with its icon and, beside it, its own words and the lines it holds. A
   * gray one's ground is the editor's gray callout's (EditorRichBlocks).
   */
  function calloutRow({ block, depth, removed, inside }: PageHistoryPreviewItem, base: number): ReactNode {
    const icon = storedBlockIcon(block);
    const tint = block.content.color === "gray_background" ? "var(--c-callout-bg-gray)"
      : typeof block.content.color === "string" && block.content.color.endsWith("_background")
        ? blockColorStyle(block.content.color)?.background : undefined;
    const text = blockPreviewText(block);
    const parts = removed ? undefined : changes?.get(block.id);
    const spans = blockPreviewSpans(block);
    const rich = spans && text && spans.map((span) => span.text).join("").trim() === text ? spans : null;
    // A callout written here keeps its words in its first line, a block of
    // its own; the preview keeps them in the callout, which a change to them
    // outlines whole, so a change to that line marks the box.
    const firstLine = !text && !removed ? inside?.[0]?.block.id : undefined;
    const wordsChanged = Boolean(firstLine && changes?.has(firstLine));
    // The block that changed: the callout, or its first line holding its words.
    const marked = wordsChanged && !parts ? firstLine! : block.id;
    return (
      <div key={block.id} className={styles.historyPreviewCallout} data-history-block={block.id} data-type="callout"
        data-tinted={tint ? "true" : undefined} data-history-changed={parts || wordsChanged ? "true" : undefined}
        data-history-marked={marked === block.id ? undefined : marked}
        style={{ ...placeOf(block.id, base), ...(tint ? { background: tint } : {}),
          ...(parts || wordsChanged ? colorVar(marks?.color({ block: marked })) : {}) } as CSSProperties}>
        {block.content.iconType === "none" ? null : (
          <span className={styles.historyPreviewCalloutIcon} aria-hidden="true"
            data-emoji={!icon || icon.iconType === "emoji" ? "true" : undefined}>
            {icon ? <PageIconGlyph page={{ ...icon, workspaceId }} {...calloutGlyphSize(icon.iconType)} fallback="💡" /> : <EmojiGlyph emoji="💡" />}
          </span>
        )}
        <div className={styles.historyPreviewCalloutBody}>
          {text || !inside?.length ? (
            <div className={styles.historyPreviewBlock} data-type="paragraph" {...versionLineWords(text, block.content)}
              style={{ ...OWN_LINE, color: colors.get(block.id)?.text } as CSSProperties}>
              <span className={styles.historyPreviewBlockText} data-empty-name={text || parts?.length || removed ? undefined : blockTypeReadPlaceholder("callout")}>
                {parts?.length ? changedText(parts, rich)
                  : rich ? <RichTextCellText spans={previewSpansBetween(rich, 0, text.length)} /> : text || "\u200b"}
                {!removed && commented?.has(block.id) ? <PageHistoryCommented /> : null}
              </span>
            </div>
          ) : null}
          {(inside ?? []).map((row, index) => blockRow({ ...row, depth: Math.max(row.depth - depth - 1, 0) }, layouts.get(block.id)?.indent ?? 0,
            index === 0 && wordsChanged, true, !text && inside?.length === 1 && row.block.type === "paragraph" ? "callout" : undefined))}
        </div>
      </div>
    );
  }
}

/**
 * A changed block's text, its added and removed words marked; what it holds
 * keeps its formatting where the history kept it, a removed part as the
 * version before held it, so a mention taken out reads as its words.
 */
function changedText(parts: readonly PageHistoryTextPart[], spans: readonly TextSpan[] | null) {
  let offset = 0;
  return parts.map((part, index) => {
    // A part by its own maker, where more than one maker changed the text.
    const color = part.by ? { "--history-change-color": pagePresenceColor(part.by) } as CSSProperties : undefined;
    if (part.change === "removed") {
      return <span key={index} data-history-change="removed" style={color}>{part.spans ? <RichTextCellText spans={part.spans} /> : part.text}</span>;
    }
    const from = offset;
    offset += part.text.length;
    const shown = part.spans ? <RichTextCellText spans={part.spans} />
      : spans ? <RichTextCellText spans={previewSpansBetween(spans, from, offset)} /> : part.text;
    return part.change ? <span key={index} data-history-change={part.change} style={color}>{shown}</span> : <Fragment key={index}>{shown}</Fragment>;
  });
}

/**
 * Blocks a version deleted, kept where they stood: a light red box across the
 * column under a red erase tag and "콘텐츠를 삭제함", whose chevron, up while
 * open, folds it to that heading.
 */
function RemovedContent({ blockIds, children }: { blockIds: readonly string[]; children: ReactNode }) {
  const { t } = useTranslation("updatesPanel");
  const [open, setOpen] = useState(true);
  return (
    <div className={styles.historyPreviewRemoved} data-history-removed={open ? "open" : "closed"} data-history-removed-blocks={blockIds.join(" ")}>
      <button type="button" className={styles.historyPreviewRemovedHead} aria-expanded={open}
        aria-label={t(open ? "updatesPanel:versions.removedCollapse" : "updatesPanel:versions.removedExpand")}
        onClick={() => setOpen((value) => !value)}>
        <svg className={styles.historyPreviewRemovedIcon} width="14" height="12" viewBox="0 0 14 12" fill="none" aria-hidden="true">
          <path d="M4.3.5h8.2a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H4.3a1 1 0 0 1-.77-.36L.45 6.64a1 1 0 0 1 0-1.28L3.53.86A1 1 0 0 1 4.3.5Z" fill="currentColor" />
          <path d="m6.6 3.9 4.2 4.2m0-4.2-4.2 4.2" stroke="white" strokeWidth="1.4" strokeLinecap="round" />
        </svg>
        <span>{t("updatesPanel:versions.removedContent")}</span>
        <ChevronUp size="small" className={styles.historyPreviewRemovedChevron} aria-hidden="true" />
      </button>
      {open ? <div className={styles.historyPreviewRemovedBody} data-history-removed-body>{children}</div> : null}
    </div>
  );
}
