// The page's frame: the head with the search box and the settings menu, and
// the left side with New and the places of the drive.
import { useServiceAnswers } from "@leafen/shared-web/serverServices";
import { leaveFor, openPlace } from "./openPlace";
import { useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { EarlyAccess } from "@leafen/shared-web/earlyAccess";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { formatSize } from "../format";
import { language, t } from "../i18n";
import { OfflineStatus } from "../offline/OfflineStatus";
import { Icon, KindIcon, type IconName } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { useActions } from "../files/actions";
import { pickedFiles } from "../files/dropped";
import { shownKey } from "../files/fileMenu";
import { useEditor, type OfficeKind } from "../files/editors";
import { newOfficeFile } from "../files/newOfficeFile";
import { ShortcutsDialog } from "../dialogs/Shortcuts";
import { go, type Route } from "../router";
import { useDrive } from "../state";
import { AccountMenu } from "./AccountMenu";
import { NavBranch } from "./NavTree";
import { SearchBox } from "./SearchBox";
import { ImportDialog, importSources } from "../dialogs/ImportDialog";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { useTreeKeys } from "./treeKeys";
import { makeInApp, useInstalledApps } from "../files/apps";
import { useSetupLine } from "../files/SetupCards";
import { FEEDBACK_URL, guideUrl, LICENSE_URL, openOutside } from "./guide";

/** `alone`: over a page of its own, with no search. */
export function Header({ session, initialSearch, alone = false, onPlaces }: {
  session: Session; initialSearch: string; alone?: boolean;
  /** Opens the places over the page, in a window too narrow to keep them beside it. */
  onPlaces?: () => void;
}) {
  const { about, openDialog, settings } = useDrive();
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [helpAt, setHelpAt] = useState<{ x: number; y: number } | null>(null);
  const setup = useSetupLine();
  // The help menu, as the original's: the setup guide's line while it has cards, the drive's chapter, the license, feedback.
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
  // As the original's: its lines words alone, with no marks, keys or lines between.
  const gear: MenuItem[] = [
    { label: t("gear.settings"), onSelect: () => go("/drive/settings") },
    ...(settings.organization.restoreVersions ? [{ label: t("gear.restore"), onSelect: () => go("/drive/restore") }] : []),
    // The console opens in a new tab, as the original's admin.google.com does.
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
            setHelpAt({ x: box.left, y: box.bottom });
          }}
        >
          <Icon name="help" />
        </button>
        <button
          className="icon-button gear-button"
          aria-label={t("header.settings")}
          aria-haspopup="menu"
          onClick={(event) => {
            // Under the button from its start, as the original's, or ending where it ends where the window has no room for it.
            const box = event.currentTarget.getBoundingClientRect();
            setMenu({ x: box.left + 320 > window.innerWidth - 8 ? box.right - 320 : box.left, y: box.bottom });
          }}
        >
          <Icon name="settings" />
        </button>
        <AccountMenu session={session} />
      </div>
      {menu && <Menu items={gear} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="gear-menu" />}
      {helpAt && <Menu items={help} x={helpAt.x} y={helpAt.y} onClose={() => setHelpAt(null)} label={t("header.help")} className="help-menu" />}
    </header>
  );
}

/** What New offers, for its keys (^C then F, U, I, T, S, P, H). */
export type NewCommands = { folder: () => void; uploadFile: () => void; uploadFolder: () => void; make: (kind: OfficeKind) => void };

const noWords = {
  folder: "new.no.folder", upload: "new.no.upload", document: "new.no.document", spreadsheets: "new.no.spreadsheet", presentation: "new.no.presentation", hwp: "new.no.document",
} as const;

/** The New menu: a folder, uploads, and the office kinds. */
export function useNewMenu(folder: string): [ReactNode, (x: number, y: number) => void, NewCommands] {
  const actions = useActions();
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);
  const files = useRef<HTMLInputElement>(null);
  const folders = useRef<HTMLInputElement>(null);
  const { uploadFiles, fail, openDialog, settings, place, notify } = useDrive();
  // In a folder they only see, each line says what they can't do there, as the original's.
  const shut = place?.id === folder && place.shut === true;
  const no = (what: "folder" | "upload" | OfficeKind) => (shut ? { disabled: true, tip: t(noWords[what]) } : {});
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
        onSelect: office ? () => void newOfficeFile(office, folder).catch(fail) : undefined,
      },
      {
        label: t("new.template"),
        disabled: !office || !(office === "hwp" ? hangul : offices),
        onSelect: () => openPlace(`/office/${office}?${new URLSearchParams({ ftv: "1", folder })}`),
      },
    ],
  });
  const items: MenuItem[] = [
    { label: t("new.folder"), icon: "newFolder", shortcut: shownKey("^C F"), onSelect: () => actions.newFolder(folder), ...no("folder") },
    "separator",
    { label: t("new.uploadFile"), icon: "upload", shortcut: shownKey("^C U"), disabled: !settings.organization.createFiles, onSelect: () => files.current?.click(), ...no("upload") },
    { label: t("new.uploadFolder"), icon: "folderUpload", shortcut: shownKey("^C I"), disabled: !settings.organization.createFiles, onSelect: () => folders.current?.click(), ...no("upload") },
    {
      label: t("new.import"),
      icon: "upload",
      disabled: !settings.organization.createFiles,
      items: importSources.map(({ source, label }) => ({ label: t(label), onSelect: () => openDialog(<ImportDialog source={source} folder={folder} />) })),
      ...no("upload"),
    },
    "separator",
    // The office's kinds while the server has the office on (shared-web serverServices.ts).
    ...(office ? [
      kind("new.word", <KindIcon kind="word" size={16} />, "T", "document"),
      kind("new.excel", <KindIcon kind="excel" size={16} />, "S", "spreadsheets"),
      kind("new.powerpoint", <KindIcon kind="powerpoint" size={16} />, "P", "presentation"),
    ] : []),
    // Making Hangul files is offered where the person has it on (Korean screens, or set).
    ...(office && settings.hangulFiles ? [kind("new.hangul", <KindIcon kind="hangul" size={16} />, "H", "hwp")] : []),
    // More: what the apps installed on the server that the person connected make, and the window for others.
    {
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
    },
  ];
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
      {at && <Menu items={items} x={at.x} y={at.y} onClose={() => setAt(null)} className="new-menu" />}
    </>
  );
  const commands: NewCommands = {
    folder: () => (shut ? notify(t(noWords.folder)) : actions.newFolder(folder)),
    uploadFile: () => (shut ? notify(t(noWords.upload)) : files.current?.click()),
    uploadFolder: () => (shut ? notify(t(noWords.upload)) : folders.current?.click()),
    make: (office) => {
      if (shut) return notify(t(noWords[office]));
      if (office === "hwp" ? hangul && settings.hangulFiles : offices) void newOfficeFile(office, folder).catch(fail);
    },
  };
  return [node, (x, y) => setAt({ x, y }), commands];
}

