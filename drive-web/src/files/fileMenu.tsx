// An item's menu: each kind of item with the entries it has, in the order
// and parts every menu of the drive has them (menuOrder.ts).
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { FOLDER, SHORTCUT, type DriveFile, type FileCapabilities } from "../api";
import { API_FOLDER_COLOR } from "../icons";
import { t, type MessageKey } from "../i18n";
import type { MenuItem } from "../Menu";
import { menuInOrder, parted, type LinedItem } from "../menuOrder";
import type { Actions } from "./actions";
import { isLocked } from "./keeping";
import { isNamedOnly } from "./NamedOnly";
import { ownerOf } from "./Blocking";
import { editorKind, editorName, officeIsOff, openEditor, opensInEditor } from "./editors";
import { openOutside, outsideEditorsFor } from "./outside";
import { appsFor, openInApp, suggestedFor } from "./apps";
import { allCan, canPutAway, outOfFolder } from "./each";
import { shortcutMenu } from "./shortcuts";
import { searchWithin } from "./searchQuery";
import { workspaceLine, type IntoWorkspaces } from "./workspaceLine";
import { appLines, appPlaceOf, heldByApp } from "./appPlaces";
import { openPlace } from "../shell/openPlace";
import { ASK_SIGNATURES, VIEW_SIGNATURES } from "../signing/signatures";
import { go } from "../router";
import { ask, isAsked, offlineNow } from "../offline/offline";
import { labelsMayBe, labelsToApply, showLabelSection, usedLately } from "../labels/labelsApi";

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
    /** Whether the list is a view others' items are only taken out of (Recent, a search, Home): theirs have no trash line there. */
    viewsOnly?: boolean;
    /** The menu under an open folder's own name: no list it could be taken out of, so putting it away is the trash's alone. */
    title?: boolean;
    /** What the list adds to it: Home's word that a suggestion doesn't help. */
    beside?: LinedItem[];
    /** Takes the trash line's place where the list is of what was put there by hand, as a workspace's files are. */
    instead?: LinedItem;
  },
): MenuItem[] {
  const file = files[0];
  const single = files.length === 1;
  const folder = file.mimeType === FOLDER;
  const shortcut = file.mimeType === SHORTCUT;
  const can = (name: keyof FileCapabilities) => allCan(files, name);
  // One in the trash that a list still finds, as a search asking for the trashed does, is restored from there.
  if (files.every((item) => item.trashed)) return trashMenu(files, actions, more.showDetails, { colors: folderColors(files, actions, more.colors), lines: [more.instead, ...(more.beside ?? [])] });
  const starred = files.every((item) => item.starred);
  // A folder the person sees the name of alone: what it tells, and asking to get in.
  if (files.some(isNamedOnly)) {
    return parted([[
      // Its colour isn't among them, as it can't be changed.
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
    ], menuInOrder("folder", more.beside ?? [])]);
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
    ...afterRule(openersOf(opened, actions)),
  ];
  const share: MenuItem = {
    label: t("menu.share"),
    icon: "share",
    items: [
      { label: t("menu.share"), icon: "share", shortcut: key("^⌥⌘A"), onSelect: () => actions.share(files) },
      { label: t("menu.copyLink"), icon: "link", onSelect: () => void actions.copyLink(files) },
      ...(single ? signingMenu(file, !!more.asksToSign) : []),
      // A file's approvals are asked for from where it is shared, by who may ask for them.
      ...(single && file.capabilities?.canStartApproval ? ([{ label: t("details.tabApprovals"), icon: "check", shortcut: key("⌘V E"), onSelect: () => more.showDetails(file, "approvals") }] as MenuItem[]) : []),
    ],
  };
  if (single && shortcut) {
    return shortcutMenu(file, actions, { openWith, share, into: more.into, key, showDetails: more.showDetails, inFolder: !more.elsewhere, beside: more.beside, instead: more.instead });
  }
  // What may not be taken out isn't offered: no download, no copy, no other app.
  const takes = can("canDownload");
  const folders = files.every((item) => item.mimeType === FOLDER);
  const noFolder = files.every((item) => item.mimeType !== FOLDER);
  const plain = files.every((item) => item.mimeType !== FOLDER && item.mimeType !== SHORTCUT);
  const colors = folderColors(files, actions, more.colors);
  if (colors) organize.push("separator", colors);
  // An app's file is its app's to change: what isn't reading it is dimmed, and says so (appPlaces.ts).
  const app = heldByApp(files);
  const lines = (lined: LinedItem[]) => (app ? appLines(lined, () => actions.appManages(app)) : lined);
  const info: MenuItem[] = app ? [
    { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => more.showDetails(file) },
    ...(more.elsewhere ? ([{ label: t(folder ? "menu.showFolderLocation" : "menu.showLocation"), icon: "move", disabled: !file.parents?.length, onSelect: () => actions.showLocation(file) }] as MenuItem[]) : []),
  ] : [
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
  ];
  const here = files.every((item) => isAsked(item.id));
  const others = files.every((item) => !item.ownedByMe && !item.driveId);
  // In a folder's list what someone else's is goes out of that folder: one line in place of the two, dimmed where the
  // person may not take it out — nothing of theirs leaves a view that still lists the folder.
  const out = !more.title && files.some((item) => outOfFolder(item, !more.elsewhere));
  return menuInOrder(folders ? "folder" : "file", lines([
    noFolder && takes && ["open-with", { label: t("menu.openWith"), icon: "open", items: single ? openWith : openSeveral }],
    takes && ["download", { label: t("menu.download"), icon: "download", onSelect: () => void actions.download(files) }],
    ["rename", { label: t("menu.rename"), icon: "edit", shortcut: key("⌥⌘E"), disabled: !single || !can("canRename"), onSelect: () => actions.rename(file) }],
    plain && takes && ["copy", { label: t(app ? "apps.files.copy" : "menu.makeCopy"), icon: "copy", shortcut: key("⌘C ⌘V"), disabled: !can("canCopy"), onSelect: () => void actions.copy(files) }],
    ["share", share],
    ["organize", { label: t("menu.organize"), icon: "move", items: organize }],
    ["info", { label: t(folders ? "menu.folderInfo" : "menu.fileInfo"), icon: "info", disabled: !single, items: single ? info : [] }],
    labelLine(files, actions, more.showDetails),
    files.every((item) => editorKind(item.mimeType) !== null) && ["offline", {
      label: t("offline.use"), icon: "onDevice", checked: here, markOnly: true, disabled: !offlineNow().on || !can("canDownload"),
      onSelect: () => void ask(files.map((item) => item.id), !here),
    }],
    out && ["trash", { label: t("menu.takeOut"), icon: "trash", shortcut: "Delete", disabled: !canPutAway(files, true), onSelect: () => actions.trash(files, more.trashed) }],
    others && !out && !more.title && ["remove-from-view", { label: t("menu.removeFromView"), icon: "close", onSelect: () => void actions.removeFromView(files) }],
    // What someone else shared leaves the person's views, not its own place: the trash is named, dimmed, to whoever it's shared with,
    // a file or a folder, an editor as a viewer — only its owner puts it there. Recent, a search and Home leave it out.
    more.instead ?? (!out && !(others && more.viewsOnly) && ["trash", {
      label: t("menu.trash"), icon: "trash", shortcut: "Delete", disabled: !can("canTrash"), onSelect: () => actions.trash(files, more.trashed),
    }]),
    single && blockLine(file, actions),
    ...(more.beside ?? []),
  ]));
}

