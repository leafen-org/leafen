// The dialog that picks a folder: to move items there, or to put a shortcut
// there. Its tabs are suggested folders, starred ones, and all locations,
// walked from the four places at their top as the original's: My Drive, the
// shared drives, computers and what is shared with the person.
import { Fragment, useEffect, useRef, useState } from "react";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { Menu } from "../Menu";
import { api, FOLDER, quoted, type DriveFile } from "../api";
import { formatDate, shownKind } from "../format";
import { t } from "../i18n";
import { ListEnd, usePages } from "../files/pages";
import { API_FOLDER_COLOR, Icon, KindIcon } from "../icons";
import { useDrive } from "../state";
import { Dialog } from "./Dialog";
import { NewFolderSheet, placeName, places, WalkColumns, WalkEmpty, WalkHead, type Place, type Sort } from "./pickerPlaces";

type Tab = "suggested" | "starred" | "all";

/** Folders the person said were not helpful suggestions, as the original's row menu lets them say: kept on this browser. */
const UNHELPFUL = "leafen:drive:picker:unhelpful";
const unhelpful = (): string[] => {
  try {
    return JSON.parse(localStorage.getItem(UNHELPFUL) ?? "[]") as string[];
  } catch {
    return [];
  }
};

/** Where a search begun inside a place or a folder looks, as the original's: its name, and what keeps the search there. */
type Scope = { name: string; term?: string; drives?: boolean; none?: boolean };

/** A question put before the pick is carried out, as the original asks before moving changes who has access. */
export type PickAsk = { title: string; body: string; yes: string };

