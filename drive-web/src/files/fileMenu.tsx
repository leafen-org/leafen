// An item's menu, as the original's right-click menu: open with, download,
// rename, copy; share; organize; information; trash — each kind of item
// with the entries it has.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { FOLDER, SHORTCUT, type DriveFile, type FileCapabilities } from "../api";
import { API_FOLDER_COLOR } from "../icons";
import { t, type MessageKey } from "../i18n";
import type { MenuItem } from "../Menu";
import type { Actions } from "./actions";
import { isLocked } from "./keeping";
import { isNamedOnly } from "./NamedOnly";
import { ownerOf } from "./Blocking";
import { editorKind, editorName, officeIsOff, openEditor, opensInEditor } from "./editors";
import { openOutside, outsideEditorsFor } from "./outside";
import { appsFor, openInApp, suggestedFor } from "./apps";
import { allCan, canPutAway, onlyTakenOut } from "./each";
import { shortcutMenu } from "./shortcuts";
import { searchWithin } from "./searchQuery";
import { workspaceLine, type IntoWorkspaces } from "./workspaceLine";
import { openPlace } from "../shell/openPlace";
import { ASK_SIGNATURES, VIEW_SIGNATURES } from "../signing/signatures";
import { go } from "../router";
import { ask, isAsked, offlineNow } from "../offline/offline";
import { labelsMayBe, labelsToApply, showLabelSection } from "../labels/labelsApi";

const mac = /Mac|iPhone|iPad/.test(navigator.platform);
/** One key, as this computer names it. */
export const oneKey = (text: string) => (mac ? text : text.replace(/⌘/g, "Ctrl+").replace(/⌥/g, "Alt+").replace(/\^/g, "Ctrl+"));
/** A shortcut as the menus show it: keys pressed one after another joined by "then". */
const key = (text: string) => text.split(" ").map(oneKey).join(` ${t("shortcuts.next")} `);

