// Shortcuts in a list: what one shows in place of an owner, a date and a
// size it hasn't, its menu in the original's two parts — the item it points
// to, then the shortcut itself — and, once the item is in the trash, deleted
// or out of the person's reach, why it doesn't open and what can be done.
import { FOLDER, SHORTCUT, type DriveFile, type FileCapabilities } from "../api";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import { workspaceLine, type IntoWorkspaces } from "./workspaceLine";
import type { Actions } from "./actions";
import { canPutAway, onlyTakenOut } from "./each";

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
};

/** A shortcut's menu. */
export function shortcutMenu(file: DriveFile, actions: Actions, { openWith, share, into, key, showDetails, inFolder }: Parts): MenuItem[] {
  const broken = brokenOf(file);
  const folder = likeFolder(file);
  const can = (name: keyof FileCapabilities) => file.capabilities?.[name] !== false;
  const putAway = canPutAway([file], inFolder);
  const trash: MenuItem = {
    label: t(putAway && onlyTakenOut(file) ? "menu.takeOut" : "menu.trash"), icon: "trash", shortcut: "Delete", disabled: !putAway, onSelect: () => actions.trash([file]),
  };
  const own: MenuItem = {
    label: t("menu.fileInfo"),
    icon: "info",
    items: [
      { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => showDetails(file) },
      { label: t("drives.restrictions"), icon: "shield", onSelect: () => showDetails(file, "details", "limits") },
      { label: t("menu.activity"), icon: "activity", shortcut: key("⌘V A"), onSelect: () => showDetails(file, "activity") },
    ],
  };
  const items: MenuItem[] = [];
  const target: MenuItem = { label: t(folder ? "shortcut.originalFolder" : "shortcut.originalFile"), heading: true };
  if (broken === "TRASHED") items.push(target, { label: t("keep.restore"), icon: "restore", onSelect: () => void actions.restoreTarget(file) }, "separator");
  else if (broken === "NO_ACCESS") items.push(target, { label: t("access.request"), icon: "people", onSelect: () => actions.askForTarget(file) }, "separator");
  else if (!broken) {
    items.push(target);
    if (!folder) {
      items.push({ label: t("menu.openWith"), icon: "open", items: openWith });
      items.push({ label: t("menu.download"), icon: "download", onSelect: () => void actions.download([file]) });
    }
    items.push(share);
    items.push({
      label: t(folder ? "menu.folderInfo" : "menu.fileInfo"),
      icon: "info",
      items: [{ label: t("shortcut.showLocation"), icon: "move", onSelect: () => void actions.showTarget(file) }],
    });
    items.push("separator");
  }
  items.push({ label: t("shortcut.options"), heading: true });
  if (broken) return [...items, own, trash];
  items.push({ label: t("menu.rename"), icon: "edit", shortcut: key("⌥⌘E"), disabled: !can("canRename"), onSelect: () => actions.rename(file) });
  items.push({ label: t("menu.makeCopy"), icon: "copy", shortcut: key("⌘C ⌘V"), onSelect: () => void actions.copyShortcut(file) });
  items.push({
    label: t("menu.organize"),
    icon: "move",
    items: [
      { label: t("menu.move"), icon: "move", shortcut: key("⌥⌘M"), disabled: !can("canMoveItemWithinDrive"), onSelect: () => actions.move([file]) },
      { label: file.starred ? t("menu.removeStar") : t("menu.addStar"), icon: "star", shortcut: key("⌥⌘S"), onSelect: () => void actions.star([file]) },
      ...workspaceLine([file], into),
    ],
  });
  return [...items, own, trash];
}
