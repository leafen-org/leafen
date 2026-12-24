// The preview's menus: what each offers for the file it shows and the way
// it is shown. A file in the trash is only looked at: its approvals, its
// labels, its details and limits, and printing it.
import { FOLDER, query, type DriveFile, type FileCapabilities } from "../api";
import { switchCaptions } from "../captions/tracks";
import type { Actions } from "../files/actions";
import { appPlaceOf, readingLines } from "../files/appPlaces";
import { shownKey } from "../files/fileMenu";
import { t } from "../i18n";
import { labelsMayBe } from "../labels/labelsApi";
import type { MenuItem } from "../Menu";
import { menuInOrder, type LinedItem } from "../menuOrder";
import { FEEDBACK_URL, openOutside } from "../shell/guide";
import { openPlace } from "../shell/openPlace";
import type { HeadMenu } from "./Head";
import type { Shown, Tools } from "./kinds";
import type { Commenting } from "./useCommenting";

export type Viewing = {
  shown: Shown;
  broken: boolean;
  tools: Tools;
  zoom: number;
  /** What it opens with besides here. */
  openItems: MenuItem[];
  /** A PDF's pages small beside it: shown or not, and the way to change it. */
  thumbnails: MenuItem | null;
  /** A film's transcript and chapters, shown or not. */
  film: MenuItem[];
  mayDownload: boolean;
  talk: Commenting;
  actions: Actions;
  download: () => void;
  print: () => void;
  details: () => void;
  approvals: () => void;
  limits: () => void;
  labels: () => void;
  /** Asks for signatures on it, or shows how they stand. */
  sign: MenuItem | null;
  stepZoom: (by: 1 | -1) => void;
  resetZoom: () => void;
  fullScreen: () => void;
  find: () => void;
  notices: () => void;
  shortcuts: () => void;
};

export function previewMenus(file: DriveFile, now: Viewing): [HeadMenu, MenuItem[]][] {
  const menus: [HeadMenu, MenuItem[]][] = [
    ["file", fileItems(file, now)],
    ["view", viewItems(now)],
  ];
  if (now.talk.allowed) menus.push(["insert", [{ label: t("comment.add"), icon: "comment", onSelect: now.talk.start }]]);
  // What works on the file, then its notices apart; help leads to Leafen's own feedback.
  const tools: MenuItem[] = now.tools.find ? [{ label: t("preview.find"), icon: "search", shortcut: shownKey("⌘F"), onSelect: now.find }] : [];
  if (now.sign) tools.push(now.sign);
  if (tools.length) tools.push("separator");
  menus.push(["tools", [...tools, { label: t("comment.notices"), icon: "activity", onSelect: now.notices }]]);
  const feedback: MenuItem = { label: t("help.feedback"), icon: "comment", onSelect: () => openOutside(FEEDBACK_URL) };
  menus.push(["help", [feedback, "separator", { label: t("gear.shortcuts"), icon: "keyboard", shortcut: shownKey("⌘/"), onSelect: now.shortcuts }]]);
  return menus;
}

