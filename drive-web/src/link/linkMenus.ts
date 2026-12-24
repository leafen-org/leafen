// The head's menus of a file read with no sign-in: File — downloading it, its
// details dimmed as they are a signed-in person's, and printing it —; View — a
// PDF's thumbnails, its comments hidden, shown or all of them, a page's size by
// steps, the full screen —; Tools, finding in it where its kind has words; and
// Help — sending Leafen a word, reporting the file to the server's
// administrators, and the keys.
import { shownKey } from "../files/fileMenu";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import type { HeadMenu } from "../preview/Head";
import type { Tools } from "../preview/kinds";
import { FEEDBACK_URL, openOutside } from "../shell/guide";

export type LinkViewing = {
  tools: Tools;
  mayDownload: boolean;
  /** A PDF's pages small beside it: shown or not, and the way to change it. */
  thumbnails: MenuItem | null;
  /** A film's transcript and chapters, shown or not. */
  film: MenuItem[];
  /** The comments beside it, read as anyone who may view it reads them: the preview's View › Comments (preview/menus.ts). */
  comments: MenuItem | null;
  zoom: number;
  download: () => void;
  print: () => void;
  stepZoom: (by: 1 | -1) => void;
  resetZoom: () => void;
  fullScreen: () => void;
  find: () => void;
  shortcuts: () => void;
  /** Reports the file to the server's administrators (LinkReport.tsx). */
  report: () => void;
};

export function linkMenus(now: LinkViewing): [HeadMenu, MenuItem[]][] {
  const file: MenuItem[] = [];
  if (now.mayDownload) file.push({ label: t("menu.download"), icon: "download", shortcut: shownKey("⌘D"), onSelect: now.download });
  file.push({ label: t("menu.details"), icon: "info", shortcut: "D", disabled: true });
  if (now.tools.print === true && now.mayDownload) file.push({ label: t("preview.print"), icon: "print", shortcut: shownKey("⌘P"), onSelect: now.print });
  const view: MenuItem[] = [];
  const beside = now.thumbnails ? [now.thumbnails] : now.film;
  if (beside.length) view.push({ label: t("preview.show"), icon: "eye", items: beside }, "separator");
  if (now.comments) view.push(now.comments, "separator");
  if (now.tools.zoom === "steps") {
    view.push({
      label: t("preview.zoom"),
      icon: "zoomIn",
      items: [
        { label: t("preview.zoomIn"), icon: "zoomIn", shortcut: "+", onSelect: () => now.stepZoom(1) },
        { label: t("preview.zoomOut"), icon: "zoomOut", shortcut: "-", onSelect: () => now.stepZoom(-1) },
        { label: t("preview.zoomReset"), icon: "zoomReset", disabled: now.zoom === 100, onSelect: now.resetZoom },
      ],
    });
  }
  view.push({ label: t("preview.fullScreen"), icon: "fullScreen", onSelect: now.fullScreen });
  const menus: [HeadMenu, MenuItem[]][] = [["file", file], ["view", view]];
  if (now.tools.find) menus.push(["tools", [{ label: t("preview.find"), icon: "search", shortcut: shownKey("⌘F"), onSelect: now.find }]]);
  menus.push(["help", [
    { label: t("help.feedback"), icon: "comment", onSelect: () => openOutside(FEEDBACK_URL) },
    { label: t("link.report"), icon: "warning", onSelect: now.report },
    "separator",
    { label: t("gear.shortcuts"), icon: "keyboard", shortcut: shownKey("⌘/"), onSelect: now.shortcuts },
  ]]);
  return menus;
}
