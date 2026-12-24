// The page's frame: the head with the search box and the settings menu, and
// the left side with New and the places of the drive.
import { useServiceAnswers } from "@leafen/shared-web/serverServices";
import { leaveFor, openPlace } from "./openPlace";
import { useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { EarlyAccess } from "@leafen/shared-web/earlyAccess";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { madeHere } from "@leafen/shared-web/offlineKept";
import { makesHere } from "@leafen/shared-web/offlineMade";
import { endOf, startOf } from "@leafen/shared-web/readingSides";
import { formatSize } from "../format";
import { language, t } from "../i18n";
import { useOffline } from "../offline/offline";
import { OfflineStatus } from "../offline/OfflineStatus";
import { Icon, KindIcon, type IconName } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { menuInOrder, placesInParts, type PlaceName } from "../menuOrder";
import { useActions } from "../files/actions";
import { pickedFiles } from "../files/dropped";
import { shownKey } from "../files/fileMenu";
import { kinds as officeKinds, useEditor, type OfficeKind } from "../files/editors";
import { newOfficeFile } from "../files/newOfficeFile";
import { ShortcutsDialog } from "../dialogs/Shortcuts";
import { go } from "../router";
import { useDrive } from "../state";
import { AccountMenu } from "./AccountMenu";
import { announce } from "./announcing";
import { NavBranch } from "./NavTree";
import { SearchBox } from "./SearchBox";
import { ImportDialog, importSources } from "../dialogs/ImportDialog";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { useTreeKeys } from "./treeKeys";
import { makeInApp, useInstalledApps } from "../files/apps";
import { useSetupLine } from "../files/SetupCards";
import { useAppPlaces } from "../files/appPlaces";
import { FEEDBACK_URL, guideUrl, LICENSE_URL, openOutside } from "./guide";

/** `alone`: over a page of its own, with no search. */
export function Header({ session, initialSearch, alone = false, onPlaces }: {
  session: Session; initialSearch: string; alone?: boolean;
  /** Opens the places over the page, in a window too narrow to keep them beside it. */
  onPlaces?: () => void;
}) {
  const { about, openDialog, settings } = useDrive();
  const [menu, setMenu] = useState<{ x: number; end: number; y: number } | null>(null);
  const [helpAt, setHelpAt] = useState<{ x: number; y: number } | null>(null);
  const setup = useSetupLine();
  // The help menu: the setup guide's line while it has cards, the drive's chapter, the license, feedback.
  const help: MenuItem[] = [
    ...(setup
      ? [{ label: t(setup.hidden ? "help.setupShow" : "help.setupHide"), icon: <span className="setup-progress" style={{ ["--done" as string]: `${setup.percent}%` }} aria-hidden />, onSelect: setup.toggle }, "separator" as const]
      : []),
    { label: t("help.help"), onSelect: () => openOutside(guideUrl()) },
    "separator",
    { label: t("help.license"), onSelect: () => openOutside(LICENSE_URL) },
    "separator",
    { label: t("help.feedback"), onSelect: () => openOutside(FEEDBACK_URL) },
  ];
  const administrator = about.leafenOrganization?.administrator === true;
  const serverAdmin = useServerAdministrator();
  // The settings' menu: its lines words alone, with no marks, keys or lines
  // between.
  const gear: MenuItem[] = [
    { label: t("gear.settings"), onSelect: () => go("/drive/settings") },
    ...(settings.organization.restoreVersions ? [{ label: t("gear.restore"), onSelect: () => go("/drive/restore") }] : []),
    // The console opens in a new tab.
    ...(administrator ? [{ label: t("gear.adminConsole"), onSelect: () => openPlace("/drive/ac") }] : []),
    // The server's administrator goes on to the server's management page, in the same tab.
    ...(serverAdmin ? [{ label: t("gear.serverAdmin"), onSelect: () => leaveFor(serverAdminFromHere()) }] : []),
    { label: t("gear.shortcuts"), onSelect: () => openDialog(<ShortcutsDialog />) },
  ];
  return (
    <header className="header">
      {onPlaces && (
        <button className="icon-button places-button" aria-label={t("admin.menu")} onClick={onPlaces}>
          <Icon name="menu" />
        </button>
      )}
      <button className="brand" onClick={() => go("/drive/home")}>
        <img className="brand-mark" src={serviceIconUrl("drive", 40)} srcSet={serviceIconSrcSet("drive", 40)} alt="" width={40} height={40} />
        <span className="brand-words">
          <span className="brand-name">{t("app.name")}</span>
          <EarlyAccess service="drive" language={language()} />
        </span>
      </button>
      {alone ? (
        <span className="grow" />
      ) : (
        <SearchBox initial={initialSearch} />
      )}
      <div className="header-tools">
        <OfflineStatus />
        <button
          className="icon-button"
          aria-label={t("header.help")}
          aria-haspopup="menu"
          onClick={(event) => {
            const box = event.currentTarget.getBoundingClientRect();
            setHelpAt({ x: startOf(box), y: box.bottom });
          }}
        >
          <Icon name="help" />
        </button>
        <button
          className="icon-button gear-button"
          aria-label={t("header.settings")}
          aria-haspopup="menu"
          onClick={(event) => {
            // Under the button from its start, or ending where it ends where the window has no room for it.
            const box = event.currentTarget.getBoundingClientRect();
            setMenu({ x: startOf(box), end: endOf(box), y: box.bottom });
          }}
        >
          <Icon name="settings" />
        </button>
        <AccountMenu session={session} />
      </div>
      {menu && <Menu label={t("header.settings")} items={gear} x={menu.x} end={menu.end} y={menu.y} onClose={() => setMenu(null)} className="gear-menu" />}
      {helpAt && <Menu items={help} x={helpAt.x} y={helpAt.y} onClose={() => setHelpAt(null)} label={t("header.help")} className="help-menu" />}
    </header>
  );
}

/** What New offers, for its keys (^C then F, U, I, T, S, P, H). */
export type NewCommands = { folder: () => void; uploadFile: () => void; uploadFolder: () => void; make: (kind: OfficeKind) => void };

const noWords = {
  folder: "new.no.folder", upload: "new.no.upload", document: "new.no.document", spreadsheets: "new.no.spreadsheet", presentation: "new.no.presentation", hwp: "new.no.document",
} as const;

/** The New menu: uploads and a folder, the office kinds, and what comes from another drive. */
export function useNewMenu(folder: string): [ReactNode, (x: number, y: number) => void, NewCommands] {
  const actions = useActions();
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);
  const files = useRef<HTMLInputElement>(null);
  const folders = useRef<HTMLInputElement>(null);
  // Choosing to upload is said to a screen reader as being done while the chooser opens.
  const choose = (input: { current: HTMLInputElement | null }) => (announce(t("announce.working"), true), input.current?.click());
  const { uploadFiles, fail, openDialog, settings, place, notify, refresh } = useDrive();
  // In a folder they only see, each line says what they can't do there.
  const shut = place?.id === folder && place.shut === true;
  // One made here, without the server, no change of the drive's tells the lists of.
  const make = (office: OfficeKind) => void newOfficeFile(office, folder).then((made) => madeHere(made.id) && refresh(), fail);
  // Without the server a kind is made here once its editor is (shared-web offlineMaking.ts).
  const { on, away, list } = useOffline();
  const cut = (what: "folder" | "upload" | OfficeKind) => on && away && what !== "folder" && what !== "upload" && !makesHere(list, officeKinds[what].mimeTypes[0]);
  const no = (what: "folder" | "upload" | OfficeKind) => (shut || cut(what) ? { disabled: true, tip: t(shut ? noWords[what] : "offline.notMade") } : {});
  const offices = useEditor("document");
  const office = useServiceAnswers("office");
  const apps = useInstalledApps();
  const hangul = useEditor("hwp");
  const kind = (label: Parameters<typeof t>[0], icon: ReactElement, key: string, office: OfficeKind): MenuItem => ({
    label: t(label),
    icon,
    ...no(office),
    items: [
      {
        label: t("new.blank"),
        shortcut: shownKey(`^C ${key}`),
        disabled: !office || !settings.organization.createDocuments || !(office === "hwp" ? hangul : offices),
        onSelect: office ? () => make(office) : undefined,
      },
      {
        label: t("new.template"),
        disabled: !office || !(office === "hwp" ? hangul : offices),
        onSelect: () => openPlace(`/office/${office}?${new URLSearchParams({ ftv: "1", folder })}`),
      },
    ],
  });
  const items = menuInOrder("new", [
    ["upload-file", { label: t("new.uploadFile"), icon: "upload", shortcut: shownKey("^C U"), disabled: !settings.organization.createFiles, onSelect: () => choose(files), ...no("upload") }],
    ["upload-folder", { label: t("new.uploadFolder"), icon: "folderUpload", shortcut: shownKey("^C I"), disabled: !settings.organization.createFiles, onSelect: () => choose(folders), ...no("upload") }],
    ["new-folder", { label: t("new.folder"), icon: "newFolder", shortcut: shownKey("^C F"), onSelect: () => actions.newFolder(folder), ...no("folder") }],
    // The office's kinds while the server has the office on (shared-web serverServices.ts).
    office && ["word", kind("new.word", <KindIcon kind="word" size={16} />, "T", "document")],
    office && ["excel", kind("new.excel", <KindIcon kind="excel" size={16} />, "S", "spreadsheets")],
    office && ["powerpoint", kind("new.powerpoint", <KindIcon kind="powerpoint" size={16} />, "P", "presentation")],
    // Making Hangul files is offered where the person has it on (Korean screens, or set).
    office && settings.hangulFiles && ["hangul", kind("new.hangul", <KindIcon kind="hangul" size={16} />, "H", "hwp")],
    // More: what the apps installed on the server that the person connected make, and the window for others.
    ["more-kinds", {
      label: t("new.more"),
      icon: "more",
      items: [
        ...apps.filter((app) => app.authorized).flatMap((app) =>
          (app.leafenMakes ?? []).map((make): MenuItem => ({
            label: app.leafenMakes!.length > 1 ? `${app.name} — ${make.name}` : app.name,
            icon: "open",
            disabled: !settings.organization.createFiles || shut,
            onSelect: () => makeInApp(app, make, folder),
          })),
        ),
        ...(apps.some((app) => app.authorized && app.leafenMakes?.length) ? (["separator"] as MenuItem[]) : []),
        { label: t("apps.connectMoreMenu"), icon: "plus", onSelect: () => actions.connectApps() },
      ],
    }],
    ["import", {
      label: t("new.import"),
      icon: "upload",
      disabled: !settings.organization.createFiles,
      items: importSources.map(({ source, label }) => ({ label: t(label), onSelect: () => openDialog(<ImportDialog source={source} folder={folder} />) })),
      ...no("upload"),
    }],
  ]);
  const node = (
    <>
      <input id="drive-file-input" ref={files} type="file" multiple hidden onChange={(event) => (uploadFiles(pickedFiles([...(event.target.files ?? [])]), folder), (event.target.value = ""))} />
      <input
        ref={folders}
        type="file"
        multiple
        hidden
        {...({ webkitdirectory: "" } as object)}
        onChange={(event) => (uploadFiles(pickedFiles([...(event.target.files ?? [])]), folder), (event.target.value = ""))}
      />
      {at && <Menu label={t("nav.new")} items={items} x={at.x} y={at.y} onClose={() => setAt(null)} className="new-menu" />}
    </>
  );
  const commands: NewCommands = {
    folder: () => (shut ? notify(t(noWords.folder)) : actions.newFolder(folder)),
    uploadFile: () => (shut ? notify(t(noWords.upload)) : choose(files)),
    uploadFolder: () => (shut ? notify(t(noWords.upload)) : choose(folders)),
    make: (office) => {
      if (shut || cut(office)) return notify(t(shut ? noWords[office] : "offline.notMade"));
      if (office === "hwp" ? hangul && settings.hangulFiles : offices) make(office);
    },
  };
  return [node, (x, y) => setAt({ x, y }), commands];
}

