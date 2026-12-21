// The preview's menus: what each offers for the file it shows and the way
// it is shown. A file in the trash is only looked at, as the original's: its
// approvals, its labels, its details and limits, and printing it.
import { FOLDER, query, type DriveFile, type FileCapabilities } from "../api";
import { switchCaptions } from "../captions/tracks";
import type { Actions } from "../files/actions";
import { shownKey } from "../files/fileMenu";
import { t } from "../i18n";
import { labelsMayBe } from "../labels/labelsApi";
import type { MenuItem } from "../Menu";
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
  // As the original's: what works on the file, then its notices apart; help leads to Leafen's own feedback.
  const tools: MenuItem[] = now.tools.find ? [{ label: t("preview.find"), icon: "search", shortcut: shownKey("⌘F"), onSelect: now.find }] : [];
  if (now.sign) tools.push(now.sign);
  if (tools.length) tools.push("separator");
  menus.push(["tools", [...tools, { label: t("comment.notices"), icon: "activity", onSelect: now.notices }]]);
  const feedback: MenuItem = { label: t("help.feedback"), icon: "comment", onSelect: () => openOutside(FEEDBACK_URL) };
  menus.push(["help", [feedback, "separator", { label: t("gear.shortcuts"), icon: "keyboard", shortcut: shownKey("⌘/"), onSelect: now.shortcuts }]]);
  return menus;
}

function fileItems(file: DriveFile, { shown, openItems, mayDownload, tools, actions, download, print, details, approvals, limits, labels }: Viewing): MenuItem[] {
  const can = (name: keyof FileCapabilities) => file.capabilities?.[name] !== false;
  const items: MenuItem[] = openItems.length ? [{ label: t("preview.open"), icon: "move", items: openItems }, "separator"] : [];
  if (!file.trashed) {
    items.push({
      label: t("menu.share"),
      icon: "share",
      items: [
        { label: t("menu.share"), icon: "share", disabled: !can("canShare"), onSelect: () => actions.share(file) },
        { label: t("menu.copyLink"), icon: "link", onSelect: () => void actions.copyLink([file]) },
      ],
    });
  }
  if (mayDownload && !file.trashed) items.push({ label: t("menu.download"), icon: "download", shortcut: shownKey("⌘D"), onSelect: download });
  // Approvals go with sharing and downloading, as the original's groups them.
  if (file.mimeType !== FOLDER) items.push({ label: t("details.tabApprovals"), icon: "check", onSelect: approvals });
  if (items.at(-1) !== "separator") items.push("separator");
  // There while the labels are read, as the file lists' menus (files/fileMenu.tsx).
  if (labelsMayBe()) items.push({ label: t("labels.title"), icon: "tag", onSelect: labels });
  if (file.trashed) {
    if (items.at(-1) !== "separator") items.push("separator");
  } else {
    items.push(
      { label: t("preview.rename"), icon: "edit", disabled: !can("canRename"), onSelect: () => actions.rename(file) },
      { label: t("menu.move"), icon: "move", disabled: !can("canMoveItemWithinDrive"), onSelect: () => actions.move([file]) },
      { label: file.starred ? t("menu.removeStar") : t("menu.addStar"), icon: "star", shortcut: "S", onSelect: () => void actions.star([file], true) },
      "separator",
    );
  }
  items.push({ label: t("menu.details"), icon: "info", shortcut: "D", onSelect: details });
  items.push({ label: t("drives.restrictions"), icon: "shield", onSelect: limits });
  if (tools.print && mayDownload) items.push({ label: t("preview.print"), icon: "print", shortcut: shownKey("⌘P"), onSelect: print });
  // A film's editors attach its caption tracks on a page of their own, as the original's.
  if (shown === "video" && !file.trashed && can("canEdit")) {
    items.push({ label: t("captions.manage"), icon: "captions", onSelect: () => openPlace(`/drive/video/captions/edit${query({ id: file.id })}`) });
  }
  return items;
}

/** View › Comments: none shown, those open, or the resolved too, as the original's; a file read with no sign-in has it too (link/linkMenus.ts). */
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

function viewItems({ shown, broken, tools, zoom, thumbnails, talk, stepZoom, resetZoom, fullScreen }: Viewing): MenuItem[] {
  const items: MenuItem[] = [];
  if (thumbnails) items.push({ label: t("preview.show"), icon: "eye", items: [thumbnails] }, "separator");
  // A film's own, as the original's: its captions shown, its speed; its transcript and chapters are made by AI (left out).
  const film = shown === "video" ? document.querySelector<HTMLVideoElement>(".preview .pv-video") : null;
  if (film) {
    const tracks = [...film.textTracks];
    items.push(
      { label: t("preview.show"), icon: "eye", items: [{
        label: t("preview.captions"), checked: tracks.some((track) => track.mode === "showing"), disabled: !tracks.length,
        onSelect: () => switchCaptions(film),
      }] },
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