export function fileMenu(
  files: DriveFile[],
  actions: Actions,
  more: {
    /** The workspaces files go into, null where the person shows none. */
    into?: IntoWorkspaces | null;
    showDetails: (file: DriveFile, tab?: "details" | "activity" | "approvals", part?: "limits") => void;
    /** The colours a folder may take (about's folderColorPalette). */
    colors?: string[];
    /** What follows once the items went in the trash. */
    trashed?: () => void;
    /** Whether the list isn't the folder the items are in, so that their menu leads there. */
    elsewhere?: boolean;
    /** Whether the person may ask for signatures on PDFs (about's leafenCanRequestSignatures). */
    asksToSign?: boolean;
  },
): MenuItem[] {
  const file = files[0];
  const single = files.length === 1;
  const folder = file.mimeType === FOLDER;
  const shortcut = file.mimeType === SHORTCUT;
  const can = (name: keyof FileCapabilities) => allCan(files, name);
  const starred = files.every((item) => item.starred);
  // A folder the person sees the name of alone: what it tells, and asking to get in.
  if (files.some(isNamedOnly)) {
    return [
      // Its colour isn't among them, which the original offers here and then refuses.
      ...(single ? ([{
        label: t("menu.folderInfo"), icon: "info",
        items: [
          { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => more.showDetails(file) },
          { label: t("drives.restrictions"), icon: "shield", onSelect: () => more.showDetails(file, "details", "limits") },
          { label: t("menu.activity"), icon: "activity", shortcut: key("⌘V A"), onSelect: () => more.showDetails(file, "activity") },
          { label: t("drives.searchWithin", { name: fileNameInLine(file.name) }), icon: "search", onSelect: () => go(searchWithin(file.id)) },
        ],
      }] as MenuItem[]) : []),
      { label: t("access.request"), icon: "share", disabled: !single, onSelect: () => actions.askAccess(file) },
    ];
  }
  const organize: MenuItem[] = [
    { label: t("menu.move"), icon: "move", shortcut: key("⌥⌘M"), disabled: !can("canMoveItemWithinDrive"), onSelect: () => actions.move(files) },
    { label: t("menu.addShortcut"), icon: "shortcut", shortcut: key("^⌘R"), onSelect: () => actions.addShortcut(files) },
    { label: starred ? t("menu.removeStar") : t("menu.addStar"), icon: "star", shortcut: key("⌥⌘S"), onSelect: () => void actions.star(files) },
    ...workspaceLine(files, more.into),
  ];
  // What a file, or the one a shortcut points to, opens with.
  const opened = shortcut && file.shortcutDetails ? { ...file, id: file.shortcutDetails.targetId, mimeType: file.shortcutDetails.targetMimeType ?? "" } : file;
  // Several files are previewed one after another, or opened each in a tab of its own.
  const openSeveral: MenuItem[] = [
    { label: t("menu.preview"), icon: "eye", shortcut: key("⌥⌘P"), onSelect: () => actions.preview(file, files) },
    { label: t("menu.newTab"), icon: "open", onSelect: () => files.forEach((item) => actions.openInNewTab(item)) },
  ];
  const openWith: MenuItem[] = [
    { label: t("menu.preview"), icon: "eye", shortcut: key("⌥⌘P"), onSelect: () => actions.preview(file) },
    { label: t("menu.newTab"), icon: "open", onSelect: () => actions.openInNewTab(file) },
    "separator",
    ...openersOf(opened, actions),
  ];
  const share: MenuItem = {
    label: t("menu.share"),
    icon: "share",
    items: [
      { label: t("menu.share"), icon: "share", shortcut: key("^⌥⌘A"), onSelect: () => actions.share(files) },
      { label: t("menu.copyLink"), icon: "link", onSelect: () => void actions.copyLink(files) },
      ...(single ? signingMenu(file, !!more.asksToSign) : []),
      // As the original's, a file's approvals are asked for from where it is shared, by who may ask for them.
      ...(single && file.capabilities?.canStartApproval ? ([{ label: t("details.tabApprovals"), icon: "check", shortcut: key("⌘V E"), onSelect: () => more.showDetails(file, "approvals") }] as MenuItem[]) : []),
    ],
  };
  if (single && shortcut) {
    return shortcutMenu(file, actions, { openWith, share, into: more.into, key, showDetails: more.showDetails, inFolder: !more.elsewhere });
  }
  const items: MenuItem[] = [];
  // What may not be taken out isn't offered: no download, no copy, no other app.
  const takes = can("canDownload");
  if (files.every((item) => item.mimeType !== FOLDER) && takes) items.push({ label: t("menu.openWith"), icon: "open", items: single ? openWith : openSeveral }, "separator");
  if (takes) items.push({ label: t("menu.download"), icon: "download", onSelect: () => void actions.download(files) });
  items.push({ label: t("menu.rename"), icon: "edit", shortcut: key("⌥⌘E"), disabled: !single || !can("canRename"), onSelect: () => actions.rename(file) });
  if (files.every((item) => item.mimeType !== FOLDER && item.mimeType !== SHORTCUT) && takes) {
    items.push({ label: t("menu.makeCopy"), icon: "copy", shortcut: key("⌘C ⌘V"), disabled: !can("canCopy"), onSelect: () => void actions.copy(files) });
  }
  items.push("separator");
  items.push(share);
  if (files.every((item) => item.mimeType === FOLDER && item.capabilities?.canEdit !== false) && more.colors?.length) {
    // A folder no one coloured comes with the API's grey, and the original marks no colour for it.
    const picked = new Set(files.map((item) => item.folderColorRgb?.toLowerCase()).map((color) => (color === API_FOLDER_COLOR ? undefined : color)));
    organize.push("separator", {
      label: t("menu.folderColor"),
      swatches: more.colors.map((color, index) => ({ color, name: t(`folderColor.${index}` as MessageKey) })),
      picked: picked.size === 1 ? [...picked][0] : undefined,
      onPick: (color) => void actions.color(files, color),
    });
  }
  items.push({ label: t("menu.organize"), icon: "move", items: organize });
  if (!single) items.push({ label: t(files.every((item) => item.mimeType === FOLDER) ? "menu.folderInfo" : "menu.fileInfo"), icon: "info", disabled: true, items: [] });
  else {
    items.push({
      label: folder ? t("menu.folderInfo") : t("menu.fileInfo"),
      icon: "info",
      items: [
        { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => more.showDetails(file) },
        { label: t("drives.restrictions"), icon: "shield", onSelect: () => more.showDetails(file, "details", "limits") },
        { label: t("menu.activity"), icon: "activity", shortcut: key("⌘V A"), onSelect: () => more.showDetails(file, "activity") },
        ...(more.elsewhere ? ([{ label: t(folder ? "menu.showFolderLocation" : "menu.showLocation"), icon: "move", disabled: !file.parents?.length, onSelect: () => actions.showLocation(file) }] as MenuItem[]) : []),
        ...(!folder && !shortcut ? ([{ label: t("menu.versions"), icon: "restore", disabled: !can("canReadRevisions"), onSelect: () => actions.versions(file) }] as MenuItem[]) : []),
        // A lock is offered to who may put it; one there is shown to everyone.
        ...(!folder && !shortcut && isLocked(file)
          ? ([{ label: t("keep.unlock"), icon: "lock", disabled: !can("canRemoveContentRestriction"), onSelect: () => actions.unlock(file) }] as MenuItem[])
          : !folder && !shortcut && can("canModifyContentRestriction")
            ? ([{ label: t("keep.lock"), icon: "lock", onSelect: () => actions.lock(file) }] as MenuItem[])
            : []),
        ...(folder ? ([{ label: t("drives.searchWithin", { name: fileNameInLine(file.name) }), icon: "search", onSelect: () => go(searchWithin(file.id)) }] as MenuItem[]) : []),
      ],
    });
  }
  // While the organization's labels are still being read the line is there, as the original's always is where there are
  // labels: its labels to suggest are those read by the time it is opened.
  if (labelsMayBe() && files.every((item) => item.mimeType !== FOLDER && item.mimeType !== SHORTCUT)) {
    const steady: MenuItem[] = [
      ...(files.length === 1 ? ([{ label: t("labels.view"), icon: "tag", onSelect: () => (more.showDetails(file), showLabelSection()) }] as MenuItem[]) : []),
      ...(files.every((item) => item.capabilities?.canModifyLabels)
        ? ([{ label: t("labels.apply"), icon: "plus", disabled: files.length > 100, hint: files.length > 100 ? t("labels.applyMost") : undefined, onSelect: () => actions.label(files) }] as MenuItem[])
        : []),
    ];
    items.push({
      label: t("labels.title"),
      icon: "tag",
      get items() {
        return [...steady, ...suggestedLabels(files, actions)];
      },
    });
  }
  if (files.every((item) => editorKind(item.mimeType) !== null)) {
    const here = files.every((item) => isAsked(item.id));
    items.push({
      label: t("offline.use"), icon: "onDevice", checked: here, markOnly: true, disabled: !offlineNow().on || !can("canDownload"),
      onSelect: () => void ask(files.map((item) => item.id), !here),
    });
  }
  items.push("separator");
  const others = files.every((item) => !item.ownedByMe && !item.driveId);
  // What others put in a folder the person edits goes out of it, as the original names it: one line in place of the two.
  const out = files.some(onlyTakenOut) && canPutAway(files, !more.elsewhere);
  if (out) items.push({ label: t("menu.takeOut"), icon: "trash", shortcut: "Delete", onSelect: () => actions.trash(files, more.trashed) });
  if (others && !out) items.push({ label: t("menu.removeFromView"), icon: "close", onSelect: () => void actions.removeFromView(files) });
  // What someone else shared leaves the person's views, not its own place: the trash is named, dimmed, to whoever it's shared with,
  // a file or a folder, an editor as a viewer, as the original's — only its owner puts it there.
  if (!out) items.push({ label: t("menu.trash"), icon: "trash", shortcut: "Delete", disabled: !can("canTrash"), onSelect: () => actions.trash(files, more.trashed) });
  // Only what comes from outside the organization: people of one settle it among themselves.
  if (single && file.leafenFromOutside && !file.driveId) {
    items.push("separator", {
      label: t("menu.blockAndReport"), icon: "spam", danger: true,
      items: [
        { label: t("block.report"), icon: "spam", onSelect: () => actions.report(file) },
        { label: t("block.blockWho", { who: ownerOf(file) }), icon: "lock", onSelect: () => actions.block(file) },
      ],
    });
  }
  return items;
}

