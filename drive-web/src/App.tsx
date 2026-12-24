// Leafen Drive's screens: the signed-in person's drive, each page by its
// address, inside the frame every page shares.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { followSessionRenewals, followStoredSession, loadSession } from "@leafen/shared-web/authSessionStore";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { fromStart, startOf, turnPage } from "@leafen/shared-web/readingSides";
import { useAccountLanguage } from "./shell/accountLanguage";
import { api, downloadFrom, onSignedOut, type About, type Settings as SettingsShape } from "./api";
import { ApiError, saidOf } from "./refusals";
import { Details } from "./files/Details";
import { FileView } from "./files/FileView";
import { askedBefore, RiskDialog } from "./files/risky";
import { t, useLanguage, type MessageKey } from "./i18n";
import { Icon } from "./icons";
import { useTabTitle } from "./shell/tabTitle";
import { readLabels } from "./labels/labelsApi";
import { go, useRoute, type Route } from "./router";
import { Header, Nav, useNewMenu, type NewCommands } from "./shell/Chrome";
import { focusIn, sendList, stepRegion, useAppKeys } from "./shell/keys";
import { fromDetails, toDetails, toDetailsTab } from "./shell/DetailsButton";
import { ShortcutsDialog } from "./dialogs/Shortcuts";
import type { DetailsTab } from "./state";
import { Imports } from "./shell/Imports";
import { Toasts } from "./shell/Overlays";
import { Uploads } from "./shell/Uploads";
import { ServerBand } from "./shell/ServerBand";
import { StorageBand } from "./shell/StorageBand";
import { SkipLinks } from "./shell/SkipLinks";
import { useLook } from "./shell/look";
import { announce, Announcer } from "./shell/announcing";
import { pointOf } from "./shell/pointOf";
import "./shell/a11y.css";
import { detailsCover, DriveProvider, useDetailsCover, useDrive, usePlacesFolded } from "./state";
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
import { Workspaces } from "./views/Workspaces";
import { AppFiles } from "./views/AppFiles";
import { readAppPlaces } from "./files/appPlaces";
import { editorsAvailable, forgetEditors, readFontsAhead } from "./files/editors";
import { startOffline } from "./offline/offline";
import { keepImportsOf } from "./files/imports";
import { keepUploadsOf } from "./files/uploads";
import { AdminConsole } from "./admin/AdminConsole";
import { CaptionsPage } from "./captions/CaptionsPage";
import { framed } from "./framed";
import { Framed } from "./views/Framed";
import { Downloads } from "./shell/Downloads";
import { FootPanels } from "./shell/FootPanel";
import { Tips } from "./shell/Tips";
import { LinkPage } from "./link/LinkPage";
import { mayBeOpenToAnyone, shownAsTheirs } from "./link/openToAnyone";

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
  useEffect(() => turnPage(language), [language]);
  // Whether the office's editors are there is known before a file is opened.
  // Asked again for someone else: the packages' addresses are the person's.
  // A dialog framed in an editor's page opens no file: it leaves that to the editor, which has them already.
  const userId = session?.user.id ?? "";
  useEffect(() => {
    forgetEditors();
    if (userId && !framed) void editorsAvailable().then(() => readFontsAhead(language)).catch(() => undefined);
  }, [userId, language]);
  // What someone else had on its way stops as the sign-in changes, and goes from the screen.
  useEffect(() => (keepUploadsOf(userId), keepImportsOf(userId)), [userId]);
  useEffect(() => {
    // What the drive refused was the sign-in before this one.
    setFailure(null);
    if (!session) return;
    // The organization's labels are read with the person's drive, not once its page shows: a menu opened as soon as the
    // files are there knows whether there are any, and one without has no Labels line even for a moment.
    readLabels(true);
    let live = true;
    Promise.all([api.about(), api.settings()]).then(
      // Screens in Korean offer making Hangul files from then on (the server keeps it).
      async ([about, settings]) => {
        if (settings.hangulFiles === null && language.toLowerCase().startsWith("ko")) {
          settings = await api.saveSettings({ hangulFiles: true }).catch(() => settings);
        }
        shownAsTheirs();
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
  // A link anyone may open is being asked for with none (openToAnyone.ts).
  if (ended === session.token && !framed && mayBeOpenToAnyone()) return <main className="center-page muted">{t("app.loading")}</main>;
  if (ended === session.token) {
    return (
      <main className="center-page">
        <p>{t("app.signInEnded")}</p>
        <button className="pill-button primary" onClick={() => leaveForSignIn(true)}>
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
  // The page restoring versions opened as the drive starts — at its address, or again — stands alone.
  const [startedAtRestore, setStartedAtRestore] = useState(route.page === "restore");
  useEffect(() => void (route.page !== "restore" && setStartedAtRestore(false)), [route.page]);
  // Where the details cover the page, another page opens without them.
  useEffect(() => void (detailsCover() && drive.setDetailsOpen(false)), [address]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => drive.setClosedFolder(null), [address]); // eslint-disable-line react-hooks/exhaustive-deps
  // Whether an app gave the person files, which the places at the left go by, and every file they open.
  useEffect(() => void readAppPlaces(), []);
  // What labels the organization has, which the menus, the lists and the search go by, as the person goes about.
  useEffect(() => readLabels(), [address]);
  const { about, settings, detailsOpen, dialog, layout } = drive;
  const covered = useDetailsCover();
  const folded = usePlacesFolded(detailsOpen);
  const told = useRef(layout);
  useEffect(() => {
    if (told.current === layout) return;
    told.current = layout;
    announce(t(layout === "list" ? "announce.list" : "announce.grid"));
  }, [layout]);
  const folder = route.page === "folder" ? route.id : about.rootFolderId;
  const [newMenu, openFolderNew, make] = useNewMenu(folder);
  const driveActions = useDriveActions();
  // On the shared drives page, New makes a shared drive.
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
    const save = () => void api.contentLink(taken).then((found) => downloadFrom(found, ""), (error: unknown) => drive.fail(error));
    // One that may harm is asked about here too; one that can't be read says why as it is saved.
    void api.get(taken).then((file) => (askedBefore([file]).length ? drive.openDialog(<RiskDialog files={[file]} onDownload={save} />) : save()), save);
  }, [taken]);
  useLayoutEffect(() => {
    document.documentElement.dataset.density = settings.density;
  }, [settings.density]);
  useLook(session.user.id, settings.appearance);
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
        <Announcer />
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
        <Announcer />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "folder" && drive.closedFolder?.id === route.id) {
    return (
      <>
        <AccessNeeded id={route.id} gone={drive.closedFolder.gone ? "folder" : undefined} app={drive.closedFolder.app} />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "settings") {
    return (
      <>
        <Settings session={session} />
        <FootPanels>
          <Downloads />
          <Uploads />
          <Imports />
        </FootPanels>
        <Announcer />
        <Toasts />
        {dialog}
      </>
    );
  }
  if (route.page === "restore") {
    // Reached from a page whose details were open, they stay beside it, the page in the room left.
    const beside = detailsOpen && !covered && !startedAtRestore;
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
      <div className={`frame${detailsOpen ? " with-details" : ""}${folded ? " folded" : ""}`} inert={previewed}>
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
        <FootPanels>
          <Downloads />
          <Uploads />
          <Imports />
        </FootPanels>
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
      <span className="crumb-name">{t("nav.myDrive")}</span> <Icon name="drop" size={24} />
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
    // A workspace named by the address is the same page, its window open over it.
    case "workspaces":
    case "workspace":
      return <Workspaces opened={route.page === "workspace" ? route.id : null} />;
    case "shared-drives":
      return <SharedDrives hidden={route.hidden} />;
    case "app-files":
      return <AppFiles text={route.text} />;
    case "trash":
      return <Trash driveId={route.driveId} />;
    case "activity":
      return <ActivityPage />;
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
    trash: "nav.trash", "app-files": "nav.appFiles", activity: "nav.activity", storage: "nav.storage", spam: "nav.spam",
  };
  if (route.page === "shared-drives" && route.hidden) return t("drives.hidden");
  const key = names[route.page];
  return key ? t(key) : undefined;
}

const densities = ["comfortable", "cozy", "compact"] as const;
const viewTabs: Record<string, DetailsTab> = { D: "details", A: "activity", E: "approvals" };
const madeKinds: Record<string, "document" | "spreadsheets" | "presentation" | "hwp"> = { T: "document", S: "spreadsheets", P: "presentation", H: "hwp" };

/** The keys every page of the drive answers, as the shortcuts dialog lists them. */
function useFrameKeys(openNew: (x: number, y: number) => void, make: NewCommands) {
  const { openDialog, layout, setLayout, detailsOpen, setDetailsOpen, detailsTab, setDetailsTab, settings, saveSettings, repeatLast, undoLast, redoLast } = useDrive();
  useAppKeys({
    shortcuts: () => openDialog(<ShortcutsDialog />),
    search: () => document.getElementById("drive-search")?.focus(),
    newMenu: () => {
      const box = document.querySelector(".new-button")?.getBoundingClientRect();
      openNew(box ? startOf(box) : fromStart(16), box?.top ?? 71);
    },
    // ⇧⌘S opens the gear's menu with the keyboard on its first item, Settings.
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
      // The pane opens on the tab asked; asked again, activity or approvals give way to the details, and the details stay.
      setDetailsTab(detailsOpen && detailsTab === tab ? "details" : tab);
      setDetailsOpen(true);
      toDetailsTab();
    },
    go: (letter) => {
      if (letter === "N" || letter === "F") focusIn(document.querySelector<HTMLElement>(".nav .nav-list"));
      else if (letter === "I") sendList("items");
      // The page's content is its items: the one picked, or the first.
      else if (letter === "C") sendList("items");
      // The pane opens with the keyboard on its title.
      else if (letter === "D") (setDetailsOpen(true), toDetails());
      else if (letter === "U") focusIn(document.querySelector<HTMLElement>(".uploads:not(.downloads)"));
      else if (letter === "A") focusIn(document.querySelector<HTMLElement>(".downloads"));
      // The top of the page is its first stop, the way past the frame to the main part.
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
    density: () => {
      const density = densities[(densities.indexOf(settings.density) + 1) % densities.length];
      void saveSettings({ density });
      // The rows change without a word on the screen; a screen reader is told which density it now is.
      announce(t(({ compact: "announce.densityCompact", cozy: "announce.densityCozy", comfortable: "announce.densityComfortable" } as const)[density]));
    },
    regions: stepRegion,
    leaveDetails: () => (setDetailsOpen(false), fromDetails()),
  });
}
