"use client";

import { pageIconSource } from "@/lib/pageNames";
import { AppPropertyCell } from "@/components/apps/AppPropertyCell";
import { Fragment, useContext, useEffect, useMemo, useRef } from "react";
import { useCellDiscussed } from "./cellCommentsContext";
import { useTranslation } from "react-i18next";
import { usePageLinkHref, usePagesOpen } from "@/lib/publicPageLinks";
import { collectPropertyValueSchemaDatabaseIds, type PropertyValueSchemaReadOwner } from "@/lib/propertyValueReadModel";
import type { DbProperty, Page } from "@/lib/types";
import { cardShowsPageIcon } from "./CardTitleIcon";
import { DatabaseOwnValueContext } from "./databaseNewRowControl";
import { chipStyle } from "./colors";
import { formatTimestampForProperty } from "./dateUtils";
import { CardDateValue } from "./DateValueMarks";
import { FormulaErrorValue } from "./FormulaErrorValue";
import {
  evaluateFormulaRun,
  evaluateRollupCheckboxes,
  evaluateRollupWithComputedDisplay,
  formulaDisplay,
  type FormulaBounds,
} from "./formula";
import { normalizeFileAttachments } from "./files";
import { ReadonlyFilesValue } from "./PropertyFilesGallery";
import { formatNumberForProperty } from "./numberFormat";
import { NumberValueDisplay } from "./NumberValueDisplay";
import { PersonValues } from "./PersonBadge";
import { useRelatedPageOpener } from "./relatedPageOpen";
import { normalizePersonIds } from "./people";
import { rolledUpPageIds, rollupHopDatabaseIds, rollupMayShowCheckboxes, relatedStillNamed, rollupOptionValues, rollupPeople, unreadableRelationIds, unseenRelationPlace, valueAsIds } from "./rollup";
import { rollupClosed } from "@/lib/closedDatabase";
import { rollupShownText } from "./rollupDateDisplay";
import { rollupShownFunction } from "./rollupPolicy";
import { rollupFormatProperty, rollupGivesNumber, rollupNumberShown, rollupNumberText } from "./rollupNumberDisplay";
import { hasExplicitPageIcon, PageIconGlyph } from "../page/PageIcon";
import { propertyLink } from "./propertyLinks";
import type { TitleIconMode } from "./propertyCellTypes";
import {
  placePropertySummary,
  runtimeOwnedPropertySummary,
} from "./structuredPropertyValues";
import { uniqueIdAwaitedAttributes, uniqueIdText } from "./uniqueIdText";
import { mergeStyleModules } from "@/lib/styleModules";
import databaseStyles from "./database.module.css";
import sheet from "./databaseSheet";
import { RichTextCellText } from "./RichTextCellText";
import { rowCellSpans } from "./richTextCellModel";
import { valueAsRead } from "./valueAsRead";
import { shortUrlParts, useUrlDisplay } from "./urlDisplay";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { useCellReadOnly } from "./cellReadOnly";
import { VerificationValue } from "./VerificationValue";
import { ReadonlyRelationChip, UnseenRelationChip, type RelationChipWays } from "./ReadonlyRelationChip";
import { formulaRelatedReady, formulaRelatedSources } from "./formulaRelatedSources";
import { computedWaits } from "./computedReach";
import { ComputedWaitMark } from "./ComputedWaitMark";
import { useDatabasesComing } from "@/lib/databasesComing";
import { RollupPageLinks } from "./RollupPageLinks";
import { useRelationChipsDrawn } from "./relationChipsDrawn";
import { usePeopleNamesRead } from "./viewPeopleNames";
import { ownWords } from "@/lib/textDirection";
import { databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { ReadOwnWay } from "@/components/ReadOwnWay";

// A value looks as its cell does: the title, chips, files, relations and
// checkboxes take the database sheet, and a card's fields the views' sheet
// too, so a card that wraps its properties wraps their values.
const styles: Record<string, string> = mergeStyleModules(sheet, databaseStyles);

const EMPTY_PAGES: Record<string, Page> = {};
const EMPTY_PROPERTIES: DbProperty[] = [];

export type PropertyValueReadContext = {
  bounds: FormulaBounds;
  contextIdentity: string;
  hydratedRelationTargetIds: ReadonlySet<string>;
  pagesById: Readonly<Record<string, Page>>;
  propsByDatabaseId: Readonly<Record<string, readonly DbProperty[]>>;
  schemaReadOwner: PropertyValueSchemaReadOwner;
  snapshotIdentity: string;
  userId?: string;
};

type PropValueProps = Parameters<typeof LeafenPropValue>[0];

/** How much room a card's discussion mark leaves round a value of each type (PropValue). */
const MARK_ROOMS: Readonly<Record<string, string>> = { person: "chips", relation: "chips", select: "options", status: "options", multi_select: "options" };

/** Read-only display of a row's value for a property (used by list/gallery/board); an app's cell where an app draws it,
 * and the page's own where a page draws it its own way, in every layout ("내 작업"'s source, DatabaseOwnValueContext). */
export function PropValue(props: PropValueProps) {
  // A value with an open discussion is marked on a card as in its table's cell.
  const discussed = useCellDiscussed(props.row.id, props.prop.id), own = useContext(DatabaseOwnValueContext)?.(props.row.id, props.prop.id);
  const value = own ?? (!props.prop.config?.appEditor ? <LeafenPropValue {...props} />
    : <AppPropertyCell row={props.row} prop={props.prop} editable={false} onSet={() => undefined} fallback={<LeafenPropValue {...props} />} />);
  // One mark round the whole value, as a card has it: 4px round people and pages, 2px round options.
  const room = MARK_ROOMS[props.prop.type];
  return discussed && props.presentation !== "rowDetail"
    ? <span className={styles.discussedValue} data-property-discussed="true" data-mark-room={room}>{value}</span> : value;
}

function LeafenPropValue({
  context,
  row,
  prop,
  interactive = true,
  linksOpen = interactive,
  onOpenPage,
  presentation = "default",
  titleIcon = "own",
  checkboxName = false,
}: {
  context: PropertyValueReadContext;
  row: Page;
  prop: DbProperty;
  interactive?: boolean;
  /** Whether a URL, email or phone value opens as a link, as on a board's or gallery's card where nothing else does. */
  linksOpen?: boolean;
  onOpenPage?: (pageId: string) => void;
  /** A card's line lies the frame's way, its words their own (ownWords "cell"); a table's cell only shown is as its property's own cell. */
  presentation?: "default" | "rowDetail" | "card" | "cell";
  titleIcon?: TitleIconMode;
  /** A card whose values stack names its checkbox beside it, gallery and calendar cards. */
  checkboxName?: boolean;
}) {
  const { t } = useTranslation(["propValue", "common", "tableView", "topBar"]);
  const coming = useDatabasesComing();
  const urlDisplay = useUrlDisplay(prop);
  const openRelated = useRelatedPageOpener(), hrefOf = usePageLinkHref(), pagesOpen = usePagesOpen();
  // A formula or a rollup naming people is worked out again as their names come.
  usePeopleNamesRead(prop);
  const shownOnly = useCellReadOnly();
  // What a related page's chip does, as this value is now drawn (ReadonlyRelationChip).
  const relationWays = useRef<RelationChipWays>(null!);
  // A long relation draws its first pages as it shows and the rest after (relationChipsDrawn.ts).
  const drawnChips = useRelationChipsDrawn(prop.type === "relation" ? valueAsIds(valueAsRead(row, prop), context.bounds.rollup).length : 0);
  const needsPages = prop.type === "relation" || prop.type === "rollup" || prop.type === "formula";
  const pagesById = (needsPages ? context.pagesById : EMPTY_PAGES) as Record<string, Page>;
  const propsByDb = context.propsByDatabaseId as Record<string, DbProperty[]>;
  const sourceProps = (context.propsByDatabaseId[prop.databaseId] ?? EMPTY_PROPERTIES) as DbProperty[];
  const relationTargetDbId =
    prop.type === "relation" ? prop.config?.relationDatabaseId ?? prop.databaseId : undefined;
  const relationProp = sourceProps.find(
    (item) => item.id === prop.config?.rollupRelationPropertyId
  );
  const targetDbId = relationProp?.config?.relationDatabaseId ?? relationProp?.databaseId;
  const targetProps = (targetDbId
    ? context.propsByDatabaseId[targetDbId] ?? EMPTY_PROPERTIES
    : EMPTY_PROPERTIES) as DbProperty[];
  const v = valueAsRead(row, prop);

  // Every database a rollup of rollups reaches, each known once the one
  // before it loads; a formula's, those it reads pages of (formulaRelatedSources.ts).
  const hopDbIds =
    prop.type === "rollup"
      ? rollupHopDatabaseIds(prop, targetProps, propsByDb, context.bounds.rollup).join("\u0000")
      : prop.type === "formula" ? formulaRelatedSources(prop, sourceProps).join("\u0000") : "";
  const requiredSchemaDatabaseIds = useMemo(
    () => collectPropertyValueSchemaDatabaseIds([
      relationTargetDbId,
      prop.type === "rollup" ? targetDbId : undefined,
      ...(hopDbIds ? hopDbIds.split("\u0000") : []),
    ]),
    [prop.type, relationTargetDbId, hopDbIds, targetDbId],
  );

  useEffect(() => {
    context.schemaReadOwner.request(requiredSchemaDatabaseIds);
  }, [
    context.contextIdentity,
    context.schemaReadOwner,
    context.snapshotIdentity,
    requiredSchemaDatabaseIds,
  ]);
  const personValueBounds = {
    maxNodes: context.bounds.rollup.maxPersonNodes,
    maxDepth: context.bounds.rollup.maxPersonDepth,
    maxEntries: context.bounds.rollup.maxPeopleEntries,
  };

  // A page's property list shows a plain value in the page's 14px words,
  // not a card's 12px grey.
  const rowDetail = presentation === "rowDetail";
  const field = rowDetail ? `${styles.cardField} ${styles.rowPropertyFieldValue}` : styles.cardField;

  if (prop.type === "title") {
    // A table's untitled row keeps its icon only when it has one of its own or content (PropertyTextCell).
    const showsIcon = titleIcon === "page" ? Boolean(row.title) || cardShowsPageIcon(row)
      : titleIcon === "own" && hasExplicitPageIcon(pageIconSource(row));
    const titleSpans = rowCellSpans(row, prop.id, row.title);
    return row.title || (titleIcon === "page" && showsIcon) ? (
      <span className={`${styles.cardField} ${styles.titleValue}`}>
        {showsIcon && (
          <span className={styles.titleValueIcon} aria-hidden="true" data-title-icon={titleIcon}>
            <PageIconGlyph page={pageIconSource(row)} size={18} fallback={titleIcon === "page" ? "file" : "none"} />
          </span>
        )}
        {row.title ? <span className={styles.titleValueText} data-search-text {...ownWords()}>{titleSpans
          ? <RichTextCellText spans={titleSpans} interactive={interactive} /> : row.title}</span> : null}
      </span>
    ) : null;
  }

  if (prop.type === "select" || prop.type === "multi_select" || prop.type === "status") {
    const opts = prop.config?.options ?? [];
    const ids = Array.from(new Set(
      (Array.isArray(v) ? v : v ? [v] : []).map(String)
    ));
    if (ids.length === 0) return null;
    return (
      <>
        {ids.map((id) => {
          const o = opts.find((x) => x.id === id);
          return o ? (
            <span key={id} className={styles.chip} style={chipStyle(o.color)} {...ownWords()} data-status-chip={prop.type === "status" ? "" : undefined}>
              <span className={styles.chipText}>{o.name}</span>
            </span>
          ) : null;
        })}
      </>
    );
  }

  if (prop.type === "checkbox") {
    return (
      <span className={styles.cardField} data-checkbox-field>
        <span
          className={styles.cardCheckbox}
          data-checked={v ? "true" : undefined}
          aria-label={v ? t("propValue:checkbox.checked") : t("propValue:checkbox.unchecked")}
        >
        </span>
        {checkboxName ? <span className={styles.cardCheckboxName} {...ownWords()}>{prop.name}</span> : null}
      </span>
    );
  }
  if (prop.type === "number") {
    const property = { config: (prop.config ?? {}) as unknown as Record<string, unknown> };
    return formatNumberForProperty(v, property)
      ? <span className={field}><NumberValueDisplay value={v} property={property} /></span> : null;
  }
  if (prop.type === "relation") {
    const relationIds = valueAsIds(v, context.bounds.rollup);
    const pages = relationIds
      .map((id) => pagesById[id])
      .filter((page): page is Page => !!page && !page.inTrash);
    const loadedPageIds = new Set(pages.map((page) => page.id));
    const unresolvedIds = relatedStillNamed(relationIds, pagesById).filter((id) => !loadedPageIds.has(id));
    const pendingCount = unresolvedIds.filter(
      (id) => !context.hydratedRelationTargetIds.has(id),
    ).length;
    const missingCount = unresolvedIds.length - pendingCount;
    const unseenAt = unseenRelationPlace(relationIds, unreadableRelationIds(relationIds, pagesById, context.hydratedRelationTargetIds), pages);
    if (pages.length === 0 && pendingCount === 0 && missingCount === 0) return null;
    relationWays.current = {
      click(pageId, e) {
        e.stopPropagation();
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        onOpenPage?.(pageId);
      },
      line(pageId, event) {
        event.stopPropagation();
        event.preventDefault();
        if (event.metaKey || event.ctrlKey) window.open(hrefOf(pageId), "_blank", "noopener");
        else openRelated(pageId);
      },
    };
    // Where the value only shows, its pages are links; editable, its press is its picker's (cellReadOnly.ts).
    const link = Boolean(pagesOpen && onOpenPage && (interactive || shownOnly));
    // On a row's page a page is a line pressed as one, for those who only read it too (relatedPageOpen.ts).
    const pressedLine = pagesOpen && presentation === "rowDetail" && !link;
    const chips = pages.length + (unseenAt === null ? 0 : 1);
    return (
      <>
        <span className={styles.relationChips} data-readonly="true">
          {pages.map((page, index) => index >= drawnChips ? null : <Fragment key={page.id}>{index === unseenAt ? <UnseenRelationChip /> : null}
            <ReadonlyRelationChip page={page} href={hrefOf(page.id)}
              line={pressedLine} link={link} ways={relationWays} /></Fragment>)}
          {unseenAt === pages.length ? <UnseenRelationChip /> : null}
          {/* The pages after the first, as a compact card counts them (DatabaseCardValues.module.css). */}
          {chips > 1 ? <span className={styles.relationMore} data-row-relation-more>+{chips - 1}</span> : null}
          {pendingCount > 0 && (
            <span
              className={styles.relationChipSkeleton}
              data-row-relation-loading
              aria-label={t("propValue:relationLoading")}
            />
          )}
          {unseenAt === null && missingCount > 0 && (
            <span
              className={styles.relationMissingChip}
              data-row-relation-missing
              aria-label={t("propValue:relationUnavailable")}
            >
              {t("propValue:unavailable")}
            </span>
          )}
        </span>
      </>
    );
  }
  if (prop.type === "files") {
    const files = normalizeFileAttachments(v);
    // Its chips, a page layout card's tiles in its style or a pinned line's squares (ReadonlyFilesValue).
    return files.length === 0 ? null : <ReadonlyFilesValue files={files} name={prop.name} place={{ pageId: row.id, propertyId: prop.id, workspaceId: row.workspaceId }} />;
  }
  if (prop.type === "rollup") {
    if (prop.config?.rollupRelationPropertyId && !relationProp) {
      return (
        <span className={styles.cardField} data-rollup-broken="relation" aria-label={t("propValue:unavailable")}>
          {t("propValue:unavailable")}
        </span>
      );
    }
    const relatedIds = relationProp ? valueAsIds(row.properties?.[relationProp.id], context.bounds.rollup) : [];
    // Nothing through a database closed to the reader, whose properties never come, nor on a row relating no page while they are awaited.
    if (rollupClosed(prop, context.propsByDatabaseId, sourceProps, row) || relationProp && !targetProps.length && !relatedIds.length) return null;
    if (unreadableRelationIds(relatedIds, pagesById, context.hydratedRelationTargetIds).length > 0) return <span className={styles.cardField} data-rollup-no-access>{t("propValue:noAccess")}</span>;
    if (computedWaits(row, prop, context.propsByDatabaseId, coming, context.bounds.rollup)) return <span className={styles.cardField}><ComputedWaitMark /></span>;
    const target = targetProps.find((property) => property.id === prop.config?.rollupTargetPropertyId);
    // Pages shown as they are are those pages, as a relation's on a
    // card, each a link to its page where a value's links open
    // (RollupPageLinks); until each is loaded, words.
    const rolledFunction = rollupShownFunction(prop.config) ?? "show_original";
    const rolledIds = relationProp && (rolledFunction === "show_original" || rolledFunction === "show_unique")
      ? rolledUpPageIds(row, relationProp, target, pagesById, context.bounds.rollup) : null;
    const rolledPages = (rolledIds ? rolledFunction === "show_unique" ? [...new Set(rolledIds)] : rolledIds : [])
      .flatMap((id) => pagesById[id] ? [pagesById[id]] : []);
    if (rolledIds?.length && rolledPages.length === rolledIds.length) return (
      <RollupPageLinks pages={rolledPages} readonly asText={!linksOpen && !onOpenPage && !rowDetail}
        onOpenPage={onOpenPage} />
    );
    const chips = rollupOptionValues(row, prop, relationProp, target, pagesById, context.bounds.rollup);
    if (chips) return <>{chips.map(({ key, option, status }) => (
      <span key={key} className={styles.chip} style={chipStyle(option.color)} {...ownWords()} data-status-chip={status ? "" : undefined} data-rollup-option>
        <span className={styles.chipText}>{option.name}</span></span>
    ))}</>;
    // People shown as they are are drawn as a person property's.
    const people = rollupPeople(row, prop, relationProp, target, pagesById, context.bounds.rollup);
    if (people) return <PersonValues ids={people} currentUserId={context.userId} />;
    // Checkboxes shown as they are are their boxes.
    const checks = rollupMayShowCheckboxes(targetProps, prop) ? evaluateRollupCheckboxes({
      row, prop, sourceProps, targetProps, pagesById, propsByDb, bounds: context.bounds,
    }) : null;
    // A share it doesn't count is empty on a card, though a table and a page
    // show its boxes.
    const shownFunction = rollupShownFunction(prop.config);
    if (checks && !rowDetail && (shownFunction === "percent_empty" || shownFunction === "percent_not_empty")) return null;
    if (checks) return <span className={styles.cardField} data-rollup-checks>{checks.map((checked, index) => (
      <span key={index} className={styles.cardCheckbox} data-checked={checked ? "true" : undefined}
        aria-label={checked ? t("propValue:checkbox.checked") : t("propValue:checkbox.unchecked")}>
      </span>
    ))}</span>;
    const text = rollupShownText(prop.config?.rollupFunction, evaluateRollupWithComputedDisplay({
      row,
      prop,
      sourceProps,
      targetProps,
      pagesById,
      propsByDb,
      bounds: context.bounds,
    }));
    const targetProperty = targetProps.find(property => property.id === prop.config?.rollupTargetPropertyId);
    const presentation = targetProperty ? rollupFormatProperty(targetProperty, targetProps, propsByDb) : undefined;
    const value = rollupNumberText(prop.config?.rollupFunction, text, presentation, context.bounds.rollup);
    const shown = rollupNumberShown(prop, text, presentation);
    if (shown) return <span className={field}><NumberValueDisplay value={shown.value} property={{ config: shown.config }} /></span>;
    return value ? <span className={field}>{rollupGivesNumber(prop.config?.rollupFunction, targetProperty, prop.config) ? <span data-number-text>{value}</span>
      : <ReadOwnWay>{value}</ReadOwnWay>}</span> : null;
  }
  if (prop.type === "formula") {
    if (!formulaRelatedReady(row, prop, sourceProps, { propsByDb, pagesById, hydrated: context.hydratedRelationTargetIds, bounds: context.bounds.rollup })) return null; // Not worked out without the pages it reads.
    if (computedWaits(row, prop, context.propsByDatabaseId, coming, context.bounds.rollup)) return <span className={styles.cardField}><ComputedWaitMark /></span>;
    const ran = evaluateFormulaRun({ row, prop, props: sourceProps, pagesById, propsByDb, bounds: context.bounds });
    // One reading itself, by itself or through other formulas, says so on every page (FormulaErrorValue).
    if (ran.run?.key === "cycle") return <span className={styles.cardField}><FormulaErrorValue /></span>;
    const display = formulaDisplay(row, prop, context.bounds, untitledPageDisplayTitle("page"), () => ran.value);
    if (display.checked !== undefined) {
      return (
        <span className={styles.cardField}>
          <span className={styles.cardCheckbox} data-checked={display.checked ? "true" : undefined}
            aria-label={display.checked ? t("propValue:checkbox.checked") : t("propValue:checkbox.unchecked")} />
        </span>
      );
    }
    // A list of true or false alone, a box each, as a rollup's.
    if (display.checks) return <span className={styles.cardField} data-formula-checks>{display.checks.map((checked, index) => (
      <span key={index} className={styles.cardCheckbox} data-checked={checked ? "true" : undefined}
        aria-label={checked ? t("propValue:checkbox.checked") : t("propValue:checkbox.unchecked")}>
      </span>
    ))}</span>;
    // People alone show as a person property's, pages alone as a relation's.
    if (display.people?.length) return <PersonValues ids={display.people} currentUserId={context.userId} />;
    const formulaPages = (display.pages ?? []).flatMap((id) => pagesById[id] ? [pagesById[id]] : []);
    if (display.pages?.length && formulaPages.length === display.pages.length) return (
      <RollupPageLinks pages={formulaPages} readonly asText={!linksOpen && !onOpenPage && !rowDetail}
        onOpenPage={onOpenPage} />
    );
    if (!display.text) return null;
    return (
      <span className={field}>
        {display.number !== undefined ? <NumberValueDisplay value={display.number} property={{ config: (prop.config ?? {}) as Record<string, unknown> }} />
          : display.spans ? <ReadOwnWay><RichTextCellText spans={display.spans} interactive={interactive} /></ReadOwnWay>
            : display.numeric ? <span data-number-text>{display.text}</span> : <ReadOwnWay>{display.text}</ReadOwnWay>}
      </span>
    );
  }
  if (prop.type === "date") return <CardDateValue value={v} prop={prop} className={field} />;
  if (prop.type === "person") {
    const people = Array.from(new Set(normalizePersonIds(v, personValueBounds)));
    if (people.length === 0) return null;
    return <PersonValues ids={people} currentUserId={context.userId} />;
  }
  if (prop.type === "created_time") {
    return row.createdAt ? (
      <span className={field}>{formatTimestampForProperty(row.createdAt, prop)}</span>
    ) : null;
  }
  if (prop.type === "last_edited_time") {
    return row.updatedAt ? (
      <span className={field}>{formatTimestampForProperty(row.updatedAt, prop)}</span>
    ) : null;
  }
  if (prop.type === "created_by" || prop.type === "last_edited_by") {
    const people = normalizePersonIds(
      prop.type === "created_by" ? row.createdBy : row.lastEditedBy,
      personValueBounds,
    );
    if (people.length === 0) return null;
    return <PersonValues ids={people.slice(0, 1)} currentUserId={context.userId} />;
  }
  if (prop.type === "url" || prop.type === "email" || prop.type === "phone") {
    const text = v == null ? "" : String(v).trim();
    if (!text) return null;
    const link = propertyLink(prop.type, text);
    // A URL short reads its address and, dimmed, what follows (urlDisplay.ts).
    const { host, path } = prop.type === "url" && !urlDisplay.full ? shortUrlParts(text) : { host: text, path: "" };
    const shown = host + path;
    const words = path ? <>{host}<span className={styles.urlPath}>{path}</span></> : shown;
    // The value is the link, inline over a faint line, as a table's; on a card
    // it opens the link, not the card. A URL that holds no link reads as plain
    // text (propertyLinks.ts).
    return (
      <span className={`${field} ${styles.cardLinkField}`} title={shown !== text ? text : undefined} {...ownWords(presentation === "card" ? "ltrCell" : "ltr")}>
        {linksOpen && link?.href ? (
          <a
            className={styles.cardLink}
            href={link.href}
            target={prop.type === "url" ? "_blank" : undefined}
            rel="noreferrer noopener"
            onClick={(e) => e.stopPropagation()}
            onAuxClick={(e) => e.stopPropagation()}
          >
            {words}
          </a>
        ) : <span className={link ? styles.cardLink : undefined}>{words}</span>}
      </span>
    );
  }

  if (prop.type === "rich_text") {
    const text = v == null ? "" : String(v);
    if (!text) return null;
    const className =
      presentation === "rowDetail"
        ? `${styles.cardField} ${styles.rowPropertyTextValue}`
        : styles.cardField;
    const spans = rowCellSpans(row, prop.id, text);
    return (
      <span className={className} data-row-property-text={presentation === "rowDetail" ? "true" : undefined} {...ownWords(presentation === "card" ? "cell" : "words")}>
        <span data-own-words-line="">{spans ? <RichTextCellText spans={spans} interactive={interactive} /> : text}</span>
      </span>
    );
  }

  if (prop.type === "button") {
    // A database button shows its own name: the one its automation's head gave it, else its property's.
    const label = databaseButtonLabel(prop);
    return label ? <span className={styles.cardField} data-structured-property="button">{label}</span> : null;
  }

  if (prop.type === "unique_id") {
    return <span className={`${styles.cardField} ${styles.uniqueIdValue}`} {...uniqueIdAwaitedAttributes(prop, v)}>{uniqueIdText(prop, v)}</span>;
  }

  if (prop.type === "place") {
    const text = placePropertySummary(v);
    return text ? (
      <span className={styles.cardField} data-structured-property="place">{text}</span>
    ) : null;
  }

  if (prop.type === "verification") return <VerificationValue value={v} marked={rowDetail || presentation === "cell"} />;

  if (prop.type === "location" || prop.type === "last_visited_time") {
    const text = runtimeOwnedPropertySummary(prop.type, v);
    return text ? (
      <span className={styles.cardField} data-structured-property={prop.type}>{text}</span>
    ) : null;
  }

  if (v == null || v === "") return null;
  return <span className={styles.cardField}>{String(v)}</span>;
}