/** Each place in the menu, in the parts menuOrder.ts lists them in, and the longer name its tip says where it has one. */
const places: { page: PlaceName; path: string; label: Parameters<typeof t>[0]; tip?: Parameters<typeof t>[0]; icon: IconName }[] = [
  { page: "home", path: "/drive/home", label: "nav.home", icon: "home" },
  { page: "activity", path: "/drive/activity", label: "nav.activity", icon: "activity" },
  { page: "workspaces", path: "/drive/workspaces", label: "nav.workspaces", icon: "workspaces" },
  { page: "my-drive", path: "/drive/my-drive", label: "nav.myDrive", icon: "drive" },
  { page: "shared-drives", path: "/drive/shared-drives", label: "nav.sharedDrives", icon: "sharedDrive" },
  { page: "shared-with-me", path: "/drive/shared-with-me", label: "nav.sharedWithMe", tip: "nav.tip.sharedWithMe", icon: "people" },
  { page: "app-files", path: "/drive/apps", label: "nav.appFiles", tip: "nav.tip.appFiles", icon: "apps" },
  { page: "recent", path: "/drive/recent", label: "nav.recent", tip: "nav.tip.recent", icon: "clock" },
  { page: "starred", path: "/drive/starred", label: "nav.starred", icon: "star" },
  { page: "spam", path: "/drive/spam", label: "nav.spam", icon: "spam" },
  { page: "trash", path: "/drive/trash", label: "nav.trash", tip: "nav.tip.trash", icon: "trash" },
  { page: "storage", path: "/drive/storage", label: "nav.storage", icon: "cloud" },
];

