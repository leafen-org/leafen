// Leafen Drive's screens: the signed-in person's drive, each page by its
// address, inside the frame every page shares.
import { useEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { followSessionRenewals, followStoredSession, loadSession } from "@leafen/shared-web/authSessionStore";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { documentDirectionForLanguage } from "@leafen/shared-web/languages";
import { useAccountLanguage } from "./shell/accountLanguage";
import { api, downloadFrom, onSignedOut, type About, type Settings as SettingsShape } from "./api";
import { ApiError, saidOf } from "./refusals";
import { Details } from "./files/Details";
import { FileView } from "./files/FileView";
import { t, useLanguage, type MessageKey } from "./i18n";
import { Icon } from "./icons";
import { useTabTitle } from "./shell/tabTitle";
import { readLabels } from "./labels/labelsApi";
import { go, useRoute, type Route } from "./router";
import { Header, Nav, useNewMenu, type NewCommands } from "./shell/Chrome";
import { focusIn, sendList, stepRegion, useAppKeys } from "./shell/keys";
import { ShortcutsDialog } from "./dialogs/Shortcuts";
import type { DetailsTab } from "./state";
import { Imports } from "./shell/Imports";
import { Toasts } from "./shell/Overlays";
import { Uploads } from "./shell/Uploads";
import { ServerBand } from "./shell/ServerBand";
import { StorageBand } from "./shell/StorageBand";
import { SkipLinks } from "./shell/SkipLinks";
import { announce, Announcer } from "./shell/announcing";
import { pointOf } from "./shell/pointOf";
import "./shell/a11y.css";
import { DriveProvider, onPhone, useDrive } from "./state";
import { useDriveActions } from "./drives/driveActions";
import { SharedDrives } from "./drives/SharedDrives";
import { Storage } from "./views/Storage";
import { PathBar } from "./shell/PathBar";
import { Spam } from "./views/Spam";
import { Trash } from "./views/Trash";
import { ActivityPage } from "./views/ActivityPage";
import { Home } from "./views/Home";
import { Preview } from "./preview/Preview";
import { SignPage } from "./signing/SignPage";
import { PreviewHost } from "./preview/PreviewHost";
import { AccessNeeded } from "./views/AccessNeeded";
import { closePreview, usePreviewed } from "./preview/store";
import { Restore } from "./views/Restore";
import { Settings } from "./views/Settings";
import { WorkspacePage, Workspaces } from "./views/Workspaces";
import { editorsAvailable, forgetEditors, readFontsAhead } from "./files/editors";
import { startOffline } from "./offline/offline";
import { AdminConsole } from "./admin/AdminConsole";
import { CaptionsPage } from "./captions/CaptionsPage";
import { Framed, framed } from "./views/Framed";
import { Downloads } from "./shell/Downloads";
import { Tips } from "./shell/Tips";
import { LinkPage } from "./link/LinkPage";

/** The signed-in session, kept in step with sign-ins and renewals in other tabs. */
function useSession(): Session | null {
  const [session, setSession] = useState<Session | null>(() => loadSession());
  useEffect(() => followStoredSession(() => session, setSession), [session]);
  useEffect(() => (session ? followSessionRenewals(session) : undefined), [session]);
  return session;
}

/** The drive couldn't be opened: turned off for the person by an administrator, or why else, with another try. */
function Closed({ error }: { error: unknown }) {
  const off = error instanceof ApiError && error.reason === "domainPolicy";
  return (
    <main className="center-page">
      {off && <h1>{t("app.offTitle")}</h1>}
      <p>{off ? t("app.offBody") : t("toast.failed", { message: saidOf(error) })}</p>
      <button className="pill-button primary" onClick={() => window.location.reload()}>
        {t("app.again")}
      </button>
    </main>
  );
}

export function App() {
  const session = useSession();
  // What the drive told about the person and their settings, for whom it was.
  const [loaded, setLoaded] = useState<{ about: About; settings: SettingsShape; userId: string } | null>(null);
  const [failure, setFailure] = useState<{ error: unknown } | null>(null);
  // The sign-in the server ended or let run out, which no longer opens anything: a page goes to the sign-in screen
  // then (main.tsx), and a dialog framed in an editor's page says so.
  const [ended, setEnded] = useState<string | null>(null);
  useEffect(() => onSignedOut(setEnded), []);
  const language = useAccountLanguage(session?.user.id ?? "");
  const spoken = useLanguage(language);
  useEffect(() => {
    document.documentElement.lang = language;
    document.documentElement.dir = documentDirectionForLanguage(language);
    // The installed app's name in the screens' language: the Korean manifest for Korean (vite.config.ts).
    const manifest = document.querySelector<HTMLLinkElement>('link[rel="manifest"]');
    const href = manifest?.getAttribute("href");
    if (manifest && href) manifest.setAttribute("href", href.replace(/manifest(\.ko)?\.webmanifest/, language.split("-")[0] === "ko" ? "manifest.ko.webmanifest" : "manifest.webmanifest"));
  }, [language]);
  // Whether the office's editors are there is known before a file is opened.
  // Asked again for someone else: the packages' addresses are the person's.
  // A dialog framed in an editor's page opens no file: it leaves that to the editor, which has them already.
  const userId = session?.user.id ?? "";
  useEffect(() => {
    forgetEditors();
    if (userId && !framed) void editorsAvailable().then(() => readFontsAhead(language)).catch(() => undefined);
  }, [userId, language]);
  useEffect(() => {
    if (!session) return;
    let live = true;
    Promise.all([api.about(), api.settings()]).then(
      // Screens in Korean offer making Hangul files from then on (the server keeps it).
      async ([about, settings]) => {
        if (settings.hangulFiles === null && language.toLowerCase().startsWith("ko")) {
          settings = await api.saveSettings({ hangulFiles: true }).catch(() => settings);
        }
        if (live) setLoaded({ about, settings, userId: session.user.id });
      },
      (error: unknown) => live && setFailure({ error }),
    );
    return () => {
      live = false;
    };
  }, [session]);
  // What is kept here to open offline is this person's alone, and only while their organization allows it. Files of a
  // sign-in the server ended go with the answer that says so (public/sw.js).
  const offline = loaded?.userId === userId ? loaded.settings.organization.offline : null;
  useEffect(() => {
    if (!framed && (!userId || offline !== null)) void startOffline(userId, offline ?? false).catch(() => undefined);
  }, [userId, offline]);
  if (!spoken) return null;
  // No one signed in: what the address names, where anyone with the link may open it (link/).
  if (!session) return <LinkPage />;
  if (ended === session.token) {
    return (
      <main className="center-page">
        <p>{t("app.signInEnded")}</p>
        <button className="pill-button primary" onClick={leaveForSignIn}>
          {t("app.signIn")}
        </button>
      </main>
    );
  }
  // Signed in, the band of the server's standing is over every screen — but
  // a dialog framed in an editor's page, which has the band already.
  return (
    <>
      {!framed && <ServerBand />}
      <Tips />
      {failure ? (
        <Closed error={failure.error} />
      ) : !loaded || loaded.userId !== session.user.id ? (
        // Someone else signing in in another tab starts the drive anew as
        // them, nothing of the one before kept on screen meanwhile.
        framed ? null : <main className="center-page muted">{t("app.loading")}</main>
      ) : (
        <DriveProvider key={session.user.id} about={loaded.about} initialSettings={loaded.settings}>
          <Frame session={session} />
        </DriveProvider>
      )}
    </>
  );
}

function Frame({ session }: { session: Session }) {
  const route = useRoute();
  const drive = useDrive();
  const previewed = usePreviewed() !== null;
  // Going to another page leaves the preview over this one.
  const address = window.location.pathname + window.location.search;
  useEffect(() => closePreview, [address]);
  // The places opened over the page, in a narrow window, go as one is picked.
  const [places, setPlaces] = useState(false);
  useEffect(() => setPlaces(false), [address]);
  // On a phone the details cover the page: another page opens without them.
  useEffect(() => void (onPhone() && drive.setDetailsOpen(false)), [address]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => drive.setClosedFolder(null), [address]); // eslint-disable-line react-hooks/exhaustive-deps
  // What labels the organization has, which the menus, the lists and the search go by, as the person goes about.
  useEffect(() => readLabels(), [address]);
  const { about, settings, detailsOpen, dialog, layout } = drive;
  const told = useRef(layout);
  useEffect(() => {
    if (told.current === layout) return;
    told.current = layout;
    announce(t(layout === "list" ? "announce.list" : "announce.grid"));
  }, [layout]);
  const folder = route.page === "folder" ? route.id : about.rootFolderId;
  const [newMenu, openFolderNew, make] = useNewMenu(folder);
  const driveActions = useDriveActions();
  // On the shared drives page, New makes a shared drive, as the original's does.
  const makesDrives = about.canCreateDrives !== false;
  const openNew = (x: number, y: number) => (route.page === "shared-drives" ? makesDrives && driveActions.create() : openFolderNew(x, y));
  useFrameKeys(openNew, make);
  useEffect(() => {
    if (route.page === "root") go(settings.startPage === "my-drive" ? "/drive/my-drive" : "/drive/home", true);
  }, [route.page, settings.startPage]);
  // A file's webContentLink in the API: its page with the download begun, once.
  const taken = route.page === "file" && new URLSearchParams(window.location.search).get("download") === "1" ? route.id : "";
  useEffect(() => {
    if (!taken) return;
    go(window.location.pathname, true);
    void api.contentLink(taken).then((found) => downloadFrom(found, ""), (error: unknown) => drive.fail(error));
  }, [taken]);
  useEffect(() => {
    const root = document.documentElement;
    root.dataset.density = settings.density;
    const dark = settings.appearance === "dark" || (settings.appearance === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
    // A framed dialog takes the theme of the page it is framed in, whose frame is see-through only so.
    const theme = framed ? new URLSearchParams(window.location.search).get("theme") : null;
    root.dataset.theme = theme === "dark" || theme === "light" ? theme : dark ? "dark" : "light";
    if (framed) root.dataset.framed = "1";
    // Leafen's own colours, the other set: ?palette=leafen once, kept in this browser; ?palette=original goes back.
    const asked = new URLSearchParams(window.location.search).get("palette");
    if (asked === "original" || asked === "leafen") window.localStorage.setItem("leafen:drive:palette", asked);
    root.dataset.palette = window.localStorage.getItem("leafen:drive:palette") === "leafen" ? "leafen" : "original";
  }, [settings.density, settings.appearance]);
  if (route.page === "captions") {
    return (
      <>
        <CaptionsPage id={route.id} session={session} />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "admin") {
    return (
      <>
        <AdminConsole section={route.section} />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "file" && framed) {
    return (
      <>
        <Framed id={route.id} />
        {dialog}
      </>
    );
  }
  if (route.page === "sign") {
    return (
      <>
        <SignPage id={route.id} />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "file") {
    return (
      <>
        <Preview id={route.id} session={session} />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "folder" && drive.closedFolder?.id === route.id) {
    return (
      <>
        <AccessNeeded id={route.id} gone={drive.closedFolder.gone ? "folder" : undefined} />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "settings") {
    return (
      <>
        <Settings session={session} />
        <div className="foot-panels">
          <Downloads />
          <Uploads />
          <Imports />
        </div>
        <Announcer />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "restore") {
    // The details stay beside it where they were open, the page in the room left, as the original's.
    const beside = detailsOpen && !onPhone();
    return (
      <div className={`frame frame-alone${beside ? " with-details" : ""}`}>
        <Header session={session} initialSearch="" alone />
        <Restore />
        {beside && <Details />}
        <Toasts />
        {dialog}
      </div>
    );
  }
  return (
    <>
      <div className={`frame${detailsOpen ? " with-details" : ""}`} inert={previewed}>
        <SkipLinks onShortcuts={() => drive.openDialog(<ShortcutsDialog />)} />
        <Header session={session} initialSearch={route.page === "search" ? route.text : ""} onPlaces={() => setPlaces(true)} />
        {places && <div className="places-behind" onClick={() => setPlaces(false)} />}
        <Nav noNew={route.page === "shared-drives" && !makesDrives} onNew={(x, y) => (setPlaces(false), openNew(x, y))} open={places} onClose={() => setPlaces(false)} />
        <main className="main">
          <Page route={route} openNew={openNew} />
          {route.page !== "trash" && <PathBar />}
        </main>
        {detailsOpen && <Details />}
        {newMenu}
        <div className="foot-panels">
          <Downloads />
          <Uploads />
          <Imports />
        </div>
      </div>
      <PreviewHost />
      <Announcer />
      <Toasts />
      {dialog}
    </>
  );
}

function Page({ route, openNew }: { route: Route; openNew: (x: number, y: number) => void }) {
  const { about } = useDrive();
  useTabTitle(placeOf(route));
  const myDriveTitle = (
    <button className="crumb current lead" aria-haspopup="menu"
      onClick={(event) => {
        const { x, y } = pointOf(event);
        openNew(x, event.detail > 0 ? y + 12 : y);
      }}
    >
      {t("nav.myDrive")} <Icon name="drop" size={24} />
    </button>
  );
  switch (route.page) {
    case "root":
    case "home":
      return <Home />;
    case "my-drive":
      return <><StorageBand /><FileView source={{ kind: "folder", id: about.rootFolderId }} title={myDriveTitle} emptyTitle="empty.myDrive.title" emptyBody="empty.myDrive.body" setup /></>;
    case "folder":
      return <FileView source={{ kind: "folder", id: route.id }} emptyTitle="empty.folder.title" emptyBody="empty.folder.body" setup />;
    case "recent":
      return <FileView source={{ kind: "recent" }} title={t("nav.recent")} emptyTitle="empty.recent.title" emptyBody="empty.recent.body" />;
    case "starred":
      return <FileView source={{ kind: "starred" }} title={t("nav.starred")} emptyTitle="empty.starred.title" emptyBody="empty.starred.body" />;
    case "shared-with-me":
      return <FileView source={{ kind: "shared" }} title={t("nav.sharedWithMe")} emptyTitle="empty.shared.title" emptyBody="empty.shared.body" />;
    case "search":
      return <FileView source={{ kind: "search", text: route.text }} title={t("search.results")} emptyTitle="empty.search.title" emptyBody="empty.search.body" />;
    case "workspaces":
      return <Workspaces />;
    case "shared-drives":
      return <SharedDrives hidden={route.hidden} />;
    case "trash":
      return <Trash driveId={route.driveId} />;
    case "activity":
      return <ActivityPage />;
    case "workspace":
      return <WorkspacePage id={route.id} />;
    case "storage":
      return <Storage />;
    case "spam":
      return <Spam />;
    case "restore":
    case "file":
    case "sign":
      return null;
  }
}

/** The place a page shows, for its tab's title; a folder's (My Drive's too) is its list's to name. */
function placeOf(route: Route): string | undefined {
  const names: Partial<Record<Route["page"], MessageKey>> = {
    root: "nav.home", home: "nav.home", recent: "nav.recent", starred: "nav.starred", "shared-with-me": "nav.sharedWithMe",
    search: "search.results", workspaces: "nav.workspaces", workspace: "nav.workspaces", "shared-drives": "nav.sharedDrives",
    trash: "nav.trash", activity: "nav.activity", storage: "nav.storage", spam: "nav.spam",
  };
  if (route.page === "shared-drives" && route.hidden) return t("drives.hidden");
  const key = names[route.page];
  return key ? t(key) : undefined;
}

const densities = ["comfortable", "cozy", "compact"] as const;
const viewTabs: Record<string, DetailsTab> = { D: "details", A: "activity", E: "approvals" };
const madeKinds: Record<string, "document" | "spreadsheets" | "presentation" | "hwp"> = { T: "document", S: "spreadsheets", P: "presentation", H: "hwp" };

/** The keys every page of the drive answers, as the original's shortcuts dialog lists them. */
function useFrameKeys(openNew: (x: number, y: number) => void, make: NewCommands) {
  const { openDialog, layout, setLayout, detailsOpen, setDetailsOpen, detailsTab, setDetailsTab, settings, saveSettings, repeatLast, undoLast, redoLast } = useDrive();
  useAppKeys({
    shortcuts: () => openDialog(<ShortcutsDialog />),
    search: () => document.getElementById("drive-search")?.focus(),
    newMenu: () => {
      const box = document.querySelector(".new-button")?.getBoundingClientRect();
      openNew(box?.left ?? 16, box?.top ?? 71);
    },
    // ⇧⌘S opens the gear's menu with the keyboard on its first item, Settings, as the original's.
    settings: () => {
      document.querySelector<HTMLElement>(".gear-button")?.click();
      requestAnimationFrame(() => document.querySelector<HTMLElement>(".menu-layer .menu-item")?.focus());
    },
    undo: undoLast,
    redo: redoLast,
    view: (letter) => {
      if (letter === "L") return setLayout(layout === "list" ? "grid" : "list");
      const tab = viewTabs[letter];
      if (!tab) return;
      // As the original's: the pane opens on the tab asked; asked again, activity or approvals give way to the details, and the details stay.
      setDetailsTab(detailsOpen && detailsTab === tab ? "details" : tab);
      setDetailsOpen(true);
    },
    go: (letter) => {
      if (letter === "N" || letter === "F") focusIn(document.querySelector<HTMLElement>(".nav .nav-list"));
      else if (letter === "I") sendList("items");
      // The page's content is its items, as the original's: the one picked, or the first.
      else if (letter === "C") sendList("items");
      // The pane opens with the keyboard on its title, as the original's.
      else if (letter === "D") (setDetailsOpen(true), window.setTimeout(() => document.querySelector<HTMLElement>(".details .details-title")?.focus()));
      else if (letter === "U") focusIn(document.querySelector<HTMLElement>(".uploads:not(.downloads)"));
      else if (letter === "A") focusIn(document.querySelector<HTMLElement>(".downloads"));
      // The top of the page is its first stop, the way past the frame to the main part, as the original's.
      else if (letter === "T") focusIn(document.querySelector<HTMLElement>(".skip-links") ?? document.querySelector<HTMLElement>(".header"));
      else if (letter === "P") sendList("up");
      else if (letter === "K") repeatLast();
    },
    create: (letter) => {
      if (letter === "F") make.folder();
      else if (letter === "U") make.uploadFile();
      else if (letter === "I") make.uploadFolder();
      else if (madeKinds[letter]) make.make(madeKinds[letter]);
    },
    density: () => void saveSettings({ density: densities[(densities.indexOf(settings.density) + 1) % densities.length] }),
    regions: stepRegion,
  });
}
