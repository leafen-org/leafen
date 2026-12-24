// What only an app does with its files (appPlaces.ts), however the person asks
// for it — a menu, a button, a key, a drag, a paste: the action says that the
// app manages the file, and does nothing.
import type { DriveFile } from "../driveTypes";
import { t } from "../i18n";
import { openPlace } from "../shell/openPlace";
import type { ToastAction } from "../state";
import { appManages, heldByApp, type AppPlace } from "./appPlaces";

/** Everything but opening, reading, downloading and copying it. */
const appsOwn = new Set(["rename", "star", "removeFromView", "color", "moveTo", "moveNow", "move", "addShortcut", "pasteShortcuts", "pasteCopies", "share", "askAccess", "report",
  "block", "copyLink", "label", "addToWorkspace", "newWorkspaceWith", "trash", "takeOut", "restore", "deleteForever", "lock", "unlock", "versions"]);

const isFile = (one: unknown): one is DriveFile => typeof one === "object" && one !== null;

/** The actions, each of those saying so of an app's file, and `appManages`, which says it. */
export function leavingToApps<Acts extends object>(acts: Acts, notify: (text: string, actions?: ToastAction[]) => void): Acts & { appManages: (app: AppPlace) => void } {
  const says = (app: AppPlace) => notify(appManages(app), app.path ? [{ label: t("apps.files.open"), run: () => openPlace(app.path ?? "") }] : []);
  const held = Object.fromEntries(Object.entries(acts).map(([name, act]) => [name, !appsOwn.has(name) ? act : (...given: unknown[]) => {
    // Of copies pasted, only the folder they go to is changed.
    const app = heldByApp((name === "pasteCopies" ? given.slice(1) : given).flat().filter(isFile));
    return app ? says(app) : (act as (...given: unknown[]) => unknown)(...given);
  }]));
  return { ...(held as Acts), appManages: says };
}