/** Each place in the menu, and the longer name its tip says where the original's says one. */
const places: { page: Route["page"]; path: string; label: Parameters<typeof t>[0]; tip?: Parameters<typeof t>[0]; icon: IconName }[] = [
  { page: "home", path: "/drive/home", label: "nav.home", icon: "home" },
  { page: "activity", path: "/drive/activity", label: "nav.activity", icon: "activity" },
  { page: "workspaces", path: "/drive/workspaces", label: "nav.workspaces", icon: "workspaces" },
  { page: "my-drive", path: "/drive/my-drive", label: "nav.myDrive", icon: "drive" },
  { page: "shared-drives", path: "/drive/shared-drives", label: "nav.sharedDrives", icon: "sharedDrive" },
  { page: "shared-with-me", path: "/drive/shared-with-me", label: "nav.sharedWithMe", tip: "nav.tip.sharedWithMe", icon: "people" },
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
  const here = window.location.pathname;
  const used = Number(about.storageQuota.usage);
  const limit = about.storageQuota.limit === undefined ? undefined : Number(about.storageQuota.limit);
  return (
    <nav ref={box} className={`nav${open ? " open" : ""}`} aria-label={t("app.name")} onKeyDown={(event) => event.key === "Escape" && onClose?.()}>
      {/* Its menu opens over it, its corner on the button's, as the original's. */}
      <button
        className="new-button" aria-haspopup="menu" disabled={noNew} data-tip={noNew ? t("refused.policy") : undefined}
        onClick={(event) => (({ left, top }) => onNew(left, top))(event.currentTarget.getBoundingClientRect())}
      >
        <Icon name="plus" size={24} />
        <span>{t("nav.new")}</span>
      </button>
      <ul className="nav-list" aria-label={t("nav.places")} {...tree}>
        {places
          .filter((place) => place.page !== "workspaces" || settings.showWorkspaces)
          .map((place) => {
            // A folder's page, in My Drive, a shared drive or shared with the person, has no place of the tree current, as the original's.
            const current =
              here === place.path ||
              (place.page === "shared-drives" && here === "/drive/shared-drives-hidden") ||
              (place.page === "workspaces" && here.startsWith("/drive/workspaces")) ||
              (place.page === "trash" && here.startsWith("/drive/trash/"));
            if (place.page === "my-drive" || place.page === "shared-drives") {
              const mine = place.page === "my-drive";
              return (
                <NavBranch
                  key={place.path}
                  current={current}
                  branch={{ id: mine ? about.rootFolderId : "shared-drives", name: t(place.label), path: place.path, icon: { name: place.icon }, inside: mine ? "folders" : "drives" }}
                />
              );
            }
            return (
              <li key={place.path} role="none">
                <button className={`nav-item${current ? " current" : ""}`} role="treeitem" tabIndex={-1} aria-level={1} aria-selected={current} aria-current={current ? "page" : undefined}
                  data-tip={t(place.tip ?? place.label)} onClick={() => go(place.path)}>
                  <Icon name={place.icon} />
                  <span>{t(place.label)}</span>
                </button>
              </li>
            );
          })}
      </ul>
      {administrator && (
        <button className="nav-item nav-console" onClick={() => openPlace("/drive/ac")}>
          <Icon name="settings" />
          <span>{t("gear.adminConsole")}</span>
        </button>
      )}
      <div className="storage">
        <div className={`storage-bar${limit && used >= limit * 0.9 ? " near" : ""}`} aria-hidden>
          <span style={{ width: `${Math.min(100, Math.max(1, limit ? (used / limit) * 100 : used / 1e8))}%` }} />
        </div>
        <span className="muted">
          {limit === undefined ? t("nav.storageUsed", { used: formatSize(used) }) : t("nav.storageUsedOf", { used: formatSize(used), limit: formatSize(limit) })}
        </span>
      </div>
    </nav>
  );
}