export function Nav({ onNew, noNew = false, open = false, onClose }: {
  /** Nothing can be made here: a shared drive by who may make none. */
  noNew?: boolean;
  onNew: (x: number, y: number) => void;
  /** Open over the page, where the window is too narrow to keep it beside. */
  open?: boolean; onClose?: () => void;
}) {
  const box = useRef<HTMLElement>(null);
  useEffect(() => {
    if (!open) return;
    const before = document.activeElement;
    box.current?.querySelector<HTMLElement>(".new-button")?.focus({ preventScroll: true });
    return () => {
      if (before instanceof HTMLElement && (!document.activeElement || document.activeElement === document.body)) before.focus({ preventScroll: true });
    };
  }, [open]);
  const { about, settings } = useDrive();
  const administrator = about.leafenOrganization?.administrator === true;
  const tree = useTreeKeys();
  // Someone no app gave a file has no such place.
  const appPlaces = useAppPlaces();
  const here = window.location.pathname;
  const used = Number(about.storageQuota.usage);
  const limit = about.storageQuota.limit === undefined ? undefined : Number(about.storageQuota.limit);
  return (
    <nav ref={box} className={`nav${open ? " open" : ""}`} aria-label={t("app.name")} onKeyDown={(event) => event.key === "Escape" && onClose?.()}>
      {/* Its menu opens over it, its corner on the button's. */}
      <button
        className="new-button" aria-haspopup="menu" disabled={noNew} data-tip={noNew ? t("refused.policy") : undefined}
        onClick={(event) => ((box) => onNew(startOf(box), box.top))(event.currentTarget.getBoundingClientRect())}
      >
        <Icon name="plus" size={24} />
        <span>{t("nav.new")}</span>
      </button>
      <ul className="nav-list" aria-label={t("nav.places")} {...tree}>
        {placesInParts(places.filter((place) => (place.page !== "workspaces" || settings.showWorkspaces) && (place.page !== "app-files" || Boolean(appPlaces?.length))), (place) => place.page).flatMap(({ rows }, part, parts) =>
          rows.map((place, index) => {
            const ends = part < parts.length - 1 && index === rows.length - 1;
            // A folder's page, in My Drive, a shared drive or shared with the person, has no place of the tree current; nor has the
            // page of hidden shared drives, which the list has no line for.
            const current =
              here === place.path ||
              (place.page === "workspaces" && here.startsWith("/drive/workspaces")) ||
              (place.page === "trash" && here.startsWith("/drive/trash/"));
            if (place.page === "my-drive" || place.page === "shared-drives") {
              const mine = place.page === "my-drive";
              return (
                <NavBranch
                  key={place.path}
                  current={current} ends={ends}
                  branch={{ id: mine ? about.rootFolderId : "shared-drives", name: t(place.label), path: place.path, icon: { name: place.icon }, inside: mine ? "folders" : "drives" }}
                />
              );
            }
            return (
              <li key={place.path} role="none" className={ends ? "part-end" : undefined}>
                <button className={`nav-item${current ? " current" : ""}`} role="treeitem" tabIndex={-1} aria-level={1} aria-selected={current} aria-current={current ? "page" : undefined}
                  data-tip={t(place.tip ?? place.label)} onClick={() => go(place.path)}>
                  <Icon name={place.icon} />
                  <span>{t(place.label)}</span>
                </button>
              </li>
            );
          }))}
      </ul>
      <div className={`storage${limit === undefined ? " unlimited" : ""}`}>
        {limit !== undefined && (
          <div className={`storage-bar${used >= limit * 0.9 ? " near" : ""}`} aria-hidden>
            <span style={{ width: `${Math.min(100, Math.max(1, limit ? (used / limit) * 100 : 100))}%` }} />
          </div>
        )}
        <span className="muted">
          {limit === undefined ? t("nav.storageUsed", { used: formatSize(used) }) : t("nav.storageUsedOf", { used: formatSize(used), limit: formatSize(limit) })}
        </span>
      </div>
      {administrator && (
        <button className="nav-item nav-console" onClick={() => openPlace("/drive/ac")}>
          <Icon name="settings" />
          <span>{t("gear.adminConsole")}</span>
        </button>
      )}
    </nav>
  );
}