/** Its File menu: what may not be done with the file is left out, but printing one that may not be taken, which is dimmed. */
function fileItems(file: DriveFile, { shown, openItems, mayDownload, tools, actions, download, print, details, approvals, limits, labels }: Viewing): MenuItem[] {
  const can = (name: keyof FileCapabilities) => file.capabilities?.[name] !== false;
  const kept = !file.trashed;
  const lines = (lined: LinedItem[]) => (appPlaceOf(file) ? readingLines(lined) : lined);
  return menuInOrder("preview", lines([
    kept && ["share", {
      label: t("menu.share"),
      icon: "share",
      items: [
        { label: t("menu.share"), icon: "share", disabled: !can("canShare"), onSelect: () => actions.share(file) },
        { label: t("menu.copyLink"), icon: "link", onSelect: () => void actions.copyLink([file]) },
      ],
    }],
    kept && mayDownload && ["download", { label: t("menu.download"), icon: "download", shortcut: shownKey("⌘D"), onSelect: download }],
    openItems.length > 0 && ["open-with", { label: t("preview.open"), icon: "move", items: openItems }],
    file.mimeType !== FOLDER && ["approvals", { label: t("details.tabApprovals"), icon: "check", onSelect: approvals }],
    kept && can("canRename") && ["rename", { label: t("preview.rename"), icon: "edit", onSelect: () => actions.rename(file) }],
    // There while the labels are read, as the file lists' menus; a server with none, or a person whose organization has none, shows no line.
    labelsMayBe() && ["label", { label: t("labels.title"), icon: "tag", onSelect: labels }],
    // Who may not move it puts a shortcut to it in their own folders, as the head's button does.
    kept && (can("canMoveItemWithinDrive")
      ? ["move", { label: t("menu.move"), icon: "move", onSelect: () => actions.move([file]) }]
      : ["shortcut", { label: t("menu.addShortcut"), icon: "shortcut", onSelect: () => actions.addShortcut([file]) }]),
    kept && ["star", { label: file.starred ? t("menu.removeStar") : t("menu.addStar"), icon: "star", shortcut: "S", onSelect: () => void actions.star([file], true) }],
    ["info", { label: t("menu.details"), icon: "info", shortcut: "D", onSelect: details }],
    ["restrictions", { label: t("drives.restrictions"), icon: "shield", onSelect: limits }],
    tools.print && ["print", { label: t("preview.print"), icon: "print", shortcut: shownKey("⌘P"), disabled: !mayDownload || tools.print === "held", onSelect: print }],
    // A film's editors attach its caption tracks on a page of their own.
    shown === "video" && kept && can("canEdit") && ["captions", {
      label: t("captions.manage"), icon: "captions", onSelect: () => openPlace(`/drive/video/captions/edit${query({ id: file.id })}`),
    }],
  ]));
}

/** View › Comments: none shown, those open, or the resolved too; a file read with no sign-in has it too (link/linkMenus.ts). */
export const commentsLine = (talk: Pick<Commenting, "shown" | "setShown">): MenuItem => ({
  label: t("comment.comments"),
  icon: "comment",
  items: [
    { label: t("comment.hide"), checked: talk.shown === "hidden", onSelect: () => talk.setShown("hidden") },
    { label: t("comment.show"), checked: talk.shown === "open", onSelect: () => talk.setShown("open") },
    "separator",
    { label: t("comment.showAll"), checked: talk.shown === "all", onSelect: () => talk.setShown("all") },
  ],
});

function viewItems({ shown, broken, tools, zoom, thumbnails, film: beside, talk, stepZoom, resetZoom, fullScreen }: Viewing): MenuItem[] {
  const items: MenuItem[] = [];
  if (thumbnails) items.push({ label: t("preview.show"), icon: "eye", items: [thumbnails] }, "separator");
  // A film's own: its captions shown, and beside it its transcript and chapters; its speed.
  const film = shown === "video" ? document.querySelector<HTMLVideoElement>(".preview .pv-video") : null;
  if (film) {
    const tracks = [...film.textTracks];
    items.push(
      { label: t("preview.show"), icon: "eye", items: [{
        label: t("preview.captions"), checked: tracks.some((track) => track.mode === "showing"), disabled: !tracks.length,
        onSelect: () => switchCaptions(film),
      }, ...(beside.length ? ["separator" as const, ...beside] : [])] },
      { label: t("preview.speed"), icon: "play", items: [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2].map((rate): MenuItem => ({
        label: t("preview.rateX", { rate }), checked: film.playbackRate === rate, onSelect: () => (film.playbackRate = rate),
      })) },
      "separator",
    );
  }
  if (!broken) items.push(commentsLine(talk), "separator");
  if (tools.zoom) {
    items.push({
      label: t("preview.zoom"),
      icon: "zoomIn",
      items: [
        { label: t("preview.zoomIn"), icon: "zoomIn", shortcut: "+", onSelect: () => stepZoom(1) },
        { label: t("preview.zoomOut"), icon: "zoomOut", shortcut: "-", disabled: zoom <= (shown === "image" ? 100 : 50), onSelect: () => stepZoom(-1) },
        { label: t("preview.zoomReset"), icon: "zoomReset", disabled: zoom === 100, onSelect: resetZoom },
      ],
    });
  }
  if (film) items.push({ label: t("preview.pip"), icon: "open", onSelect: () => void film.requestPictureInPicture?.().catch(() => undefined) });
  items.push({ label: t("preview.fullScreen"), icon: "fullScreen", onSelect: fullScreen });
  return items;
}
