"use client";
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { SwitchMark } from "@/components/Switch";
import { SettingInfoTip } from "../IconTipButton";
import { ArrowUpRightIcon, LinkedViewIcon } from "@/icons/leafen";
import { ArrowsExpandHorizontal, DotsHorizontal, NumbersIcon } from "../icons";
import { RelationCreationHead } from "./RelationCreationHead";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import { DataSourceMark } from "./DataSourceMark";
import { RelationCreateTargetRow } from "./RelationCreateTargetRow";
import { scrollOpenerUpForPanel } from "@/lib/openerScroll";
import { MenuSelect } from "./MenuSelect";
import { PropertySettingButton } from "./PropertySettingRow";
import { relationCreationPlace } from "./relationCreationPlace";
import { databaseToolbarOf } from "./useDatabaseToolbarController";
import { useDockedPanelTop } from "./useDockedPanelTop";
import { useSettingsPlaceWindow } from "./relationSettingsPlace";
import { SearchClearButton } from "../PageActionSearch";
import { useRelationCreation, type RelationCreationAsk } from "./useRelationCreation";
import styles from "./RelationPropertyCreationDialog.module.css";
import dockColumn from "./dockedPanelColumn.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { PanelGuideLink } from "@/components/GuideHelp";

export type { RelationPropertyCreationContext, RelationPropertyCreationSnapshot } from "./useRelationCreation";

