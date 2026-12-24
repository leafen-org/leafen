import type { ReactNode } from "react";
import { SwitchMark } from "@/components/Switch";
import { ArrowUpRightIcon, CheckIcon, ImageAlignIcon, TableHeaderColumnIcon, TableHeaderRowIcon } from "@/icons/leafen";
import type { KeyboardShortcutId } from "@/lib/keyboardShortcuts";
import { TEXT_DIRECTIONS } from "@/lib/textDirection";
import type { BlockActionMenuProps, BlockMenuAction } from "./blockActionMenuItems";
import { ACTION_ICONS } from "./blockActionMenuIcons";
import { IMAGE_MORE_ICONS } from "./blockActionMenuImageRows";
import type { BlockMenuFoundRow, BlockMenuRowName } from "./blockMenuOrder";
import { blockMenuActionSearchNames, blockMenuFound } from "./blockMenuSearch";
import styles from "./editorStyles.generated.module.css";

type Words = (key: string) => string;

/** A simple table's header row and column, each with its switch: in its menu, and found by the menu's search. */
export function tableHeaderRows(table: NonNullable<BlockActionMenuProps["table"]>, t: Words): BlockMenuFoundRow[] {
  const row = (id: "header-row" | "header-column", title: string, en: string, on: boolean, run: () => void, icon: ReactNode): BlockMenuFoundRow => ({
    id, title, en, run, attributes: { role: "menuitemcheckbox", "aria-checked": on, "data-table-header": id },
    content: (labelProps) => <><span aria-hidden="true">{icon}</span><span {...labelProps}>{title}</span><SwitchMark on={on} className={styles.menuSwitch} /></>,
  });
  return [
    row("header-row", t("blockHandle:menu.headerRow"), "header row", table.headerRow, table.onToggleHeaderRow, <TableHeaderRowIcon size="regular" />),
    row("header-column", t("blockHandle:menu.headerColumn"), "header column", table.headerColumn, table.onToggleHeaderColumn, <TableHeaderColumnIcon size="regular" />),
  ];
}

/**
 * The rows one kind of block has in its menu, as the menu's search finds
 * them: a table's header switches, a picture's link and alt text, a page
 * link's ways to open, a synced block's. Every row the menu shows is found by
 * the name it shows; one added to a menu goes here too, unless the search
 * lists it itself (blockActionMenuItems).
 */
export function ownFoundRows(props: BlockActionMenuProps, t: Words, keysFor: (id: KeyboardShortcutId) => string | undefined, touch: boolean): BlockMenuFoundRow[] {
  const { table, emptyImage, image, openPage, syncedBlock, onSyncedBlock, onUnsyncAll, onDuplicateWithoutContent, onInsertBelow, database } = props;
  const marked = (action: BlockMenuFoundRow, icon: ReactNode): BlockMenuFoundRow => ({ ...action,
    content: (labelProps) => <><span aria-hidden="true">{icon}</span><span {...labelProps}>{action.title}</span></> });
  const link = emptyImage ?? image;
  return [
    ...(table ? tableHeaderRows(table, t) : []),
    ...(link ? [{ id: "imageLink" as const, title: t(image?.link ? "blockHandle:media.editImageLink" : "blockHandle:media.addImageLink"),
      en: image?.link ? "edit image link" : "add link to image", run: link.onEditLink, shortcut: "imageLink" as const }] : []),
    ...(image ? [marked({ id: "altText", title: t("blockHandle:media.altText"), en: "alt text", run: () => image.onEditAltText() }, IMAGE_MORE_ICONS.altText)] : []),
    ...(image?.link ? [marked({ id: "open-link", title: t("blockHandle:media.openLink"), en: "open link", run: image.onOpenLink }, <ArrowUpRightIcon size="regular" />)] : []),
    ...(openPage ? [
      { id: "open-tab" as const, title: t("blockHandle:database.openInNewTab"), en: "open in new tab", run: openPage.onNewTab, hint: keysFor("openInNewTab") },
      ...(openPage.onFullPage ? [{ id: "open-full" as const, title: t("databaseView:openAsFullPage"), en: "open as full page", run: openPage.onFullPage }] : []),
      { id: "open-side" as const, title: t("blockHandle:database.openInSidePeek"), en: "open in side peek", run: openPage.onSidePeek },
    ] : []),
    ...(syncedBlock === "copy" && onUnsyncAll ? [{ id: "unsync-all" as const, title: t("blockHandle:menu.unsyncAllSyncedBlocks"), en: "unsync all", run: onUnsyncAll, shortcut: "unsyncAllSynced" as const }] : []),
    ...(syncedBlock === "unsync" && onSyncedBlock ? [{ id: "synced" as const, title: t("blockHandle:menu.unsyncSyncedBlock"), en: "unsync", run: onSyncedBlock, shortcut: "unsyncAllSynced" as const }] : []),
    ...(onDuplicateWithoutContent && !database?.structureLocked ? [{ id: "duplicate-empty" as const, title: t("blockHandle:menu.duplicateWithoutContent"), en: "duplicate without content", run: onDuplicateWithoutContent }] : []),
    ...(touch && onInsertBelow ? [{ id: "insert-below" as const, title: t("blockHandle:menu.insertBelow"), en: "insert below", run: onInsertBelow }] : []),
  ];
}

