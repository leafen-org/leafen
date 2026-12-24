// A kind's home, /office/<kind>: the main menu between the kinds, a search of
// the kind's files, a strip to start a new file, which the person may put away,
// and the kind's recent files, by owner and order, as cards or a list, and a
// window to open any other file.
import { useCallback, useEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { EarlyAccess } from "@leafen/shared-web/earlyAccess";
import { madeNew } from "@leafen/shared-web/madeNew";
import { agentConnectFromHere, showsAgentConnectLine } from "@leafen/shared-web/agentConnect";
import { agentConnectLine } from "@leafen/shared-web/agentConnectLine";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import { showsStartScreenLine, START_SCREEN_PATH } from "@leafen/shared-web/startScreen";
import { ask as askOffline, isAsked, readOffline, useOffline } from "@leafen/shared-web/offlineMarks";
import { AccountMenu } from "./AccountMenu";
import { hangulOffered, blankFile, kindPage, newFrom, offerHangul, removeFromView, rename, trash, uploadFile, type OfficeFile, type Order, type Owner } from "./api";
import { engineBase } from "./engine";
import { hangulBase } from "./hangul";
import { spokenBundle, t, type MessageKey } from "./i18n";
import { editorAddress, homeAddress, homeKinds, homeOf, kindInfo, type HomeKind } from "./kinds";
import { toastFor } from "./motion";
import {
  AdminIcon, AppsIcon, ArrowLeftIcon, BulletListIcon, CaretDownIcon, CloseIcon, EditIcon, FileIcon, FolderOpenIcon, GridIcon, MenuIcon, MoreVerticalIcon, OnDeviceIcon, OpenInNewIcon,
  PeopleIcon, PlusIcon,
  HelpIcon, RobotIcon, SearchIcon, SettingsIcon, SortIcon, TrashIcon,
} from "@leafen/shared-web/icons";
import { RenameDialog, TrashDialog } from "./HomeDialogs";
import { HomeSettings } from "./HomeSettings";
import { useFollowedList } from "./homeFollow";
import { useGoneUnder, useLastUnder } from "./goneUnder";
import { ListEnd, usePages } from "./listPages";
import { Menu, type MenuItem } from "./Menu";
import { copyOfTemplate } from "./organization";
import { Gallery, Start, useGallery } from "./Start";
import { startedFrom, type Template } from "./templates";
import { OpenFile } from "./OpenFile";
import { GoingTo, useGoing } from "./going";
import { openNewTab } from "@leafen/shared-web/ownPlaces";
import { readAhead } from "./read";
import { PagePicture } from "./PagePicture";
import { periodOf, shownTime } from "./times";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { putInWith } from "@leafen/shared-web/workbookLocale";
import { Refusal, saidOf } from "./refusals";

const orders: { order: Order; label: MessageKey }[] = [
  { order: "viewedByMeTime desc", label: "home.order.viewed" },
  { order: "modifiedByMeTime desc", label: "home.order.modifiedByMe" },
  { order: "modifiedTime desc", label: "home.order.modified" },
  { order: "name_natural", label: "home.order.title" },
];
const owners: { owner: Owner; label: MessageKey }[] = [
  { owner: "any", label: "home.owner.any" },
  { owner: "me", label: "home.owner.me" },
  { owner: "notMe", label: "home.owner.notMe" },
];

/**
 * The office's chapter of Leafen's guide, where the main menu's help line
 * goes: Leafen's own documentation, never another product's.
 */
const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md";

/** A file others shared with the person, in no shared drive. */
const others = (file: OfficeFile) => file.ownedByMe === false && !file.driveId;

const stored = (key: string, fallback: string) => window.localStorage.getItem(`leafen:office:${key}`) ?? fallback;
const keep = (key: string, value: string) => window.localStorage.setItem(`leafen:office:${key}`, value);

/** The time the order sorts by, which groups the list: none for a file the person never opened or edited. */
function keyTime(file: OfficeFile, order: Order): string | undefined {
  if (order === "viewedByMeTime desc") return file.viewedByMeTime;
  if (order === "modifiedByMeTime desc") return file.modifiedByMeTime;
  return file.modifiedTime;
}

/** The time shown with a file: the order's, else when it last changed. */
function timeOf(file: OfficeFile, order: Order): string | undefined {
  return keyTime(file, order) ?? file.modifiedTime;
}

export function Home({ kind, session, language }: { kind: HomeKind; session: Session; language: string }) {
  const info = kindInfo[kind];
  const [owner, setOwner] = useState<Owner>(() => stored("owner", "any") as Owner);
  const [order, setOrder] = useState<Order>(() => stored("order", "viewedByMeTime desc") as Order);
  const [grid, setGrid] = useState(() => stored(`grid:${kind}`, info.grid ? "1" : "0") === "1");
  const [words, setWords] = useState("");
  const [searched, setSearched] = useState("");
  // In a narrow window the search is its picture alone until pressed, then a box over the head.
  const [searching, setSearching] = useState(false);
  const searchBox = useRef<HTMLInputElement>(null);
  useEffect(() => void (searching && searchBox.current?.focus()), [searching]);
  const clearSearch = () => (setWords(""), setSearched(""));
  const [editors, setEditors] = useState(false);
  const [menu, setMenu] = useState<{ items: MenuItem[]; under: DOMRect; of?: string } | null>(null);
  const [drawer, setDrawer] = useState(false);
  // The server's administrator goes on from the drawer to the server's management page, beside the settings.
  const serverAdmin = useServerAdministrator();
  const menuButton = useRef<HTMLButtonElement>(null);
  const head = useRef<HTMLElement>(null);
  const list = useRef<HTMLElement>(null);
  const listTop = useRef<HTMLDivElement>(null);
  const listHead = useRef<HTMLDivElement>(null);
  const drawerNav = useRef<HTMLElement>(null);
  // The drawer lays no scrim: a press outside it closes it and still does what it presses, Escape
  // closes it back to the menu button, and it takes the keys when it opens.
  useEffect(() => {
    if (!drawer) return;
    drawerNav.current?.focus();
    const outside = (event: PointerEvent) => !drawerNav.current?.contains(event.target as Node) && setDrawer(false);
    const escape = (event: KeyboardEvent) => event.key === "Escape" && (setDrawer(false), menuButton.current?.focus());
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("keydown", escape);
    return () => (document.removeEventListener("pointerdown", outside, true), document.removeEventListener("keydown", escape));
  }, [drawer]);
  // Whether the menus offer Hangul files, undefined until the drive has said; the Hangul home always has its own line.
  const [hangul, setHangul] = useState<boolean | undefined>(undefined);
  useEffect(() => {
    void hangulOffered(language).then(setHangul, () => undefined);
  }, [language]);
  const offline = useOffline();
  useEffect(() => void readOffline(session.user.id).catch(() => undefined), [session.user.id]);
  const [picking, setPicking] = useState(false);
  const [settings, setSettings] = useState(false);
  // The strip to start from, shown unless the person put it away.
  const [strip, setStrip] = useState(() => stored("templates", "1") === "1");
  const showStrip = (shown: boolean) => (setStrip(shown), keep("templates", shown ? "1" : "0"));
  // Put away from the strip's menu, the home says where they come back from.
  const hideStrip = () => (showStrip(false), setToast({ text: t("home.templatesHidden") }));
  const [renaming, setRenaming] = useState<OfficeFile | null>(null);
  const [trashing, setTrashing] = useState<OfficeFile | null>(null);
  // The button a file's menu opened from, which takes the keys back as the window its line opened goes.
  const menuFrom = useRef<HTMLElement | null>(null);
  const [toast, setToast] = useState<{ text: string; undo?: () => void } | null>(null);
  const [failed, setFailed] = useState("");
  // The organization turned the drive off for the person: the home says so and offers nothing (Google's domainPolicy).
  const [off, setOff] = useState(false);
  // The kind's files read as far as they are looked at (listPages.tsx); after a change, again as far as shown.
  const [tick, setTick] = useState(0);
  const load = useCallback(() => setTick((now) => now + 1), []);
  const fail = useCallback((error: unknown) => (error instanceof Refusal && error.reason === "domainPolicy" ? setOff(true) : setFailed(saidOf(error))), []);
  const read = useCallback((token?: string) => kindPage(info.mimeTypes, owner, order, searched, token), [info.mimeTypes, owner, order, searched]);
  const listed = usePages(read, JSON.stringify([info.mimeTypes, owner, order, searched]), tick, fail);
  const files = listed.items;
  // What changes elsewhere shows in the list within a moment (homeFollow.ts).
  useFollowedList(session.user.id, info.mimeTypes, files, load);
  // The tab's title in the words the screens are in: again once a newly chosen language's words have come.
  const spoken = spokenBundle();
  useEffect(() => void (document.title = `${t(info.title)} — ${t("app.name")}`), [info.title, spoken]);
  useEffect(() => {
    void (info.pack === "hwp" ? hangulBase() : engineBase()).then((base) => {
      setEditors(Boolean(base));
      if (base) readAhead(base, language, [info.engine ?? "hwp"], true);
    }, () => setEditors(false));
  }, [info.title, info.pack, language]);
  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), toastFor);
    return () => window.clearTimeout(timer);
  }, [toast]);
  // A file opened or made: the editor's page drawn at once while the browser goes there (going.tsx).
  const going = useGoing();
  const open = (file: OfficeFile) => going.go(editorAddress(kind, file.id));
  // Files dropped on the home go to My Drive: one opens in its kind's editor,
  // several stay listed here.
  const [dropping, setDropping] = useState(false);
  const [uploading, setUploading] = useState(0);
  const drop = async (dropped: File[]) => {
    if (!dropped.length) return;
    setUploading(dropped.length);
    try {
      const made: OfficeFile[] = [];
      for (const file of dropped) made.push(await uploadFile(file, undefined, putInWith(file)));
      const only = made.length === 1 ? made[0] : null;
      const itsKind = only ? homeOf(only.mimeType) : null;
      if (only && itsKind) return going.go(editorAddress(itsKind, only.id));
      setToast({ text: t("home.uploaded", { count: made.length }) });
      load();
    } catch (error) {
      setToast({ text: t("home.failed", { message: saidOf(error) }) });
    } finally {
      setUploading(0);
    }
  };
  const [gallery, setGallery] = useGallery();
  // The list's head stays under the page's as the list goes on, and a button to start a file floats then.
  const stuck = useGoneUnder(listTop, head, !gallery && !off);
  const disabled = editors ? undefined : t(info.pack === "hwp" ? "editor.noHangul" : "editor.noEngine");
  // A blank file made is marked as just made: left as it was made, it goes again (untouchedNew.ts).
  const started = (made: Promise<OfficeFile>, blank = false) => {
    going.start();
    made.then((made) => going.go(blank ? madeNew(editorAddress(kind, made.id), made.version) : editorAddress(kind, made.id)), (error: unknown) =>
      (going.stop(), setToast({ text: t("home.failed", { message: saidOf(error) }) })));
  };
  const start = () => started(newFrom(blankFile(info.blankExt), info.blankExt, info.blankType, t(info.untitled)), true);
  const startFrom = (template: Template) => {
    startedFrom(kind, template.id);
    started(newFrom(template.file, info.blankExt, info.blankType, template.name));
  };
  // Out of the person's lists — to the trash, or a file of someone else's out of their view alone.
  const take = (file: OfficeFile) => {
    const [out, said] = others(file) ? ([removeFromView, "home.removedFromView"] as const) : ([trash, "home.removed"] as const);
    void out(file.id, true).then(() => {
      load();
      setToast({
        text: t(said),
        // Undone or not, the list shows where the file is; a refusal is told, as the removal's own is.
        undo: () => void out(file.id, false).then(load, (error: unknown) => (load(), setToast({ text: t("home.failed", { message: saidOf(error) }) }))),
      });
    }, (error: unknown) => setToast({ text: t("home.failed", { message: saidOf(error) }) }));
  };
  const fileMenu = (file: OfficeFile, from: HTMLElement) => {
    menuFrom.current = from;
    setMenu({
      under: from.getBoundingClientRect(), of: file.id,
      items: [
        { label: t("home.rename"), icon: <EditIcon size={24} />, disabled: file.capabilities?.canRename === false, why: t("home.offByOwner"), onSelect: () => setRenaming(file) },
        {
          // A file of someone else's goes out of the person's lists alone.
          label: t("home.remove"), icon: <TrashIcon size={24} />,
          disabled: !others(file) && file.capabilities?.canTrash === false,
          onSelect: () => (others(file) ? take(file) : setTrashing(file)),
        },
        { label: t("home.newTab"), icon: <OpenInNewIcon size={24} />, onSelect: () => openNewTab(editorAddress(kind, file.id)) },
        {
          label: t("home.offline"), icon: <OnDeviceIcon size={24} />, toggle: true, checked: isAsked(file.id), disabled: !offline.on || file.capabilities?.canDownload === false,
          why: offline.on ? undefined : t(offline.possible ? "home.offlineOff" : "offline.notPossible"), onSelect: () => void askOffline([file.id], !isAsked(file.id)),
        },
      ],
    });
  };
  const pick = (event: React.MouseEvent, items: MenuItem[]) => {
    setMenu({ items, under: event.currentTarget.getBoundingClientRect() });
  };
  const ownerOf = (file: OfficeFile) => (file.ownedByMe ? t("home.ownerMe") : file.owners?.[0]?.displayName ?? file.owners?.[0]?.emailAddress ?? "");
  // Cards go on without a break; a list by time is grouped by period, its first period the list's own title.
  const byTime = order !== "name_natural" && !grid;
  const groups: { period: MessageKey | null; files: OfficeFile[] }[] = [];
  for (const file of files ?? []) {
    const period = byTime ? periodOf(keyTime(file, order)) : null;
    const last = groups.at(-1);
    if (last && last.period === period) last.files.push(file);
    else groups.push({ period, files: [file] });
  }
  // Its head is titled by the period under it.
  const passed = useLastUnder(list, head, listHead, groups.map(({ period }) => period).join());
  const first = groups[passed + 1]?.period;
  const title = searched ? t("home.results", { words: searched }) : first ? t(first) : order === "name_natural" ? t(info.byTitle) : t(info.recent);
  return (
    <div
      className={`home${dropping ? " dropping" : ""}`}
      onDragOver={(event) => {
        if (!event.dataTransfer.types.includes("Files")) return;
        event.preventDefault();
        setDropping(true);
      }}
      onDragLeave={(event) => event.currentTarget === event.target && setDropping(false)}
      onDrop={(event) => {
        event.preventDefault();
        setDropping(false);
        void drop(Array.from(event.dataTransfer.files));
      }}
    >
      {(dropping || uploading > 0) && (
        <div className="drop-note" role="status">{uploading ? t("home.uploading", { count: uploading }) : t("home.dropHere")}</div>
      )}
      {gallery && <Gallery kind={kind} language={language} disabled={disabled} onStart={startFrom} onOwn={(template) => started(copyOfTemplate(template))}
        onClose={() => setGallery(false)} />}
      <header ref={head} className={`home-head${searching ? " searching" : ""}`} hidden={gallery}>
        <div className="home-side">
          <button ref={menuButton} className="round" aria-label={t("home.mainMenu")} aria-expanded={drawer} onClick={() => setDrawer(true)}>
            <MenuIcon size={24} />
          </button>
          {/* The kind's mark and name, one link to its home: named and shown by its name, its words underlined as it takes the keys. */}
          <a className="home-brand" href={homeAddress(kind)} aria-label={t(info.title)} title={t(info.title)}>
            <span className={`kind-mark kind-${kind}`} aria-hidden>{info.mark}</span>
            <span className="home-title">{t(info.title)}</span>
          </a>
          <EarlyAccess service="office" />
        </div>
        <form
          className="home-search"
          role="search"
          onSubmit={(event) => {
            event.preventDefault();
            setSearched(words);
          }}
        >
          <button type="button" className="round home-search-back" aria-label={t("gallery.back")} onClick={() => (setSearching(false), clearSearch())}>
            <ArrowLeftIcon size={24} />
          </button>
          <SearchIcon size={24} />
          <input ref={searchBox} value={words} onChange={(event) => setWords(event.target.value)} placeholder={t("home.search")} aria-label={t("home.searchBox")} />
          {words && (
            <button type="button" className="round" aria-label={t("home.clearSearch")} title={t("home.clearSearch")} onClick={() => (clearSearch(), searchBox.current?.focus())}>
              <CloseIcon size={24} />
            </button>
          )}
        </form>
        <div className="home-side end">
          <button className="round home-search-open" aria-label={t("home.searchBox")} title={t("home.searchBox")} onClick={() => setSearching(true)}>
            <SearchIcon size={24} />
          </button>
          <AccountMenu session={session} />
        </div>
      </header>
      {drawer && (
        <nav ref={drawerNav} className="drawer" tabIndex={-1} aria-label={t("home.mainMenu")}>
          {/* The maker's name, then the home's own, alike in size. */}
          <div className="drawer-brand">
            <span className="drawer-maker">{t("app.name")}</span>
            <span>{t(info.title)}</span>
          </div>
          <div className="menu-line" />
          {homeKinds.filter((other) => other !== "hwp" || hangul || kind === "hwp").map((other) => (
            <a key={other} aria-current={other === kind ? "page" : undefined} href={`/office/${other}`}>
              <span className={`kind-mark small kind-${other}`} aria-hidden>{kindInfo[other].mark}</span>
              {t(kindInfo[other].title)}
            </a>
          ))}
          <div className="menu-line" />
          <button onClick={() => (setDrawer(false), setSettings(true))}><SettingsIcon size={24} />{t("home.settings")}</button>
          {serverAdmin && <a href={serverAdminFromHere()}><AdminIcon size={24} />{t("home.serverAdmin")}</a>}
          {showsAgentConnectLine() && <a href={agentConnectFromHere()} data-agent-connect><RobotIcon size={24} />{agentConnectLine()}</a>}
          <a href={guide} target="_blank" rel="noreferrer noopener" onClick={() => setDrawer(false)}><HelpIcon size={24} />{t("home.help")}</a>
          <div className="menu-line" />
          <a href="/drive/my-drive"><img src={serviceIconUrl("drive", 24)} srcSet={serviceIconSrcSet("drive", 24)} alt="" width={24} height={24} />{t("home.drive")}</a>
          {showsStartScreenLine() && <a href={START_SCREEN_PATH}><AppsIcon size={24} />{t("home.startScreen")}</a>}
          <div className="menu-line" />
        </nav>
      )}
      {off && (
        <div className="home-off" role="status">
          <h2>{t("home.offTitle", { app: t(info.title) })}</h2>
          <p>{t("home.off")}</p>
        </div>
      )}
      {!off && !searched && !gallery && (
        <Start kind={kind} language={language} disabled={disabled} bare={!strip} onBlank={start} onStart={startFrom} onGallery={() => setGallery(true)}
          onHide={(event) => pick(event, [{ label: t("home.hideTemplates"), onSelect: hideStrip }])} />
      )}
      {/* The gallery is a page of its own: no recent files under it. */}
      <main ref={list} className="recent" hidden={gallery || off}>
        <div ref={listTop} />
        <div ref={listHead} className={`recent-bar${grid ? "" : " list"}${stuck ? " stuck" : ""}`}>
          <h2>{title}</h2>
          {grid && <span className="head-gap" />}
          <button
            className="chip"
            onClick={(event) =>
              pick(event, owners.map(({ owner: choice, label }) => ({ label: t(label), checked: choice === owner, onSelect: () => (setOwner(choice), keep("owner", choice)) })))
            }
          >
            {t(owners.find((choice) => choice.owner === owner)?.label ?? "home.owner.any")}
            <CaretDownIcon size={16} />
          </button>
          {!grid && <span className="recent-order">{t(orders.find((choice) => choice.order === order)?.label ?? "home.order.viewed")}</span>}
          <span className="recent-tools">
            <button className="round" aria-label={grid ? t("home.listView") : t("home.gridView")} title={grid ? t("home.listView") : t("home.gridView")}
              onClick={() => (setGrid(!grid), keep(`grid:${kind}`, grid ? "0" : "1"))}>
              {grid ? <BulletListIcon size={24} /> : <GridIcon size={24} />}
            </button>
            <button className="round" aria-label={t("home.sort")} title={t("home.sort")}
              onClick={(event) =>
                pick(event, orders.map(({ order: choice, label }) => ({ label: t(label), checked: choice === order, onSelect: () => (setOrder(choice), keep("order", choice)) })))
              }>
              <SortIcon size={24} />
            </button>
            <button className="round" aria-label={t("home.openPicker")} title={t("home.openPicker")} onClick={() => setPicking(true)}>
              <FolderOpenIcon size={24} />
            </button>
          </span>
        </div>
        {failed && <p className="office-message">{t("home.failed", { message: failed })}</p>}
        {files && files.length === 0 && !failed && (
          <div className="empty">
            <p className="empty-title">{t(searched ? "home.noResults" : "home.empty")}</p>
          </div>
        )}
        {groups.map((group, at) => (
          <section key={at}>
            {group.period && at > 0 && <h3 className="period">{t(group.period)}</h3>}
            <div className={grid ? "cards" : "rows"}>
              {group.files.map((file) =>
                grid ? (
                  <div key={file.id} className={`card${menu?.of === file.id ? " picked" : ""}`} role="link" tabIndex={0} onClick={() => open(file)} onKeyDown={(event) => event.key === "Enter" && open(file)}>
                    <div className={`card-page${kind === "presentation" ? " wide" : ""}`}>
                      <PagePicture link={file.thumbnailLink} />
                    </div>
                    <div className="card-name" title={file.name}>{file.name}</div>
                    <div className="card-foot">
                      <span className={`kind-mark tiny kind-${kind}`} aria-hidden>{info.mark}</span>
                      {file.shared && <span className="card-shared" title={t("home.shared")}><PeopleIcon size={16} /></span>}
                      <span className="card-time">
                        {order === "viewedByMeTime desc" && file.viewedByMeTime && periodOf(file.viewedByMeTime) === "home.period.today" && <span className="card-opened">{t("home.lastOpened")}</span>}
                        <span>{shownTime(timeOf(file, order), language)}</span>
                      </span>
                      <button className="round small" aria-label={t("home.more")} onClick={(event) => (event.stopPropagation(), fileMenu(file, event.currentTarget))}>
                        <MoreVerticalIcon />
                      </button>
                    </div>
                  </div>
                ) : (
                  <div key={file.id} className={`row${menu?.of === file.id ? " picked" : ""}`} role="link" tabIndex={0} onClick={() => open(file)} onKeyDown={(event) => event.key === "Enter" && open(file)}>
                    <span className="row-name">
                      <span className={`kind-mark tiny kind-${kind}`} aria-hidden>{info.mark}</span>
                      <span className="row-words">{file.name}</span>
                      {file.shared && <span className="card-shared" title={t("home.shared")}><PeopleIcon size={16} /></span>}
                    </span>
                    <span>{ownerOf(file)}</span>
                    <span>{shownTime(timeOf(file, order), language)}</span>
                    <button className="round small" aria-label={t("home.more")} onClick={(event) => (event.stopPropagation(), fileMenu(file, event.currentTarget))}>
                      <MoreVerticalIcon />
                    </button>
                  </div>
                ),
              )}
            </div>
          </section>
        ))}
        <ListEnd more={listed.more} />
      </main>
      {/* A blank file at a press; and with the templates put away, over it as it is pointed at, the gallery. */}
      {stuck && !searched && editors && (
        <div className="start-float-room">
          <div className={`start-float${strip ? " plain" : ""}`}>
            {!strip && (
              <button className="start-float-pick" aria-label={t("home.pickTemplate")} title={t("home.pickTemplate")} onClick={() => setGallery(true)}>
                <FileIcon size={20} />
              </button>
            )}
            <button className="start-float-new" aria-label={t(info.create)} title={t(info.create)} onClick={start}>
              <PlusIcon className="at-rest" size={24} />{!strip && <EditIcon className="pointed" size={24} />}
            </button>
          </div>
        </div>
      )}
      {picking && (
        <OpenFile kind={kind} language={language} onClose={() => setPicking(false)}
          onOpen={(file) => going.go(editorAddress(homeOf(file.mimeType) ?? kind, file.id))} onUpload={(files) => (setPicking(false), void drop(files))} />
      )}
      {settings && (
        <HomeSettings kind={kind} language={language} templates={strip} hangul={hangul} onTemplates={showStrip} offline={offline.on}
          onClose={() => setSettings(false)} onFailed={(error) => setToast({ text: t("home.failed", { message: saidOf(error) }) })}
          onHangul={(offered) => (setHangul(offered), void offerHangul(offered).catch((error: unknown) => setToast({ text: t("home.failed", { message: saidOf(error) }) })))} />
      )}
      {menu && <Menu items={menu.items} under={menu.under} look={menu.of ? "files" : undefined} onClose={() => setMenu(null)} />}
      {renaming && (
        <RenameDialog
          file={renaming}
          onClose={() => (setRenaming(null), menuFrom.current?.focus())}
          onDone={(name) => {
            setRenaming(null);
            if (name === renaming.name) return;
            const said = (error: unknown) => (load(), setToast({ text: t("home.failed", { message: saidOf(error) }) }));
            void rename(renaming.id, name).then(() => {
              load();
              setToast({ text: t("home.renamed"), undo: () => void rename(renaming.id, renaming.name).then(load, said) });
            }, said);
          }}
        />
      )}
      {trashing && <TrashDialog file={trashing} onClose={() => (setTrashing(null), menuFrom.current?.focus())} onDone={() => (setTrashing(null), take(trashing))} />}
      {toast && (
        <div className="toast" role="status">
          {toast.text}
          {toast.undo && (
            <button onClick={() => (toast.undo?.(), setToast(null))}>{t("home.undo")}</button>
          )}
        </div>
      )}
      <GoingTo to={going.going} />
    </div>
  );
}