/** Which database a new relation is to, then its name, limit and related property, in a computer's window (useRelationCreation). */
export function RelationPropertyCreationDialog({ anchor, onBack, onCancel, ...ask }: RelationCreationAsk & {
  /** What it was opened from, inside the database or its settings: where it opens follows (relationCreationPlace). */
  anchor?: HTMLElement | null;
  /** Opened from a screen of the view settings: the head's "←", back to that screen. */
  onBack?: () => void;
  /** Put away: by the keys, or by a press. */
  onCancel: (byKeys: boolean) => void;
}) {
  const { t } = useTranslation(["propertyTypeConfig", "rowProperties", "databaseView"]);
  const { phone } = useSidebarLayout(true);
  const ownPage = useDatabaseOwnPage();
  const [where] = useState(() => relationCreationPlace(anchor, phone, ownPage));
  const {
    busy, create, search, setSearch, shownDatabases, more, showMore, none, targetDatabase, targetDatabaseId, self, targetName, returnTarget, chooseTarget,
    returnToTargets, propertyName, setPropertyName, limitOne, setLimitOne, twoWay, setTwoWay, reciprocalName, setReciprocalName, reciprocalDefault,
  } = useRelationCreation(ask);
  const { context, databaseId } = ask;
  const busyRef = useRef(false);
  busyRef.current = busy;
  const searchRef = useRef<HTMLInputElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const relatedRef = useRef<HTMLInputElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  const cancel = (byKeys = false) => { if (!busyRef.current) onCancel(byKeys); };
  // Over the screen it is a modal layer over the property menu: Escape
  // cancels it, and only it, unless it is creating. In a database's place it
  // is that place's window, which a press elsewhere closes as well.
  const popover = where.kind === "popover";
  useSettingsPlaceWindow(where.kind === "modal" || where.holder ? null : where.kind === "docked" ? where.dock?.current ?? null
    : !where.bare && anchor ? databaseToolbarOf(anchor) : null, cancel);
  // From an inline database low on the page it brings the bar up first: the
  // view settings' rule (openerScroll.ts).
  useEffect(() => {
    if (where.kind !== "popover" || where.holder || !anchor) return;
    const frame = window.requestAnimationFrame(() => scrollOpenerUpForPanel(
      databaseToolbarOf(anchor)?.querySelector<HTMLElement>("[data-database-settings-trigger]") ?? null, dialogRef.current?.scrollHeight ?? 0));
    return () => window.cancelAnimationFrame(frame);
    // Once, where it opened.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [where]);
  const placement = usePopoverPlacement(dialogRef, popover ? where.request : null, [where], undefined, {
    kind: "picker", restoreFocus: false, onEscape: () => cancel(true), onOutsidePress: () => cancel(),
    // Its limit's choices open over it.
    inside: () => [...document.querySelectorAll("[data-notion-select-menu]")],
  });
  const { zIndex } = useOverlayLayer(!popover, { kind: "dialog", ref: dialogRef, modal: where.kind === "modal",
    modalOwned: () => [dialogRef.current?.parentElement], onEscape: () => cancel(true) });
  const dockTop = useDockedPanelTop(where.kind === "docked" ? where.dock : undefined, where.kind === "docked" && Boolean(where.dock), dialogRef, "once");
  // In the settings' place the settings wait under it; a database's own page
  // narrows beside it, as beside its settings panel.
  useEffect(() => {
    const holder = where.kind === "modal" ? undefined : where.holder;
    if (holder) {
      holder.dataset.relationCreating = "true";
      return () => { delete holder.dataset.relationCreating; };
    }
    if (where.kind !== "docked") return;
    const root = document.documentElement;
    root.dataset.databaseViewSettingsOpen = "true";
    return () => { delete root.dataset.databaseViewSettingsOpen; };
  }, [where]);
  const pairTip = t(self ? "propertyTypeConfig:relatedPropertyTip" : "propertyTypeConfig:twoWayRelationTip");
  // What is typed as the window opens or its database is picked goes into the field it brings (focusOpenedField).
  useEffect(() => focusOpenedField(() => targetDatabaseId && targetDatabase ? nameRef.current : searchRef.current),
    [targetDatabase, targetDatabaseId]);
  // The switch turned on hands the typing to the related property's name: "관련된 속성 추가하기" switched on,
  // what is typed goes into the related property's name.
  useEffect(() => { if (twoWay) relatedRef.current?.focus(); }, [twoWay]);

  if (typeof document === "undefined") return null;

  const enterCreates = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (!fieldEnter(event)) return;
    event.preventDefault();
    void create();
  };
  const style: CSSProperties | undefined = where.kind === "popover" ? popoverPlacementStyle(placement)
    : where.kind === "docked" ? { zIndex, ...(dockTop === null ? {} : { top: `max(var(--page-panel-top, var(--topbar-height)), ${dockTop}px)` }) }
    : undefined;
  const dialog = (
    <div
      ref={dialogRef}
      className={`${styles.relationCreateDialog} ${where.kind === "docked" ? dockColumn.column : ""}`}
      role="dialog"
      aria-modal={where.kind === "modal" ? "true" : undefined}
      aria-label={t("propertyTypeConfig:createRelationProperty")}
      data-place={where.kind}
      style={style}
    >
      {where.kind === "popover" && where.bare ? null : (
        <RelationCreationHead title={t(targetDatabase ? "propertyTypeConfig:newRelation" : "propertyTypeConfig:relationTarget")}
          busy={busy} onCancel={onCancel} onBack={!targetDatabase && returnTarget ? () => chooseTarget(returnTarget, true) : onBack} />
      )}

      {!targetDatabase ? (
        <>
          <div className={styles.relationCreateFieldRow}>
            <label className={styles.relationCreateBox}>
              <input
                ref={searchRef} value={search}
                aria-label={t("propertyTypeConfig:connectDataSource")} placeholder={t("propertyTypeConfig:connectDataSource")}
                maxLength={context.bounds.maxSearchCharacters}
                onChange={(event) => setSearch(event.target.value)}
              />
              <SearchClearButton value={search} inputRef={searchRef} onClear={() => setSearch("")} />
            </label>
          </div>
          <div className={styles.relationCreateTargets} role="group" aria-label={t("propertyTypeConfig:existingDataSources")}>
            <div className={styles.relationCreateSection}>{t("propertyTypeConfig:existingDataSources")}</div>
            {shownDatabases.map((database) => (
              <RelationCreateTargetRow key={database.id} database={database} own={database.id === databaseId} onChoose={chooseTarget} />
            ))}
            {more > 0 && (
              <button type="button" className={styles.relationCreateMore} onClick={showMore}>
                <DotsHorizontal size="regular" aria-hidden="true" />
                <span>{t("databaseView:showMoreDataSources", { count: more })}</span>
              </button>
            )}
            {none && (
              <div className={styles.relationCreateEmpty}>
                {t("propertyTypeConfig:noDatabasesFound")}
              </div>
            )}
          </div>
        </>
      ) : (
        <>
          {/* "새 관계형": the name, then a row each for the database,
              the limit and the related property's switch, which names it
              under itself. */}
          <div className={styles.relationCreateFieldRow}>
            <label className={styles.relationCreateBox}>
              <input
                ref={nameRef}
                value={propertyName}
                aria-label={t("propertyTypeConfig:propertyName")}
                disabled={busy}
                maxLength={context.bounds.maxNameCharacters}
                onChange={(event) => setPropertyName(event.target.value)}
                onKeyDown={enterCreates}
              />
            </label>
          </div>
          <div className={styles.relationCreateRows}>
            {/* The rows as the relation's own settings draw them (PropertyRelationConfig.tsx). */}
            <PropertySettingButton
              className={styles.relationCreateRow}
              label={t("propertyTypeConfig:relationTarget")}
              icon={<LinkedViewIcon size="small" />}
              valueIcon={self || !targetDatabase ? undefined : <DataSourceMark source={targetDatabase.mark ?? {}} />}
              value={targetName}
              disabled={busy}
              onClick={() => returnToTargets()}
            />
            <MenuSelect
              ariaLabel={t("propertyTypeConfig:relationLimit")}
              settingLabel={t("propertyTypeConfig:relationLimit")}
              settingIcon={<NumbersIcon size="regular" />}
              buttonClassName={styles.relationCreateRow}
              menuClassName={styles.relationCreateLimitMenu}
              value={limitOne ? "one" : "none"}
              disabled={busy}
              options={[
                { value: "one", label: t("propertyTypeConfig:relationLimitOne") },
                { value: "none", label: t("propertyTypeConfig:relationLimitNone") },
              ]}
              onChange={(value) => setLimitOne(value === "one")}
            />
            <button
              type="button"
              role="switch"
              aria-checked={twoWay}
              className={styles.relationCreateSwitch}
              disabled={busy}
              onClick={() => setTwoWay((on) => !on)}
            >
              {/* "↔ 양방향 관계형 ⓘ" to another database, "↗ 관련된 속성 추가하기 ⓘ" to its own, each ⓘ saying what it
                  shows. */}
              <span className={styles.relationCreateSwitchIcon} aria-hidden="true">
                {self ? <ArrowUpRightIcon size="small" /> : <ArrowsExpandHorizontal size="small" />}</span>
              <span className={styles.relationCreateLabel} data-setting-name>
                {t(self ? "propertyTypeConfig:twoWayRelation" : "propertyTypeConfig:twoWayRelationSetting")}
                <SettingInfoTip label={pairTip} className={styles.relationCreateTip} />
              </span>
              <SwitchMark on={twoWay} />
            </button>
          </div>
          {twoWay && (
            <label className={styles.relationCreateRelated}>
              <span>{t("propertyTypeConfig:relatedPropertyName")}</span>
              <span className={styles.relationCreateBox}>
                <input
                  ref={relatedRef}
                  value={reciprocalName}
                  placeholder={reciprocalDefault}
                  aria-label={t("propertyTypeConfig:relatedPropertyName")}
                  disabled={busy}
                  maxLength={context.bounds.maxNameCharacters}
                  onChange={(event) => setReciprocalName(event.target.value)}
                  onKeyDown={enterCreates}
                />
              </span>
            </label>
          )}
          <div className={styles.relationCreateActions}>
            <button type="button" className={styles.relationCreateSubmit} disabled={busy || !propertyName.trim()} onClick={() => void create()}>
              {t("propertyTypeConfig:addRelation")}
            </button>
          </div>
          {/* The guide's "관계형 사용법" under the button, with no line, in the window's grey. */}
          <PanelGuideLink place="relations" className={styles.relationCreateGuide} />
        </>
      )}
    </div>
  );

  return createPortal(
    where.kind === "modal" ? (
      <div className={styles.relationCreateOverlay} style={{ zIndex }}>
        <Backdrop
          className={styles.relationCreateBackdrop}
          disabled={busy}
          onClick={() => onCancel(false)}
        />
        {dialog}
      </div>
    ) : dialog,
    document.body,
  );
}