/** A PDF's line for signatures: how those asked of it stand, or asking for them, in its own window. */
function signingMenu(file: DriveFile, asks: boolean): MenuItem[] {
  if (file.mimeType !== "application/pdf" || (!file.leafenSignature && !(asks && file.capabilities?.canEdit && file.capabilities.canDownload))) return [];
  const view = !!file.leafenSignature;
  return [{ label: t(view ? "sign.view" : "sign.ask"), icon: "signature", onSelect: () => void openPlace(`/drive/file/d/${file.id}/view?${view ? VIEW_SIGNATURES : ASK_SIGNATURES}=1`) }];
}

/** The labels offered for files in their menu, as the original offers those of everywhere: one opens its fields at once. */
function suggestedLabels(files: DriveFile[], actions: Actions): MenuItem[] {
  const offered = files.length > 100 || !files.every((item) => item.capabilities?.canModifyLabels) ? [] : labelsToApply().slice(0, 5);
  if (!offered.length) return [];
  return ["separator", { label: t("labels.suggested"), heading: true }, ...offered.map((label) => ({ label: label.properties.title, onSelect: () => actions.label(files, label) }))];
}

/** A trashed item's menu, as the original's in the trash: a file's apps to open it with, its information, restore, delete forever. */
export function trashMenu(files: DriveFile[], actions: Actions, showDetails: (file: DriveFile, tab?: "details" | "activity", part?: "limits") => void): MenuItem[] {
  const file = files[0];
  const can = (name: keyof FileCapabilities) => files.every((item) => item.capabilities?.[name] !== false);
  const openWith: MenuItem[] = [
    { label: t("menu.preview"), icon: "eye", shortcut: key("⌥⌘P"), onSelect: () => actions.preview(file) },
    { label: t("menu.newTab"), icon: "open", onSelect: () => actions.openInNewTab(file) },
    "separator",
    ...openersOf(file, actions),
  ];
  return [
    ...(files.length === 1 && file.mimeType !== FOLDER ? ([{ label: t("menu.openWith"), icon: "open", items: openWith }, "separator"] as MenuItem[]) : []),
    {
      label: file.mimeType === FOLDER ? t("menu.folderInfo") : t("menu.fileInfo"),
      icon: "info",
      disabled: files.length !== 1,
      items: [
        { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => showDetails(file) },
        { label: t("drives.restrictions"), icon: "shield", onSelect: () => showDetails(file, "details", "limits") },
        { label: t("menu.activity"), icon: "activity", shortcut: key("⌘V A"), onSelect: () => showDetails(file, "activity") },
      ],
    },
    { label: t("keep.restore"), icon: "restore", disabled: !can("canUntrash"), onSelect: () => void actions.restore(files) },
    "separator",
    { label: t("keep.deleteForever"), icon: "trash", disabled: !can("canDelete"), onSelect: () => actions.deleteForever(files) },
  ];
}

