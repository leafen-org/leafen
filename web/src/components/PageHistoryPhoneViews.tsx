import { useContext, useEffect, useState } from "react";
import type { GraphView } from "@/contentGraph";
import { ArrowUpRightIcon, ChevronDown, FilterIcon, Plus, Search, SlidersIcon } from "@/icons/leafen";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import { databaseViewLabels } from "./database/databaseViewLabels";
import { NOTION_2023_VIEW_TYPES, viewDisplayName } from "./database/databaseViewShared";
import { DatabaseViewPicker } from "./database/DatabaseViewPicker";
import { PhoneAddViewSheet, PhoneDatabaseActionsSheet, PhoneViewListSheet } from "./database/DatabaseViewPhoneSheets";
import type { DatabaseViewAction } from "./database/DatabaseTabMenus";
import tabStyles from "./database/DatabaseViewTabs.module.css";
import { pageHistoryDrawsKind } from "./PageHistoryDatabaseKinds";
import { PageHistoryRowOpen } from "./PageHistoryRowOpen";
import { addPageHistoryView, dropPageHistoryViews, useShownTab } from "./pageHistoryShownTab";
import styles from "./PageHistoryPhoneViews.module.css";

/**
 * A version's database's views on a phone, as the database's own there: the
 * one shown as a pill ending in "⌄", which opens the sheet of the version's
 * views, the one shown ticked, with nothing to add or change; choosing one
 * closes the sheet and shows the version by it.
 */
export function PageHistoryPhoneViews({ views, shown, onChoose }: {
  views: readonly GraphView[];
  shown: GraphView;
  onChoose: (view: GraphView) => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <DatabaseViewPicker view={shown} name={viewDisplayName(shown)} phone wiki={false} open={open} onOpen={() => setOpen(true)} />
      {open ? <PhoneViewListSheet views={views} activeId={shown.id} onClose={() => setOpen(false)}
        onSelect={(view) => { setOpen(false); onChoose(view); }} /> : null}
    </>
  );
}

/** The layouts a version can be drawn by, as "새 보기 추가" lists them. */
const ADDED_VIEW_TYPES = NOTION_2023_VIEW_TYPES.map(({ type }) => type).filter((type) => type === "table" || pageHistoryDrawsKind({ type }));

/**
 * The "⌄" beside a version's database's name on a phone, where the
 * database's own is: its sheet draws the version by another layout
 * (addPageHistoryView) or opens the database as it is now behind the history.
 * Nothing of the database changes from a version, so its other actions, and
 * "새 데이터 소스", aren't there.
 */
export function PageHistoryPhoneActions({ database, pageId }: { database: PageHistoryDatabase; pageId: string }) {
  const labels = databaseViewLabels();
  const openPage = useContext(PageHistoryRowOpen);
  const { source } = useShownTab(database);
  const [sheet, setSheet] = useState<"actions" | "add" | null>(null);
  const close = () => setSheet(null);
  const { blockId } = database;
  useEffect(() => () => dropPageHistoryViews(blockId), [blockId]);
  const actions: DatabaseViewAction[] = [
    { line: "add", id: "add", label: labels.addNewView, icon: <Plus size="small" />, act: () => setSheet("add") },
    { line: "full", id: "database", label: labels.viewDatabase, icon: <ArrowUpRightIcon size="small" />,
      act: () => { close(); openPage?.(inlineDatabaseFullPageHref(pageId, blockId)); } },
  ];
  return (
    <>
      <span className={`${tabStyles.viewTitleTools} ${styles.actions}`} data-phone="true" data-history-database-actions>
        <button type="button" className={tabStyles.viewTitleTool} aria-label={labels.collectionActions} aria-haspopup="dialog"
          aria-expanded={sheet !== null} onClick={() => setSheet("actions")}>
          <ChevronDown size="small" />
        </button>
      </span>
      {sheet === "actions" ? <PhoneDatabaseActionsSheet actions={actions} onClose={close} />
        : sheet === "add" ? <PhoneAddViewSheet types={ADDED_VIEW_TYPES} onClose={close} onCreate={(type) => {
          close();
          addPageHistoryView(database, { name: labels.viewTypes[type], type, dataSourceId: source?.dataSourceId ?? database.dataSourceId });
        }} /> : null}
    </>
  );
}

/** The tools beside a version's views on a phone, those the database's own keep there, answering nothing. */
export function PageHistoryPhoneTools() {
  return (
    <span className={styles.tools} aria-hidden="true" data-history-database-tools>
      <Search size="regular" />
      <FilterIcon size="regular" />
      <SlidersIcon size="regular" />
    </span>
  );
}