type Listed = { best: number; list(): void };

/**
 * What a query finds in the lists the menu opens beside it — an alignment, a
 * text's direction, a list's format —, under each list's name, the block's
 * own checked: by a choice's name, or every one by the list's.
 */
export function foundListChoices(query: string, { image, file, direction, listFormat }: BlockActionMenuProps, t: Words,
  add: (id: BlockMenuRowName, label: string, run: () => void, attributes?: BlockMenuAction["attributes"]) => BlockMenuAction, heading: (name: string) => ReactNode): Listed[] {
  const align = image?.align ?? file?.align;
  const english = { auto: "Auto-detect", ltr: "Left to right", rtl: "Right to left", left: "Left", center: "Center", right: "Right" };
  const list = <Value extends string>(id: string, name: string, named: string, choices: readonly { value: Value; label: string; en: string; icon?: ReactNode }[],
    active: Value | null | undefined, onSelect: (value: Value) => void): Listed => {
    const found = blockMenuFound(query, choices, ({ label, en }) => blockMenuActionSearchNames(label, en), [name, named]);
    return { best: found.best, list: () => { for (const [index, { value, label, icon }] of found.items.entries()) {
      const action = add(`${id}:${value}`, label, () => onSelect(value), { role: "menuitemradio", "aria-checked": active === value });
      if (index === 0) action.before = heading(name);
      action.content = (labelProps) => <>{icon ? <span aria-hidden="true">{icon}</span> : null}<span {...labelProps}>{label}</span>
        {active === value ? <CheckIcon className={styles.colorCheck} size="small" aria-hidden="true" /> : null}</>;
    } } };
  };
  return [
    ...(align ? [list("align", t("blockHandle:media.fit"), "Align", (["left", "center", "right"] as const).map((value) => ({ value, label: t(`blockHandle:align.${value}`),
      en: english[value], icon: <ImageAlignIcon align={value} size="regular" /> })), align.active, align.onSelect)] : []),
    ...(direction ? [list("direction", t("blockHandle:menu.textDirection"), "Text direction", TEXT_DIRECTIONS.map((value) => ({ value, label: t(`blockHandle:direction.${value}`),
      en: english[value], icon: ACTION_ICONS.direction })), direction.active, direction.onSelect)] : []),
    ...(listFormat ? [list("listFormat", listFormat.label ?? t("blockHandle:menu.listFormat"), listFormat.label ? "Quote size" : "List format",
      listFormat.formats.map(([value, label]) => ({ value, label, en: label })), listFormat.active, listFormat.onSelect)] : []),
  ];
}
