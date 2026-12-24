import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronRight, FileText, MoveIcon, TableIcon } from "@/icons/leafen";
import styles from "../RowMenu.module.css";
import type { DatabaseRowMoveTarget } from "./DatabaseRowMenu";
import { useDatabaseRowMoveTargets, type DatabaseRowMoveTargetSearch } from "./useDatabaseRowMoveTargets";
import { NativeActionMenuItem, NativeMenuHeader, NativeMenuSection } from "@/lib/nativeActionMenu";
import { PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { PhoneSheetNoResults } from "@/components/shell/PhoneSheetNoResults";
import { MovePhoneSearch } from "@/components/MovePhoneSearch";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { plainTitleOf, titleWithClosedMentions } from "@/lib/closedMentions";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import type { DimmedRowTip } from "@/lib/dimmedRowTips";

const targetKey = (target: DatabaseRowMoveTarget) => `${target.kind ?? "database"}:${target.id}`;

/**
 * A database row menu's "옮기기" and, where the row is neither read nor in a
 * view to open the pages' move with (DatabaseRowMovePopover), the places it
 * lists under it: the databases on the row's page, then the workspace's
 * databases and pages that match what is typed.
 */
export function DatabaseRowMoveSubmenu({ busy, disabled, tip, hint, moveTargets, searchMoveTargets, onMove, onOpen }: {
  busy: boolean;
  disabled: boolean;
  /** Why it is dimmed, in the tip beside it (usePageMenuDimmedTips, dimmedRowTips.ts). */
  tip?: DimmedRowTip;
  /** The key that moves the row, shown in place of the arrow. */
  hint?: string;
  moveTargets: DatabaseRowMoveTarget[];
  searchMoveTargets?: DatabaseRowMoveTargetSearch;
  onMove: (target: DatabaseRowMoveTarget) => Promise<void>;
  /** Opens the pages' move popover instead (DatabaseRowMovePopover). */
  onOpen?: () => void;
}) {
  const { t } = useTranslation(["rowMenu", "databaseView"]);
  const [open, setOpen] = useState(false);
  const moveList = useDatabaseRowMoveTargets(moveTargets, searchMoveTargets, open);
  return (
    <>
      <NativeActionMenuItem
        type="button"
        className={styles.item}
        data-menu-item
        role="menuitem"
        {...tip}
        disabled={disabled || busy || (!onOpen && moveTargets.length === 0 && !searchMoveTargets)}
        aria-expanded={onOpen ? undefined : open}
        onClick={() => {
          if (onOpen) { onOpen(); return; }
          setOpen((current) => !current);
        }}
      >
        <MoveIcon size="regular" aria-hidden="true" />
        <span>{t("actions.moveTo")}</span>
        {hint
          ? <span className={styles.itemHint}>{hint}</span>
          : <ChevronRight className={styles.menuDisclosure} data-open={open ? "true" : undefined} size="small" aria-hidden="true" />}
      </NativeActionMenuItem>
      {open && (
        <NativeMenuSection className={styles.compactSubmenu} aria-label={t("actions.moveTo")}>
          {searchMoveTargets && (
            <NativeMenuHeader><input data-native-menu-search className={styles.moveSearch} value={moveList.query} autoFocus={fieldFocusOnOpen()}
              aria-label={t("moveSearch")} placeholder={t("moveSearch")}
              onChange={(event) => moveList.setQuery(event.currentTarget.value)} /></NativeMenuHeader>
          )}
          {moveList.targets.map((target) => (
            <NativeActionMenuItem
              key={targetKey(target)}
              type="button"
              className={styles.subItem}
              data-menu-item
              data-row-move-target={target.kind ?? "database"}
              role="menuitem"
              disabled={busy}
              onClick={() => void onMove(target)}
            >
              {target.kind === "page"
                ? <FileText size="small" aria-hidden="true" />
                : <TableIcon size="small" aria-hidden="true" />}
              <span>{plainTitleOf(target) || untitledPageDisplayTitle(target.kind === "page" ? undefined : "database")}</span>
            </NativeActionMenuItem>
          ))}
          {searchMoveTargets && moveList.targets.length === 0 && (
            <NativeMenuHeader className={styles.subItem} role="status">{t("databaseView:noSearchResults")}</NativeMenuHeader>
          )}
        </NativeMenuSection>
      )}
    </>
  );
}

/**
 * "옮기기" on a phone where the row is neither read nor in a view to move as
 * the pages' move does (DatabaseRowMovePopover), in a sheet of that one's
 * kind (RowMenuPhoneSheet): a search over the places a row may go, a row
 * each.
 */
export function DatabaseRowMovePhoneList({ busy, moveTargets, searchMoveTargets, onMove, onDone }: {
  busy: boolean;
  moveTargets: DatabaseRowMoveTarget[];
  searchMoveTargets?: DatabaseRowMoveTargetSearch;
  onMove: (target: DatabaseRowMoveTarget) => Promise<void>;
  onDone: () => void;
}) {
  const { t } = useTranslation(["rowMenu", "databaseView", "moveToDialog"]);
  const moveList = useDatabaseRowMoveTargets(moveTargets, searchMoveTargets, true);
  return <>
    {searchMoveTargets ? <MovePhoneSearch value={moveList.query} label={t("moveToDialog:search.label")} placeholder={t("moveToDialog:search.placeholder")}
      onValueChange={moveList.setQuery} /> : null}
    {searchMoveTargets && moveList.targets.length === 0 ? <PhoneSheetNoResults>{t("databaseView:noSearchResults")}</PhoneSheetNoResults> : (
      <PhoneSheetGroup>
        {moveList.targets.map((target) => (
          <PhoneSheetRow key={targetKey(target)} more={false} disabled={busy}
            data={{ "data-row-move-target": target.kind ?? "database" }}
            icon={target.kind === "page" ? <FileText size="regular" aria-hidden="true" /> : <TableIcon size="regular" aria-hidden="true" />}
            label={titleWithClosedMentions(target.title) || untitledPageDisplayTitle(target.kind === "page" ? undefined : "database")}
            onPress={() => { onDone(); void onMove(target); }} />
        ))}
      </PhoneSheetGroup>
    )}
  </>;
}