/** A key's name as the menus show it on this computer. */
export const shownKey = key;

/**
 * What a file opens with besides the preview and a tab of its own: the office's editor, for a kind it edits, and those
 * outside Leafen; the apps installed on the server that open it, which the person connected; those they haven't,
 * suggested, which ask to be let in as they open it; and the window for all others. In the trash its editors aren't
 * offered, as the original's.
 */
export function openersOf(file: DriveFile, actions: Actions): MenuItem[] {
  const editors: MenuItem[] = file.trashed ? [] : [
    ...(officeIsOff() || !editorKind(file.mimeType) ? [] : [{ label: t(editorName), icon: "open" as const, disabled: !opensInEditor(file), onSelect: () => openEditor(file) }]),
    ...outsideEditorsFor(file).map((editor) => ({ label: editor.name, icon: "open" as const, onSelect: () => openOutside(file, editor) })),
  ];
  const connected = [...editors, ...appsFor(file).map((app): MenuItem => ({ label: app.name, icon: "open", onSelect: () => openInApp(app, file) }))];
  const suggested = suggestedFor(file).map((app): MenuItem => ({ label: app.name, icon: "open", onSelect: () => openInApp(app, file) }));
  const more: MenuItem = { label: t("apps.connectMoreMenu"), icon: "plus", onSelect: () => actions.connectApps(file) };
  const groups: MenuItem[][] = [connected, suggested.length ? [{ label: t("apps.suggested"), heading: true }, ...suggested] : [], [more]];
  return groups.filter((group) => group.length).flatMap((group, at) => (at ? ["separator" as const, ...group] : group));
}
