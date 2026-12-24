// The bar over a list while something in it is picked: how many, letting them
// go, and what is done to them.
import { Fragment } from "react";
import { SHORTCUT, type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import { arrangeMenu, type DriveLine } from "../menuOrder";
import { pointOf } from "../shell/pointOf";
import { keyed } from "../shell/Tips";
import { useActions } from "./actions";
import { allCan, canPutAway, outOfFolder } from "./each";
import { isNamedOnly } from "./NamedOnly";
import { heldByApp } from "./appPlaces";
import { brokenOf } from "./shortcuts";

/** The bar over a list for what is picked in it: how many and letting them go, then what is done to them in its menu's order (menuOrder.ts), a rule between its parts. */
export function SelectionBar({ files, inFolder = false, onClear, onMore }: {
  files: DriveFile[];
  /** Whether the list is the folder the items are in. */
  inFolder?: boolean;
  onClear: () => void; onMore: (x: number, y: number) => void;
}) {
  const actions = useActions();
  // A shortcut's menu has what its item and it can do apart: here is only what a press means one thing for.
  const shortcut = files.length === 1 && files[0].mimeType === SHORTCUT;
  // Of a folder seen by its name alone the menu has all there is.
  const named = files.some(isNamedOnly);
  // One in the trash that a list still finds is handed on by its link alone: it is restored before anything else is done to it.
  const trashed = files.some((file) => file.trashed);
  // One that opens nothing any more stays where it is, and what is done to files isn't done with it among them.
  const broken = files.some(brokenOf);
  // An app's are read, downloaded and copied: the rest is its app's, and the menu says so.
  const app = heldByApp(files);
  const button = (line: DriveLine, icon: IconName, label: string, onClick: () => void, { disabled = false, keys }: { disabled?: boolean; /** The keys that do the same. */ keys?: string } = {}) => ({
    line, button: (
      <button key={line} className="icon-button small" {...(keys ? keyed(label, keys) : { "aria-label": label })} disabled={disabled} onClick={onClick}>
        <Icon name={icon} size={18} />
      </button>
    ),
  });
  const parts = arrangeMenu("bar", [
    ...(shortcut || named ? [] : [
      ...(app ? [] : [
        button("share", "share", t("row.share"), () => actions.share(files), { disabled: trashed || broken, keys: "⌥⌘A" }),
        button("copy-link", "link", t("selection.copyLink"), () => void actions.copyLink(files), { disabled: broken }),
      ]),
      // Not offered at all where it may not be done.
      ...(allCan(files, "canDownload") && !trashed ? [button("download", "download", t("row.download"), () => void actions.download(files), { disabled: broken })] : []),
    ]),
    ...(named || app || broken ? [] : [button("move", "move", t("selection.move"), () => actions.move(files), { disabled: trashed || !allCan(files, "canMoveItemWithinDrive"), keys: "⌥⌘M" })]),
    ...(named || trashed || app ? [] : [button("trash", "trash", t(files.some((file) => outOfFolder(file, inFolder)) ? "menu.takeOut" : "selection.trash"), () => actions.trash(files), { disabled: !canPutAway(files, inFolder), keys: "Delete" })]),
    { line: "more" as const, button: (
      <button key="more" className="icon-button small" aria-label={t("row.more")} aria-haspopup="menu" onClick={(event) => (({ x, y }) => onMore(x, y))(pointOf(event))}>
        <Icon name="more" size={18} />
      </button>
    ) },
  ], ({ line }) => line);
  return (
    <div className="selection-bar" role="toolbar" aria-label={t("selection.label")}>
      <PickedCount count={files.length} onClear={onClear} />
      {parts.map(({ rows }) => (
        <Fragment key={rows[0].line}>
          <i className="selection-rule" />
          {rows.map((row) => row.button)}
        </Fragment>
      ))}
    </div>
  );
}

/** How many are picked, at the head of every such bar, and letting them go. */
export function PickedCount({ count, onClear }: { count: number; onClear: () => void }) {
  return (
    <>
      <span className="selection-count">{t("selection.count", { count })}</span>
      <button className="icon-button small" aria-label={t("selection.clear")} onClick={onClear}>
        <Icon name="close" size={18} />
      </button>
    </>
  );
}