/** The colours folders may take: each person's own, for whoever sees the folder. */
function folderColors(files: DriveFile[], actions: Actions, colors: string[] | undefined): MenuItem | undefined {
  if (!colors?.length || files.some((item) => item.mimeType !== FOLDER)) return undefined;
  // A folder no one coloured comes with the API's grey, which marks no colour.
  const picked = new Set(files.map((item) => item.folderColorRgb?.toLowerCase()).map((color) => (color === API_FOLDER_COLOR ? undefined : color)));
  return {
    label: t("menu.folderColor"),
    swatches: colors.map((color, index) => ({ color, name: t(`folderColor.${index}` as MessageKey) })),
    picked: picked.size === 1 ? [...picked][0] : undefined,
    onPick: (color) => void actions.color(files, color),
  };
}

/**
 * Files' labels: seeing them, putting one on, and those suggested. While the organization's labels are still being read
 * the line is there: its labels to suggest are those read by the time it is opened.
 */
function labelLine(files: DriveFile[], actions: Actions, showDetails: (file: DriveFile) => void): LinedItem {
  if (!labelsMayBe() || files.some((item) => item.mimeType === FOLDER || item.mimeType === SHORTCUT)) return null;
  const steady: MenuItem[] = [
    ...(files.length === 1 ? ([{ label: t("labels.view"), icon: "tag", onSelect: () => (showDetails(files[0]), showLabelSection(files[0].id)) }] as MenuItem[]) : []),
    ...(files.every((item) => item.capabilities?.canModifyLabels)
      ? ([{ label: t("labels.apply"), icon: "plus", disabled: files.length > 100, hint: files.length > 100 ? t("labels.applyMost") : undefined, onSelect: () => actions.label(files) }] as MenuItem[])
      : []),
  ];
  return ["label", {
    label: t("labels.title"),
    icon: "tag",
    get items() {
      return [...steady, ...suggestedLabels(files, actions)];
    },
  }];
}

/** Blocking who sent it and reporting it: only for what comes from outside the organization, as people of one settle it among themselves. */
function blockLine(file: DriveFile, actions: Actions): LinedItem {
  if (!file.leafenFromOutside || file.driveId) return null;
  return ["block", {
    label: t("menu.blockAndReport"), icon: "spam", danger: true,
    items: [
      { label: t("block.report"), icon: "spam", onSelect: () => actions.report(file) },
      { label: t("block.blockWho", { who: ownerOf(file) }), icon: "lock", onSelect: () => actions.block(file) },
    ],
  }];
}

