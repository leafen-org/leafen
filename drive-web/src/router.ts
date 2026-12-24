// The screens' addresses: the drive reads its page from the address, as the
// server serves every page address the same document.
import { useEffect, useState } from "react";

export type Route =
  | { page: "root" }
  | { page: "home" }
  | { page: "my-drive" }
  | { page: "folder"; id: string }
  | { page: "recent" }
  | { page: "starred" }
  | { page: "shared-with-me" }
  | { page: "workspaces" }
  | { page: "shared-drives"; hidden: boolean }
  | { page: "app-files"; text: string }
  | { page: "trash"; driveId?: string }
  | { page: "workspace"; id: string }
  | { page: "settings" }
  | { page: "search"; text: string }
  | { page: "file"; id: string }
  | { page: "sign"; id: string }
  | { page: "activity" }
  | { page: "admin"; section: string }
  | { page: "storage" }
  | { page: "spam" }
  | { page: "restore" }
  | { page: "captions"; id: string };

export function readRoute(address: string): Route {
  const path = address.split("?")[0];
  const parts = path.replace(/\/+$/, "").split("/").filter(Boolean);
  const [, first, second, third, fourth] = parts;
  switch (first) {
    case undefined:
      return { page: "root" };
    case "home":
    case "my-drive":
    case "recent":
    case "starred":
    case "shared-with-me":
    case "spam":
    case "settings":
      return { page: first };
    case "search":
      return { page: "search", text: new URLSearchParams(window.location.search).get("q") ?? "" };
    case "folders":
      return second ? { page: "folder", id: second } : { page: "my-drive" };
    case "workspaces":
      return second ? { page: "workspace", id: second } : { page: "workspaces" };
    case "file":
      return second === "d" && third ? { page: fourth === "sign" ? "sign" : "file", id: third } : { page: "my-drive" };
    case "shared-drives":
      return { page: "shared-drives", hidden: false };
    // Installed apps' files, and a search among them.
    case "apps":
      return { page: "app-files", text: new URLSearchParams(address.split("?")[1] ?? "").get("q") ?? "" };
    case "shared-drives-hidden":
      return { page: "shared-drives", hidden: true };
    case "trash":
      return { page: "trash", driveId: second };
    case "activity":
      return { page: "activity" };
    case "ac":
      return { page: "admin", section: parts.slice(2).join("/") };
    case "restore":
      return { page: "restore" };
    // A film's caption tracks, on a page of their own (/video/captions/edit?id=…).
    case "video":
      return second === "captions" ? { page: "captions", id: new URLSearchParams(address.split("?")[1] ?? "").get("id") ?? "" } : { page: "my-drive" };
    case "storage":
    case "quota":
      return { page: "storage" };
  }
  return { page: "my-drive" };
}

/** Goes to an address of the screens without loading the page again. */
export function go(path: string, replace = false): void {
  if (replace) window.history.replaceState(null, "", path);
  else window.history.pushState(null, "", path);
  window.dispatchEvent(new PopStateEvent("popstate"));
}

/** The route the address names, following the history. */
export function useRoute(): Route {
  const [route, setRoute] = useState(() => readRoute(window.location.pathname + window.location.search));
  useEffect(() => {
    const follow = () => setRoute(readRoute(window.location.pathname + window.location.search));
    window.addEventListener("popstate", follow);
    return () => window.removeEventListener("popstate", follow);
  }, []);
  return route;
}

export function folderPath(id: string, rootId: string): string {
  return id === rootId ? "/drive/my-drive" : `/drive/folders/${id}`;
}
