// The original's Open a file window over a kind's home: the kind's files by
// tab — recent, My Drive, the shared drives, shared with me, starred — or an
// upload, as a list or cards, gone through folder by folder, searched with
// filters, or named by a pasted address. One press chooses a file, the bar
// at the foot opens it; two presses open it at once, or go into a folder.
import { useCallback, useEffect, useRef, useState } from "react";
import { BulletListIcon, CaretRightIcon, CloseIcon, EyeIcon, FolderIcon, GridIcon, PeopleIcon, SearchIcon, SearchOptionsIcon, SharedDriveIcon, UploadIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { kindInfo, type HomeKind } from "./kinds";
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { PagePicture } from "./PagePicture";
import { ListEnd, usePages } from "./listPages";
import { addressed, drivesPage, fileAt, folderType, pickPage, type Filters, type PickFile, type SharedDrive, type Tab } from "./picker";
import { periodOf } from "./times";
import { saidOf } from "./refusals";

const tabs: { tab: Tab; label: MessageKey }[] = [
  { tab: "recent", label: "pick.recent" },
  { tab: "myDrive", label: "home.myDrive" },
  { tab: "sharedDrives", label: "pick.sharedDrives" },
  { tab: "sharedWithMe", label: "pick.sharedWithMe" },
  { tab: "starred", label: "pick.starred" },
  { tab: "upload", label: "pick.upload" },
];
const dates: { days?: number; label: MessageKey }[] = [
  { label: "pick.anyDate" }, { days: 1, label: "pick.lastDay" }, { days: 7, label: "home.period.week" }, { days: 30, label: "home.period.month" }, { days: 365, label: "pick.lastYear" },
];
const whose: { owner?: "me" | "notMe"; label: MessageKey }[] = [
  { label: "home.owner.any" }, { owner: "me", label: "home.owner.me" }, { owner: "notMe", label: "home.owner.notMe" },
];


export function OpenFile({ kind, types, title, onOpen, onUpload, onClose }: {
  kind: HomeKind;
  language: string;
  /** Other files than the kind's, by their types: pictures to put in, say. */
  types?: string[];
  title?: MessageKey;
  onOpen: (file: { id: string; name: string; mimeType: string }) => void;
  /** Takes files the person uploads, where they may. */
  onUpload?: (files: File[]) => void;
  onClose: () => void;
}) {
  const [tab, setTab] = useState<Tab>("recent");
  // The folders gone into, the first a shared drive's top or a folder of the tab's.
  const [trail, setTrail] = useState<{ id: string; name: string }[]>([]);
  const [chosen, setChosen] = useState<PickFile | null>(null);
  // A file is chosen from a list, as the original's opens; a picture from its pictures.
  const [grid, setGrid] = useState(Boolean(types));
  const [typed, setTyped] = useState("");
  const [words, setWords] = useState("");
  const [filters, setFilters] = useState<Filters>({});
  const [filtering, setFiltering] = useState(false);
  const [failed, setFailed] = useState("");
  const [over, setOver] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  // As the original's, the window has the keys as it opens, not its search box.
  const window_ = useRef<HTMLDivElement>(null);
  useEffect(() => window_.current?.focus(), []);
  // Its list come, the first file has them, as the original's; unless the person has gone elsewhere meanwhile.
  const firstFocused = useRef(false);
  const folder = trail.at(-1)?.id ?? null;
  const searching = words.trim() !== "" || filters.days !== undefined || filters.owner !== undefined;
  // The place's files, or at the top of the shared drives' tab the drives, read as far as they are looked at (listPages.tsx).
  const showsDrives = tab === "sharedDrives" && !folder && !searching;
  const key = JSON.stringify([tab, folder, words, filters, kind, types]);
  useEffect(() => (setChosen(null), setFailed("")), [key]);
  const wrong = useCallback((error: unknown) => setFailed(saidOf(error)), []);
  const readFiles = useCallback((token?: string) => (tab === "upload" || showsDrives ? Promise.resolve({ items: [] })
    : pickPage({ tab, folder, words, filters, types: types ?? kindInfo[kind].mimeTypes }, token)), [tab, showsDrives, folder, words, filters, kind, types]);
  const readDrives = useCallback((token?: string) => (showsDrives ? drivesPage(token) : Promise.resolve({ items: [] })), [showsDrives]);
  const listed = usePages<PickFile>(readFiles, key, 0, wrong);
  const shared = usePages<SharedDrive>(readDrives, `${showsDrives}`, 0, wrong);
  const [files, drives] = [listed.items, shared.items];
  useEffect(() => {
    if (firstFocused.current || !files?.length || document.activeElement !== window_.current) return;
    firstFocused.current = true;
    window_.current?.querySelector<HTMLElement>('[role="option"]')?.focus();
  }, [files]);
  const open = (file: PickFile) =>
    file.mimeType === folderType ? (setTrail([...trail, { id: file.id, name: file.name }]), setWords(""), setTyped(""), setFilters({})) : onOpen(file);
  const go = (next: Tab) => (setTab(next), setTrail([]), setWords(""), setTyped(""), setFilters({}));
  const search = () => {
    const id = addressed(typed);
    if (id) return void fileAt(id).then(onOpen, (error: unknown) => setFailed(saidOf(error)));
    setWords(typed);
  };
  const folders = (files ?? []).filter((file) => file.mimeType === folderType);
  const own = (files ?? []).filter((file) => file.mimeType !== folderType);
  const groups: { label: string; files: PickFile[] }[] = [];
  if (tab === "recent" && !folder && !searching) {
    for (const file of own) {
      const label = t(periodOf(file.viewedByMeTime));
      if (groups.at(-1)?.label === label) groups.at(-1)!.files.push(file);
      else groups.push({ label, files: [file] });
    }
  } else if (own.length) groups.push({ label: folders.length ? t("pick.files") : "", files: own });
  // The row that says what is chosen comes over the files at the foot: the second press of a double press on one of
  // those lands on it, and opens the file as it would have.
  const pressedAt = useRef({ time: 0, x: 0, y: 0 });
  const secondPress = (event: React.MouseEvent) => {
    const { time, x, y } = pressedAt.current;
    if (!chosen || event.timeStamp - time > 500 || Math.abs(event.clientX - x) > 4 || Math.abs(event.clientY - y) > 4) return;
    event.preventDefault();
    event.stopPropagation();
    open(chosen);
  };
  const press = (file: PickFile) => ({
    role: "option", tabIndex: 0, "aria-selected": chosen?.id === file.id,
    onClick: (event: React.MouseEvent) => {
      pressedAt.current = { time: event.timeStamp, x: event.clientX, y: event.clientY };
      setChosen(file);
    },
    onDoubleClick: () => open(file),
    onKeyDown: (event: React.KeyboardEvent) => event.key === "Enter" && open(file),
  });
  const mark = (file: PickFile) => (file.mimeType === folderType ? <FolderIcon size={20} />
    : <span className={`kind-mark tiny kind-${kind}`} aria-hidden>{kindInfo[kind].mark}</span>);
  const empty = files && !files.length && !(tab === "sharedDrives" && !folder && !searching);
  return (
    <div className="scrim" onClick={onClose}>
      <div ref={window_} tabIndex={-1} className="pick" role="dialog" aria-modal="true" aria-labelledby="pick-title" onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && (filtering ? setFiltering(false) : onClose())}>
        <header className="pick-head">
          <span className={`kind-mark small kind-${kind}`} aria-hidden>{kindInfo[kind].mark}</span>
          <h2 id="pick-title">{t(title ?? "pick.title")}</h2>
          <form className="pick-search" role="search" onSubmit={(event) => (event.preventDefault(), search())}>
            <SearchIcon size={20} />
            <input value={typed} placeholder={t("pick.search")} aria-label={t("pick.search")} onChange={(event) => (setTyped(event.target.value), !event.target.value && setWords(""))} />
            <button type="button" className="round small" aria-label={t("pick.filters")} title={t("pick.filters")} aria-expanded={filtering} onClick={() => setFiltering(!filtering)}>
              <SearchOptionsIcon />
            </button>
            {filtering && (
              <div className="pick-filters">
                <label>{t("pick.modified")}
                  <select value={filters.days ?? ""} onChange={(event) => setFilters({ ...filters, days: event.target.value ? Number(event.target.value) : undefined })}>
                    {dates.map(({ days, label }) => <option key={label} value={days ?? ""}>{t(label)}</option>)}
                  </select>
                </label>
                <label>{t("home.owner")}
                  <select value={filters.owner ?? ""} onChange={(event) => setFilters({ ...filters, owner: (event.target.value || undefined) as Filters["owner"] })}>
                    {whose.map(({ owner, label }) => <option key={label} value={owner ?? ""}>{t(label)}</option>)}
                  </select>
                </label>
              </div>
            )}
          </form>
          <button className="round" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon size={24} /></button>
        </header>
        <div className="pick-tabs" role="tablist">
          {tabs.filter(({ tab: one }) => one !== "upload" || onUpload).map(({ tab: one, label }) => (
            <button key={one} role="tab" aria-selected={tab === one} className={tab === one ? "chosen" : ""} onClick={() => go(one)}>{t(label)}</button>
          ))}
        </div>
        {tab === "upload" ? (
          <div className={`pick-drop${over ? " over" : ""}`} onDragOver={(event) => (event.preventDefault(), setOver(true))} onDragLeave={() => setOver(false)}
            onDrop={(event) => (event.preventDefault(), event.stopPropagation(), setOver(false), onUpload?.(Array.from(event.dataTransfer.files)))}>
            <UploadIcon size={48} />
            <button className="pill primary" onClick={() => picker.current?.click()}>{t("pick.browse")}</button>
            <p>{t("pick.orDrop")}</p>
            <input ref={picker} type="file" hidden onChange={(event) => onUpload?.(Array.from(event.target.files ?? []))} />
          </div>
        ) : (
          <>
            <div className="pick-bar">
              {trail.length > 0 && !searching && (
                <nav className="pick-trail">
                  <button onClick={() => setTrail([])}>{t(tabs.find((one) => one.tab === tab)!.label)}</button>
                  {trail.map((at, index) => (
                    <span key={at.id}><CaretRightIcon size={14} /><button onClick={() => setTrail(trail.slice(0, index + 1))}>{at.name}</button></span>
                  ))}
                </nav>
              )}
              <span className="head-gap" />
              <span className="pick-views" role="group">
                <button aria-pressed={!grid} aria-label={t("home.listView")} title={t("home.listView")} onClick={() => setGrid(false)}><BulletListIcon /></button>
                <button aria-pressed={grid} aria-label={t("home.gridView")} title={t("home.gridView")} onClick={() => setGrid(true)}><GridIcon /></button>
              </span>
            </div>
            <div className={`pick-list${grid ? "" : " listed"}`} role="listbox" aria-label={t("pick.title")}>
              {failed && <p role="alert">{t("home.failed", { message: failed })}</p>}
              {tab === "sharedDrives" && !folder && !searching ? (
                drives === null ? <p className="muted">{t("app.loading")}</p> : drives.length === 0 ? <p className="muted">{t("pick.noDrives")}</p> : (
                  <>
                    <div className="pick-cards">
                      {drives.map((drive) => (
                        <button key={drive.id} className="pick-drive" onClick={() => setTrail([{ id: drive.id, name: drive.name }])}>
                          <SharedDriveIcon size={24} />{drive.name}
                        </button>
                      ))}
                    </div>
                    <ListEnd more={shared.more} />
                  </>
                )
              ) : files === null && !failed ? <p className="muted">{t("app.loading")}</p> : empty ? <p className="muted">{t(searching ? "home.noResults" : "pick.none")}</p> : grid ? (
                <>
                  {folders.length > 0 && <h3 className="period">{t("pick.folders")}</h3>}
                  <div className="pick-cards">{folders.map((file) => <div key={file.id} className="pick-folder" {...press(file)}>{mark(file)}<span>{file.name}</span></div>)}</div>
                  {groups.map((group, at) => (
                    <section key={at}>
                      {group.label && <h3 className="period">{group.label}</h3>}
                      <div className="pick-cards">
                        {group.files.map((file) => (
                          <div key={file.id} className="pick-card" {...press(file)}>
                            <div className={`pick-page${kind === "presentation" ? " wide" : ""}`}><PagePicture link={file.thumbnailLink} kind={kind} /></div>
                            <div className="pick-name" title={file.name}>{mark(file)}<span>{file.name}</span></div>
                          </div>
                        ))}
                      </div>
                    </section>
                  ))}
                  <ListEnd more={listed.more} />
                </>
              ) : (
                // As the original's list: the names alone under the one heading, by when they were opened, each with its preview.
                <>
                  <div className="pick-row row-head"><span>{t("home.name")}</span></div>
                  {[{ label: folders.length ? t("pick.folders") : "", files: folders }, ...groups].filter((group) => group.files.length).map((group, at) => (
                    <section key={at}>
                      {group.label && <h3 className="period">{group.label}</h3>}
                      {group.files.map((file) => (
                        <div key={file.id} className="pick-row" {...press(file)}>
                          <span className="row-name">{mark(file)}{file.name}{file.shared && <PeopleIcon size={16} />}</span>
                          <a className="round small" aria-label={t("pick.preview")} title={t("pick.preview")} hidden={file.mimeType === folderType}
                            {...ownPlaceLink(`/drive/file/d/${encodeURIComponent(file.id)}/view`)} onClick={(event) => event.stopPropagation()}><EyeIcon /></a>
                        </div>
                      ))}
                    </section>
                  ))}
                  <ListEnd more={listed.more} />
                </>
              )}
            </div>
            {chosen && (
              <footer className="pick-foot" onClickCapture={secondPress}>
                <button className="round small" aria-label={t("pick.unchoose")} title={t("pick.unchoose")} onClick={() => setChosen(null)}><CloseIcon /></button>
                <span>{t("pick.chosen")}</span>
                <span className="head-gap" />
                <button className="pill primary" onClick={() => open(chosen)}>{t("pick.open")}</button>
              </footer>
            )}
          </>
        )}
      </div>
    </div>
  );
}