/** A PDF's line for signatures: how those asked of it stand, or asking for them, in its own window. */
function signingMenu(file: DriveFile, asks: boolean): MenuItem[] {
  if (file.mimeType !== "application/pdf" || (!file.leafenSignature && !(asks && file.capabilities?.canEdit && file.capabilities.canDownload))) return [];
  const view = !!file.leafenSignature;
  return [{ label: t(view ? "sign.view" : "sign.ask"), icon: "signature", onSelect: () => void openPlace(`/drive/file/d/${file.id}/view?${view ? VIEW_SIGNATURES : ASK_SIGNATURES}=1`) }];
}

/** The labels offered for files in their menu, those the person used lately, or a few of all while they have used none: one opens its fields at once. */
function suggestedLabels(files: DriveFile[], actions: Actions): MenuItem[] {
  if (files.length > 100 || !files.every((item) => item.capabilities?.canModifyLabels)) return [];
  const all = labelsToApply(), lately = usedLately(all);
  const offered = lately.length ? lately : all.slice(0, 5);
  if (!offered.length) return [];
  return ["separator", { label: t("labels.suggested"), heading: true }, ...offered.map((label) => ({ label: label.properties.title, onSelect: () => actions.label(files, label) }))];
}

/**
 * A trashed item's menu: a file's apps to open it with, its information, restoring it. The trash itself also deletes it for
 * good; any other list that finds it (`found`) has its labels, a folder's colour and blocking who sent it as well.
 */
export function trashMenu(files: DriveFile[], actions: Actions, showDetails: (file: DriveFile, tab?: "details" | "activity", part?: "limits") => void, found?: { colors?: MenuItem; lines: LinedItem[] }): MenuItem[] {
  const file = files[0];
  const can = (name: keyof FileCapabilities) => files.every((item) => item.capabilities?.[name] !== false);
  const openWith: MenuItem[] = [
    { label: t("menu.preview"), icon: "eye", shortcut: key("⌥⌘P"), onSelect: () => actions.preview(file) },
    { label: t("menu.newTab"), icon: "open", onSelect: () => actions.openInNewTab(file) },
    ...afterRule(openersOf(file, actions)),
  ];
  const app = heldByApp(files);
  const lines = (lined: LinedItem[]) => (app ? appLines(lined, () => actions.appManages(app)) : lined);
  return menuInOrder("trashed", lines([
    files.length === 1 && file.mimeType !== FOLDER && ["open-with", { label: t("menu.openWith"), icon: "open", items: openWith }],
    ["info", {
      label: file.mimeType === FOLDER ? t("menu.folderInfo") : t("menu.fileInfo"),
      icon: "info",
      disabled: files.length !== 1,
      items: [
        { label: t("menu.details"), icon: "info", shortcut: key("⌘V D"), onSelect: () => showDetails(file) },
        ...(app ? [] : [
          { label: t("drives.restrictions"), icon: "shield" as const, onSelect: () => showDetails(file, "details", "limits") },
          { label: t("menu.activity"), icon: "activity" as const, shortcut: key("⌘V A"), onSelect: () => showDetails(file, "activity") },
        ]),
      ],
    }],
    ["restore", { label: t("keep.restore"), icon: "restore", disabled: !can("canUntrash"), onSelect: () => void actions.restore(files) }],
    found?.colors && ["organize", { label: t("menu.organize"), icon: "move", items: [found.colors] }],
    found && labelLine(files, actions, showDetails),
    found && files.length === 1 && blockLine(file, actions),
    ...(found?.lines ?? []),
    !found && ["delete", { label: t("keep.deleteForever"), icon: "trash", disabled: !can("canDelete"), onSelect: () => actions.deleteForever(files) }],
  ]));
}

/** A part of a menu after a line, none where it holds nothing. */
const afterRule = (items: MenuItem[]): MenuItem[] => (items.length ? ["separator", ...items] : []);

/** A key's name as the menus show it on this computer. */
export const shownKey = key;

/**
 * What a file opens with besides the preview and a tab of its own: the office's editor, for a kind it edits, and those
 * outside Leafen; the apps installed on the server that open it, which the person connected; those they haven't,
 * suggested, which ask to be let in as they open it; and the window for all others. In the trash its editors aren't
 * offered.
 */
export function openersOf(file: DriveFile, actions: Actions): MenuItem[] {
  // An app's file is there for no other app, and no editor outside Leafen: the office's own shows it.
  if (appPlaceOf(file)) return !file.trashed && !officeIsOff() && editorKind(file.mimeType) ? [{ label: t(editorName), icon: "open", disabled: !opensInEditor(file), onSelect: () => openEditor(file) }] : [];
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