export function FolderPicker({ title, current, action, exclude, onPick, ask, cancelled }: {
  title: string; current?: { id: string; name: string; /** A shared drive's top. */ drive?: boolean }; action: string; exclude: string[];
  onPick: (folder: DriveFile) => Promise<void>;
  /** Said once the dialog is closed without picking — by Cancel, Escape or a press outside — where the original says so. */ cancelled?: string;
  /** What to ask first about a folder picked, if anything; turned down, nothing is done and the person is told. */ ask?: (folder: DriveFile) => Promise<PickAsk | null>;
}) {
  const { about, closeDialog, fail, notify, refresh } = useDrive();
  const [asking, setAsking] = useState<{ question: PickAsk; to: DriveFile } | null>(null);
  const [tab, setTab] = useState<Tab>("suggested");
  const [trail, setTrail] = useState<DriveFile[]>([]);
  // The place of "All locations" walked into, and a folder's list's order there.
  const [place, setPlace] = useState<Place | null>(null);
  const [sort, setSort] = useState<Sort>({ by: "name", desc: false });
  const [making, setMaking] = useState(false);
  const [made, setMade] = useState(0);
  const [picked, setPicked] = useState<DriveFile | null>(null);
  const [busy, setBusy] = useState(false);
  const [hidden, setHidden] = useState(unhelpful);
  const [rowMenu, setRowMenu] = useState<{ folder: DriveFile; x: number; y: number } | null>(null);
  // Where the picked folder is, as the original's foot says it: from My Drive down, or from its shared drive's name.
  const [way, setWay] = useState<{ id: string; steps: string[] } | null>(null);
  const list = useRef<HTMLDivElement>(null);
  const rootFile = { id: about.rootFolderId, name: t("nav.myDrive"), mimeType: FOLDER } as DriveFile;
  // Where one stands: the folder walked into, or My Drive's top once walked to it.
  const here: DriveFile | undefined = trail[trail.length - 1] ?? (place === "my-drive" ? rootFile : undefined);
  // Finding a folder by its name, or by a folder's address pasted, as the original's search over the tabs.
  const [searching, setSearching] = useState(false);
  // Begun inside a place or a folder, the search looks there until told to look everywhere.
  const [scope, setScope] = useState<Scope | null>(null);
  const [everywhere, setEverywhere] = useState(false);
  const [scopeMenu, setScopeMenu] = useState<{ end: number; y: number } | null>(null);
  const [words, setWords] = useState("");
  const linked = searching ? /\/folders\/([\w-]+)/.exec(words)?.[1] : undefined;
  const [linkedFolder, setLinkedFolder] = useState<DriveFile | null>(null);
  useEffect(() => {
    setLinkedFolder(null);
    if (!linked) return;
    let live = true;
    api.get(linked).then((folder) => live && folder.mimeType === FOLDER && setLinkedFolder(folder), () => undefined);
    return () => {
      live = false;
    };
  }, [linked]);
  // My Drive comes first among the suggestions, as the original's, unless the items are there already.
  const [root, setRoot] = useState<DriveFile | null>(null);
  useEffect(() => {
    let live = true;
    api.get(about.rootFolderId).then((folder) => live && setRoot(folder), () => undefined);
    return () => {
      live = false;
    };
  }, [about.rootFolderId]);

  // The shared drives are among them too, as the original's: each its top folder, where that top's last change puts it —
  // those of the drives' first page, so that opening the dialog reads as much in an organization of a thousand drives as of a few.
  const [driveTops, setDriveTops] = useState<DriveFile[]>([]);
  useEffect(() => {
    let live = true;
    api.drives()
      .then((page) => Promise.all(page.drives.map((drive) => api.oneOf(drive.id).catch(() => null))))
      .then((tops) => live && setDriveTops(tops.filter((top): top is DriveFile => top !== null).map((top) => ({ ...top, driveId: top.id }))), () => undefined);
    return () => {
      live = false;
    };
  }, []);

  const folderQuery = `mimeType = ${quoted(FOLDER)} and trashed = false`;
  const sortOrder = `folder,${sort.by}${sort.desc ? " desc" : ""}`;
  const walking = !searching && (place !== null || trail.length > 0);
  const atPlaces = tab === "all" && !walking && !searching;
  const atDrives = walking && place === "drives" && !trail.length;
  const atComputers = walking && place === "computers" && !trail.length;
  // A folder walked into shows its files too, greyed, as the original's; what is shared with the person, its folders.
  const columns = walking && (here !== undefined || place === "shared");
  const within = searching && !everywhere ? scope : null;
  const [q, order] =
    searching
      ? [words.trim() && !linked && !within?.none ? `name contains ${quoted(words.trim())} and ${folderQuery}${within?.term ? ` and ${within.term}` : ""}` : "", "name"]
      : here
        ? [`${quoted(here.id)} in parents and trashed = false`, sortOrder]
        : walking && place === "shared"
          ? [`sharedWithMe = true and ${folderQuery}`, sortOrder]
          : walking || atPlaces
            ? ["", "name"]
            : tab === "starred"
              ? [`starred = true and ${folderQuery}`, "name"]
              : [folderQuery, "modifiedByMeTime desc"];
  const { items, more } = usePages(
    (token) =>
      atDrives
        ? api.driveTops(token)
        : q
        ? api.list(q, order, token, searching ? undefined : here?.driveId).then((answer) => ({ items: answer.files, next: answer.nextPageToken }))
        : Promise.resolve({ items: [], next: undefined }),
    `${atDrives}\n${q}\n${order}\n${made}`, 0, fail,
  );
  const suggesting = tab === "suggested" && !here && !searching;
  const listed = searching && linked ? (linkedFolder ? [linkedFolder] : []) : atComputers ? [] : within?.drives && items ? items.filter((item) => item.driveId) : items;
  const withRoot = (all: DriveFile[]) => {
    if (!suggesting) return all;
    const offered = (top: DriveFile) => !exclude.includes(top.id) && top.id !== current?.id && !hidden.includes(top.id);
    const rest = driveTops.filter(offered).reduce((list, top) => {
      const when = top.modifiedByMeTime ?? top.modifiedTime ?? "";
      const at = list.findIndex((folder) => (folder.modifiedByMeTime ?? "") < when);
      return at < 0 ? [...list, top] : [...list.slice(0, at), top, ...list.slice(at)];
    }, all);
    return root && offered(root) ? [root, ...rest] : rest;
  };
  // In a folder walked into, the items moved and the files stay in the list but can't be picked.
  const folders = listed ? withRoot(listed.filter((folder) => (columns || !exclude.includes(folder.id)) && !(suggesting && (hidden.includes(folder.id) || folder.id === current?.id)))) : null;
  const off = (item: DriveFile) => item.mimeType !== FOLDER || exclude.includes(item.id);
  const isRoot = (folder: DriveFile) => folder.id === about.rootFolderId;
  const open = (folder: DriveFile) =>
    (isRoot(folder) ? (setTab("all"), setPlace("my-drive"), setTrail([])) : searching ? (setPlace(null), setTrail([folder])) : setTrail([...trail, folder]), setSearching(false), setPicked(null));
  const walkTo = (to: Place | null) => (setTab("all"), setPlace(to), setTrail([]), setPicked(null));
  const back = () => (trail.length ? setTrail(trail.slice(0, -1)) : setPlace(null), setPicked(null));
  // Where one stands, from the place down; a shared drive's own name stands for its place once in it.
  const steps = [...(place && !(place === "drives" && trail.length) ? [placeName(place)] : []), ...trail.map((folder) => folder.name)];
  const onStep = (index: number) => (setTrail(trail.slice(0, place && place !== "drives" ? index : index + 1)), setPicked(null));
  useEffect(() => {
    if (!picked || walking) return setWay(null);
    let live = true;
    void (async () => {
      const steps: string[] = [];
      let parent = picked.parents?.[0];
      while (parent && parent !== about.rootFolderId && steps.length < 20) {
        const folder = await api.get(parent).catch(() => null);
        if (!folder) break;
        steps.unshift(folder.name);
        parent = folder.parents?.[0];
      }
      if (parent && parent === about.rootFolderId) steps.unshift(t("nav.myDrive"));
      if (live) setWay({ id: picked.id, steps: [...steps, picked.name] });
    })();
    return () => {
      live = false;
    };
  }, [picked, walking, about.rootFolderId]);
  // The keyboard starts on the tab shown, as the original's, its ring drawn once a key moves it.
  useEffect(() => {
    list.current?.closest(".dialog")?.querySelector<HTMLElement>("[role=tab][aria-selected=true]")?.focus({ preventScroll: true, focusVisible: false } as FocusOptions);
  }, []);
  // Folders newly listed take the keyboard where the folder it was on went.
  useEffect(() => {
    if (document.activeElement?.matches(".dialog")) list.current?.querySelector<HTMLElement>("[role=option]")?.focus({ preventScroll: true });
  }, [items]);

  const target = picked ?? (searching ? null : here) ?? null;
  const find = (
    <button className="icon-button picker-find" aria-label={t("dialog.searchFoldersButton")} onClick={() => {
      // Where one stands stays, for the search to look there and for the way back.
      setScope(
        here ? { name: isRoot(here) ? t("nav.myDrive") : here.name, term: `${quoted(here.id)} in ancestors` }
        : place === "drives" ? { name: placeName(place), drives: true }
        : place === "shared" ? { name: placeName(place), term: "sharedWithMe" }
        : place === "computers" ? { name: placeName(place), none: true }
        : null,
      );
      setEverywhere(false);
      setSearching(true);
      setPicked(null);
    }}>
      <Icon name="search" size={24} />
    </button>
  );
  const cancel = () => (closeDialog(), cancelled && notify(cancelled));
  const submit = async (to: DriveFile | null = target, asked = false) => {
    if (!to || busy) return;
    setBusy(true);
    try {
      const question = !asked && ask ? await ask(to) : null;
      if (question) return (setAsking({ question, to }), setBusy(false));
      await onPick(to);
      closeDialog();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  return (
    <Dialog
      wide="picker"
      title={title}
      onClose={cancel}
      actions={
        <>
          {/* Walked into a folder, the foot offers a new folder there; among the places it says nothing; elsewhere the way to the folder picked. */}
          {walking && here ? (
            <span className="grow">
              <button className="outline-button picker-new" onClick={() => setMaking(true)}>
                <Icon name="newFolder" size={18} /> {t("dialog.newFolder")}
              </button>
            </span>
          ) : walking || atPlaces || (searching && !words.trim()) ? (
            <span className="grow" />
          ) : (
            // A line over the buttons, as the original's: what to do, with the mark, until a folder is picked, then the way to it;
            // My Drive picked keeps the hint, and a shared drive's top says nothing.
            <span className="picker-path">
              {!picked || isRoot(picked) ? (
                <><img src={serviceIconUrl("drive", 16)} srcSet={serviceIconSrcSet("drive", 16)} alt="" />{t("dialog.pickHint")}</>
              ) : picked.id !== picked.driveId && way?.id === picked.id && way.steps.map((step, index) => (
                <Fragment key={index}>
                  {index > 0 && <Icon name="right" size={28} />}
                  <span className={index === way.steps.length - 1 ? "here" : undefined}>{step}</span>
                </Fragment>
              ))}
            </span>
          )}
          <button className="text-button" onClick={cancel}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" disabled={!target || target.id === current?.id || busy} onClick={() => void submit()}>
            {action}
          </button>
        </>
      }
    >
      {current && (
        <div className="picker-current">
          {t("dialog.currentLocation")}
          <span className="chip-static picker-here">
            {current.id === about.rootFolderId ? <Icon name="drive" size={18} /> : current.drive ? <Icon name="sharedDrive" size={18} /> : <KindIcon kind="folder" size={18} />}
            {current.id === about.rootFolderId ? t("nav.myDrive") : current.name}
          </span>
        </div>
      )}
      {searching ? (
        <div className="picker-search">
          <button className="icon-button" aria-label={t("dialog.searchBack")} onClick={() => (setSearching(false), setWords(""), setPicked(null))}>
            <Icon name="back" size={20} />
          </button>
          <label className="picker-search-box">
            <Icon name="search" size={20} />
            <input autoFocus value={words} placeholder={t("dialog.searchFolders")} aria-label={t("dialog.searchFolders")} onChange={(event) => (setWords(event.target.value), setPicked(null))} />
            {scope && (
              <button className={`picker-scope${everywhere ? "" : " on"}`} aria-haspopup="menu"
                onClick={(event) => {
                  event.preventDefault();
                  const box = event.currentTarget.getBoundingClientRect();
                  setScopeMenu({ end: box.right, y: box.bottom + 4 });
                }}>
                {everywhere ? t("place.everywhere") : t("dialog.searchScope", { where: scope.name })}
                <span aria-hidden>▾</span>
              </button>
            )}
          </label>
        </div>
      ) : walking ? (
        <WalkHead back={back} toPlaces={!trail.length} steps={steps} onStep={onStep} find={find} />
      ) : (
      <div className="tabs" role="tablist">
        {(["suggested", "starred", "all"] as Tab[]).map((name) => (
          <button
            key={name}
            role="tab"
            aria-selected={tab === name && !here}
            className={`tab${tab === name && !here ? " selected" : ""}`}
            onClick={() => {
              setTab(name);
              setTrail([]);
              setPicked(null);
            }}
          >
            {t(name === "suggested" ? "dialog.suggested" : name === "starred" ? "dialog.starredTab" : "dialog.allLocations")}
          </button>
        ))}
        <span className="grow" />
        {find}
      </div>
      )}
      {columns && <WalkColumns sort={sort} onSort={setSort} />}
      <div className={`picker-list${walking ? " walking" : ""}`} role="listbox" aria-label={t("dialog.folders")} ref={list}>
        {atPlaces && places.map(({ place: each, label, icon }, index) => (
          <div
            key={each} role="option" tabIndex={index ? -1 : 0} aria-selected={each === "my-drive" && picked?.id === about.rootFolderId}
            className={`picker-row${each === "my-drive" && picked?.id === about.rootFolderId ? " selected" : ""}`}
            onClick={() => setPicked(each === "my-drive" ? rootFile : null)} onDoubleClick={() => walkTo(each)}
            onKeyDown={(event) => event.key === "ArrowRight" && walkTo(each)}
          >
            <Icon name={icon} size={20} />
            <span className="grow">{label()}</span>
            {/* Only My Drive takes items at the top; the other places are walked into. */}
            {each === "my-drive" && (
              <button className="outline-button picker-go" tabIndex={-1} disabled={current?.id === about.rootFolderId || busy} onClick={(event) => (event.stopPropagation(), void submit(rootFile))}>
                {action}
              </button>
            )}
            <button className="icon-button small" tabIndex={-1} aria-label={t("dialog.open")} onClick={(event) => (event.stopPropagation(), walkTo(each))}>
              <Icon name="right" size={18} />
            </button>
          </div>
        ))}
        {atComputers && <WalkEmpty words={t("dialog.noComputers")} />}
        {walking && here && here.id === here.driveId && folders?.length === 0 && <WalkEmpty words={t("dialog.driveEmpty")} />}
        {folders === null && !atPlaces && <div className="muted pad">{t("app.loading")}</div>}
        {searching && !words.trim() && (
          <div className="picker-search-empty">
            <div className="empty-art small" aria-hidden />
            <p>{searchIn(within ? within.name : t("place.everywhere"))}</p>
          </div>
        )}
        {/* No folder found is said under the same picture, as the original's. */}
        {searching && words.trim() && folders?.length === 0 && (
          <div className="picker-search-empty">
            <div className="empty-art small" aria-hidden />
            <p>{t("dialog.searchNone")}</p>
          </div>
        )}
        {folders?.length === 0 && !atPlaces && !atComputers && !(here && here.id === here.driveId) && !searching && (
          <div className="muted pad">{t("dialog.noFolders")}</div>
        )}
        {folders?.map((folder, index) => (
          <div
            key={folder.id}
            role="option"
            tabIndex={picked ? (picked.id === folder.id ? 0 : -1) : index ? -1 : 0}
            aria-selected={picked?.id === folder.id}
            onKeyDown={(event) => {
              if (event.target !== event.currentTarget) return;
              const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
              if (by) {
                const next = folders[index + by];
                if (next) (setPicked(next), list.current?.querySelectorAll<HTMLElement>("[role=option]")[index + by]?.focus());
              } else if (event.key === " " || event.key === "Enter") setPicked(folder);
              else if (event.key === "ArrowRight") open(folder);
              else if (event.key === "ArrowLeft" && trail.length) (setTrail(trail.slice(0, -1)), setPicked(null));
              else return;
              event.preventDefault();
            }}
            className={`picker-row${picked?.id === folder.id ? " selected" : ""}${off(folder) ? " off" : ""}`}
            aria-disabled={off(folder) || undefined}
            onClick={() => !off(folder) && setPicked(folder)}
            onDoubleClick={() => !off(folder) && open(folder)}
          >
            {isRoot(folder) ? (
              <Icon name="drive" size={20} />
            ) : folder.id === folder.driveId ? (
              <Icon name="sharedDrive" size={20} />
            ) : (
              <KindIcon kind={off(folder) ? shownKind(folder) : "folder"} shared={folder.shared} size={off(folder) ? 16 : 20}
                color={picked?.id === folder.id && (folder.folderColorRgb ?? API_FOLDER_COLOR).toLowerCase() === API_FOLDER_COLOR ? "var(--accent)" : folder.folderColorRgb} />
            )}
            <span className="grow">{isRoot(folder) ? t("nav.myDrive") : folder.name}</span>
            {columns && <span className="picker-date">{formatDate(folder.modifiedTime)}</span>}
            {/* The row's own button does the dialog's work there at once, as the original's shows when pointed at. */}
            {!off(folder) && (<>
            <button className="outline-button picker-go" tabIndex={-1} disabled={folder.id === current?.id || busy} onClick={(event) => (event.stopPropagation(), void submit(folder))}>
              {action}
            </button>
            {suggesting && (
              <button className="icon-button small" tabIndex={-1} aria-label={t("row.more")} aria-haspopup="menu"
                onClick={(event) => {
                  event.stopPropagation();
                  const box = event.currentTarget.getBoundingClientRect();
                  setRowMenu({ folder, x: box.left, y: box.bottom });
                }}>
                <Icon name="more" size={18} />
              </button>
            )}
            <button className="icon-button small" tabIndex={-1} aria-label={t("dialog.open")} onClick={(event) => (event.stopPropagation(), open(folder))}>
              <Icon name="right" size={18} />
            </button>
            </>)}
          </div>
        ))}
        {folders && <ListEnd more={more} />}
      </div>
      {scopeMenu && scope && (
        <Menu
          end={scopeMenu.end} y={scopeMenu.y} onClose={() => setScopeMenu(null)} label={t("dialog.searchScopeMenu")}
          items={[
            { label: t("place.everywhere"), icon: <img src={serviceIconUrl("drive", 16)} srcSet={serviceIconSrcSet("drive", 16)} alt="" width={18} height={18} />, checked: everywhere, onSelect: () => setEverywhere(true) },
            { label: t("dialog.searchScope", { where: scope.name }), checked: !everywhere, onSelect: () => setEverywhere(false) },
          ]}
        />
      )}
      {rowMenu && (
        <Menu
          x={rowMenu.x} y={rowMenu.y} onClose={() => setRowMenu(null)} label={t("row.more")}
          items={[{
            label: t("dialog.notHelpful"),
            onSelect: () => {
              const next = [...hidden, rowMenu.folder.id];
              localStorage.setItem(UNHELPFUL, JSON.stringify(next));
              setHidden(next);
              if (picked?.id === rowMenu.folder.id) setPicked(null);
            },
          }]}
        />
      )}
      {making && here && (
        <NewFolderSheet
          onClose={() => setMaking(false)}
          onMake={async (name) => {
            try {
              await api.createFolder(name, here.id);
              setMaking(false);
              setMade(made + 1);
              // The list behind shows it too, as the original's.
              refresh();
            } catch (error) {
              fail(error);
            }
          }}
        />
      )}
      {asking && (
        <PickQuestion
          question={asking.question}
          onNo={() => (setAsking(null), notify(t("toast.moveCancelled")))}
          onYes={() => (setAsking(null), void submit(asking.to, true))}
        />
      )}
    </Dialog>
  );
}

/** The original's question over the picker: on its tinted ground, its words, Cancel and the action as words. */
function PickQuestion({ question, onYes, onNo }: { question: PickAsk; onYes: () => void; onNo: () => void }) {
  return (
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && onNo()} onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onNo())}>
      <div className="pick-question" role="alertdialog" aria-label={question.title}>
        <h2 className="dialog-title">{question.title}</h2>
        <p>{question.body}</p>
        <div className="dialog-actions">
          <button className="text-button" onClick={onNo}>{t("share.cancel")}</button>
          <button className="text-button" autoFocus onClick={onYes}>{question.yes}</button>
        </div>
      </div>
    </div>
  );
}

/** "Search for a location in" a place, its name in bold with its quotes, as the original's. */
function searchIn(where: string) {
  const [before, after = ""] = t("dialog.searchIn").split("{where}");
  return <>{before}<b>{t("dialog.searchInPlace", { where })}</b>{after}</>;
}
