// Shortcuts in a list: what one shows in place of an owner, a date and a
// size it hasn't, its menu in two parts — the item it points to, then the
// shortcut itself — and, once the item is in the trash, deleted
// or out of the person's reach, why it doesn't open and what can be done.
import { FOLDER, SHORTCUT, type DriveFile, type FileCapabilities } from "../api";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import { menuInOrder, parted, type LinedItem } from "../menuOrder";
import { workspaceLine, type IntoWorkspaces } from "./workspaceLine";
import type { Actions } from "./actions";
import { canPutAway, outOfFolder } from "./each";

export type Broken = "TRASHED" | "DELETED" | "NO_ACCESS";

/** What became of the item a shortcut points to, null while it opens. */
export const brokenOf = (file: DriveFile): Broken | null => (file.mimeType === SHORTCUT ? (file.shortcutDetails?.targetState ?? null) : null);

/** Whether an item is shown as a folder: one, or a shortcut to one. */
export const likeFolder = (file: DriveFile): boolean => file.mimeType === FOLDER || (file.mimeType === SHORTCUT && file.shortcutDetails?.targetMimeType === FOLDER);

const why: Record<Broken, Parameters<typeof t>[0]> = { TRASHED: "shortcut.trashed", DELETED: "shortcut.deleted", NO_ACCESS: "shortcut.noAccess" };

/** Why a broken shortcut doesn't open, and the button that does something about it. */
export function BrokenShortcut({ file, broken, onDelete, onAsk }: { file: DriveFile; broken: Broken; onDelete: (file: DriveFile) => void; onAsk: (file: DriveFile) => void }) {
  return (
    <>
      <span>{t(why[broken])}</span>
      <button
        className="text-button"
        onClick={(event) => {
          event.stopPropagation();
          if (broken === "NO_ACCESS") onAsk(file);
          else onDelete(file);
        }}
        onDoubleClick={(event) => event.stopPropagation()}
      >
        {t(broken === "NO_ACCESS" ? "access.request" : "shortcut.delete")}
      </button>
    </>
  );
}

type Parts = {
  openWith: MenuItem[];
  share: MenuItem;
  into?: IntoWorkspaces | null;
  key: (keys: string) => string;
  showDetails: (file: DriveFile, tab?: "details" | "activity", part?: "limits") => void;
  /** Whether the list is the folder the shortcut is in. */
  inFolder: boolean;
  /** What the list adds, and what stands in place of the trash (fileMenu.tsx). */
  beside?: LinedItem[]; instead?: LinedItem;
};

/** A shortcut's menu: what is done with the item it points to under that item's name, then with the shortcut itself. */
export function shortcutMenu(file: DriveFile, actions: Actions, { openWith, share, into, key, showDetails, inFolder, beside = [], instead }: Parts): MenuItem[] {
  const broken = brokenOf(file);
  const folder = likeFolder(file);
  const can = (name: keyof FileCapabilities) => file.capabilities?.[name] !== false;
  const target = menuInOrder("target", broken === "TRASHED" ? [["restore", { label: t("keep.restore"), icon: "restore", onSelect: () => void actions.restoreTarget(file) }]]
    : broken === "NO_ACCESS" ? [["ask-access", { label: t("access.request"), icon: "people", onSelect: () => actions.askForTarget(file) }]]
    : broken ? [] : [
      !folder && ["open-with", { label: t("menu.openWith"), icon: "open", items: openWith }],
      // A folder is taken as one ZIP file, as from its own menu.
      ["download", { label: t("menu.download"), icon: "download", onSelect: () => void actions.download([file]) }],
      ["share", share],
      ["info", {
        label: t(folder ? "menu.folderInfo" : "menu.fileInfo"),
        icon: "info",
        items: [{ label: t("shortcut.showLocation"), icon: "move", onSelect: () => void actions.showTarget(file) }],
      }],
    ]);
  const own = menuInOrder("shortcut", [
    !broken && ["rename", { label: t("menu.rename"), icon: "edit", shortcut: key("⌥⌘E"), disabled: !can("canRename"), onSelect: () => actions.rename(file) }],
    !broken && ["copy", { label: t("menu.makeCopy"), icon: "copy", shortcut: key("⌘C ⌘V"), onSelect: () => void actions.copyShortcut(file) }],
    !broken && ["organize", {
      label: t("menu.organize"),
      icon: "move",
      items: [
        { label: t("menu.move"), icon: "move", shortcut: key("⌥⌘M"), disabled: !can("canMoveItemWithinDrive"), onSelect: () => actions.move([file]) },
        { label: file.starred ? t("menu.removeStar") : t("menu.addStar"), icon: "star", shortcut: key("⌥⌘S"), onSelect: () => void actions.star([file]) },
        ...workspaceLine([file], into),
      ],
    }],
    ["info", {
      label: t("menu.fileInfo"),
      icon: "info",
      items: [
        { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => showDetails(file) },
        { label: t("drives.restrictions"), icon: "shield", onSelect: () => showDetails(file, "details", "limits") },
        { label: t("menu.activity"), icon: "activity", shortcut: key("⌘V A"), onSelect: () => showDetails(file, "activity") },
      ],
    }],
    instead ?? ["trash", {
      label: t(outOfFolder(file, inFolder) ? "menu.takeOut" : "menu.trash"), icon: "trash", shortcut: "Delete", disabled: !canPutAway([file], inFolder), onSelect: () => actions.trash([file]),
    }],
    ...beside,
  ]);
  return parted([
    target.length > 0 ? [{ label: t(folder ? "shortcut.originalFolder" : "shortcut.originalFile"), heading: true }, ...target] : [],
    [{ label: t("shortcut.options"), heading: true }, ...own],
  ]);
}
