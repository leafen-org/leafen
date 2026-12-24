// The dialog that picks a folder: to move items there, or to put a shortcut
// there. Its tabs are the places used last, starred folders, and all locations,
// walked from the four places at their top: My Drive, the shared drives,
// computers and what is shared with the person.
import { Fragment, useEffect, useRef, useState } from "react";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { openNewTab } from "@leafen/shared-web/ownPlaces";
import { endOf, startOf } from "@leafen/shared-web/readingSides";
import { Menu } from "../Menu";
import { api, FOLDER, quoted, type DriveFile } from "../api";
import { formatDate, shownKind } from "../format";
import { t } from "../i18n";
import { ListEnd, usePages } from "../files/pages";
import { knownFolders } from "../files/shown";
import { framed } from "../framed";
import { API_FOLDER_COLOR, Icon, KindIcon } from "../icons";
import { folderPath } from "../router";
import { useDrive } from "../state";
import { Dialog } from "./Dialog";
import { openOn, useDialogKeyboard } from "./dialogKeyboard";
import { SUGGESTED_MOST, useSuggestedPlaces } from "./suggestedPlaces";
import { NewFolderSheet, placeName, places, rowKeys, WalkColumns, WalkEmpty, WalkHead, type Place, type Sort } from "./pickerPlaces";
import { useWalk, type Tab } from "./pickerWalk";

/** Folders the person said were not helpful suggestions, as a row's menu lets them say: kept on this browser. */
const UNHELPFUL = "leafen:drive:picker:unhelpful";
const unhelpful = (): string[] => {
  try {
    return JSON.parse(localStorage.getItem(UNHELPFUL) ?? "[]") as string[];
  } catch {
    return [];
  }
};

/** A question put before the pick is carried out, where moving changes who has access. */
export type PickAsk = { title: string; body: string; yes: string };
/** Why a folder can't be picked, and whether it is shut — dimmed, and not walked into either. */
export type NotHere = { why: string; shut: boolean };

export function FolderPicker({ title, current, at, action, exclude, notHere, onPick, ask, cancelled }: {
  title: string; /** The folder the items are in. */ current?: { id: string; name: string; driveId?: string }; action: string; exclude: string[];
  /** Folders that can't be picked for what is to go there. */ notHere?: (folder: DriveFile) => NotHere | null;
  /** Where the items are, not suggested, though they may be put there too. */ at?: string[];
  onPick: (folder: DriveFile) => Promise<void>;
  /** Said once the dialog is closed without picking — by Cancel, Escape or a press outside — where that is worth
     saying: over a list, not over an editor's page. */ cancelled?: string;
  /** What to ask first about a folder picked, if anything; turned down, nothing is done and the person is told. */ ask?: (folder: DriveFile) => Promise<PickAsk | null>;
}) {
  const { about, closeDialog, fail, notify, refresh } = useDrive();
  const [asking, setAsking] = useState<{ question: PickAsk; to: DriveFile } | null>(null);
  const [picked, setPicked] = useState<DriveFile | null>(null);
  // Gone anywhere, nothing is picked, and the keyboard goes on to what is there.
  const stepped = useRef(false);
  const { stand, toTabs, goTo, back, up, open, openAt, choose, find: refind } = useWalk(about.rootFolderId, () => ((stepped.current = true), setPicked(null)));
  const { tab, place, trail, finding } = stand;
  // A folder's list's order.
  const [sort, setSort] = useState<Sort>({ by: "name", desc: false });
  const [making, setMaking] = useState(false);
  const [made, setMade] = useState(0);
  const [busy, setBusy] = useState(false);
  const [hidden, setHidden] = useState(unhelpful);
  const [rowMenu, setRowMenu] = useState<{ folder: DriveFile; x: number; y: number } | null>(null);
  // Where the picked folder is, as the foot says it: from My Drive down, or from its shared drive's name.
  const [way, setWay] = useState<{ id: string; steps: string[] } | null>(null);
  const list = useRef<HTMLDivElement>(null);
  const rootFile = { id: about.rootFolderId, name: t("nav.myDrive"), mimeType: FOLDER } as DriveFile;
  // Where one stands: the folder walked into, or My Drive's top once walked to it.
  const here: DriveFile | undefined = trail[trail.length - 1] ?? (place === "my-drive" ? rootFile : undefined);
  // Finding a folder by its name, or by a folder's address pasted, by the search over the tabs.
  const searching = finding !== null;
  const { words, scope, everywhere } = finding ?? { words: "", scope: null, everywhere: false };
  const [scopeMenu, setScopeMenu] = useState<{ end: number; y: number } | null>(null);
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
  // Not where the items are already, nor the items themselves.
  const suggested = useSuggestedPlaces([...exclude, ...(at ?? []), ...(current ? [current.id] : [])], about.rootFolderId, fail);

  const folderQuery = `mimeType = ${quoted(FOLDER)} and trashed = false`;
  const sortOrder = `folder,${sort.by}${sort.desc ? " desc" : ""}`;
  const walking = !searching && (place !== null || trail.length > 0);
  const atPlaces = tab === "all" && !walking && !searching;
  const atDrives = walking && place === "drives" && !trail.length;
  const atComputers = walking && place === "computers" && !trail.length;
  // A folder walked into shows its files too, greyed; what is shared with the person, its folders.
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
              : ["", "name"];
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
  const refused = (folder: DriveFile) => notHere?.(folder) ?? null;
  // In a folder walked into, the items moved and the files stay in the list but can't be picked. A place that takes nothing of
  // these is no suggestion; the other lists have it, to look for one in it that does.
  const folders = suggesting
    ? (suggested?.filter((folder) => !hidden.includes(folder.id) && !refused(folder)).slice(0, SUGGESTED_MOST) ?? null)
    : listed ? listed.filter((folder) => columns || !exclude.includes(folder.id)) : null;
  const emptyFolder = walking && here !== undefined && folders?.length === 0;
  const off = (item: DriveFile) => item.mimeType !== FOLDER || exclude.includes(item.id) || refused(item)?.shut === true;
  const rootShut = refused(rootFile);
  const shut = (each: Place) => each === "my-drive" && rootShut?.shut === true;
  const isRoot = (folder: DriveFile) => folder.id === about.rootFolderId;
  const walkTo = (to: Place) => goTo({ tab: "all", place: to, trail: [] });
  // Where one stands, from the place down; a shared drive's own name stands for its place once in it.
  const steps = [...(place && !(place === "drives" && trail.length) ? [placeName(place)] : []), ...trail.map((folder) => folder.name)];
  const onStep = (index: number) => goTo({ trail: trail.slice(0, place && place !== "drives" ? index : index + 1) });
  // The place the items are in now, opened by its name over the list.
  const openCurrent = () => {
    if (!current || (!searching && here?.id === current.id)) return;
    const known = knownFolders.get(current.id);
    openAt(known ?? ({ ...current, mimeType: FOLDER } as DriveFile), known ? undefined : () => api.oneOf(current.id));
  };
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
  // The keyboard starts on the tab shown.
  useEffect(() => {
    const shown = list.current?.closest(".dialog")?.querySelector<HTMLElement>("[role=tab][aria-selected=true]");
    if (shown) openOn(shown);
  }, []);
  // Gone into a folder, the keyboard is on the first of what is there; back at the tabs, on the one shown. A search has it in its field.
  useEffect(() => {
    if (!stepped.current || (!searching && !atPlaces && folders === null)) return;
    stepped.current = false;
    const dialog = searching ? null : list.current?.closest(".dialog");
    const first = walking ? dialog?.querySelector<HTMLElement>("[role=option]") ?? dialog?.querySelector<HTMLElement>(".picker-walk button") : dialog?.querySelector<HTMLElement>("[role=tab][aria-selected=true]");
    first?.focus({ preventScroll: true });
  }, [stand, folders, searching, atPlaces, walking]);

  const target = picked ?? (searching ? null : here) ?? null;
  const find = (
    <button className="icon-button picker-find" aria-label={t("dialog.searchFoldersButton")} onClick={() => {
      // Begun where one stands, the search looks there.
      const scope =
        here ? { name: isRoot(here) ? t("nav.myDrive") : here.name, term: `${quoted(here.id)} in ancestors` }
        : place === "drives" ? { name: placeName(place), drives: true }
        : place === "shared" ? { name: placeName(place), term: "sharedWithMe" }
        : place === "computers" ? { name: placeName(place), none: true }
        : null;
      goTo({ finding: { words: "", scope, everywhere: false } });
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
              <button className="outline-button picker-new" disabled={here.capabilities?.canAddChildren === false} onClick={() => setMaking(true)}>
                <Icon name="newFolder" size={18} /> {t("dialog.newFolder")}
              </button>
            </span>
          ) : walking || atPlaces || (searching && !words.trim()) ? (
            <span className="grow" />
          ) : (
            // A line over the buttons: what to do, with the mark, until a folder is picked, then the way to it; My Drive picked
            // keeps the hint, and a shared drive's top says nothing.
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
          <span data-tip={(target && refused(target)?.why) ?? undefined}>
            <button className="text-button primary" disabled={!target || target.id === current?.id || refused(target) !== null || busy} onClick={() => void submit()}>
              {action}
            </button>
          </span>
        </>
      }
    >
      {current && (
        <div className="picker-current">
          {t("dialog.currentLocation")}
          <button className="chip-static picker-here" onClick={openCurrent}>
            {current.id === about.rootFolderId ? <Icon name="drive" size={18} /> : current.id === current.driveId ? <Icon name="sharedDrive" size={18} /> : <KindIcon kind="folder" size={18} />}
            <span>{current.id === about.rootFolderId ? t("nav.myDrive") : current.name}</span>
          </button>
          {/* Over an editor's page there is no list behind the dialog to see the place in. */}
          {framed && (
            <button className="icon-button small picker-there" aria-label={t("menu.newTab")} onClick={() => openNewTab(folderPath(current.id, about.rootFolderId))}>
              <Icon name="open" size={24} />
            </button>
          )}
        </div>
      )}
      {searching ? (
        <div className="picker-search">
          <button className="icon-button" aria-label={t("dialog.searchBack")} onClick={back}>
            <Icon name="back" size={20} />
          </button>
          <label className="picker-search-box">
            <Icon name="search" size={20} />
            <input autoFocus value={words} placeholder={t("dialog.searchFolders")} aria-label={t("dialog.searchFolders")} onChange={(event) => (refind({ words: event.target.value }), setPicked(null))} />
            {scope && (
              <button className={`picker-scope${everywhere ? "" : " on"}`} aria-haspopup="menu"
                onClick={(event) => {
                  event.preventDefault();
                  const box = event.currentTarget.getBoundingClientRect();
                  setScopeMenu({ end: endOf(box), y: box.bottom + 4 });
                }}>
                {everywhere ? t("place.everywhere") : t("dialog.searchScope", { where: scope.name })}
                <span aria-hidden>▾</span>
              </button>
            )}
          </label>
        </div>
      ) : walking ? (
        <WalkHead back={back} toPlaces={toTabs} steps={steps} onStep={onStep} find={find} />
      ) : (
      <div className="tabs" role="tablist">
        {(["suggested", "starred", "all"] as Tab[]).map((name) => (
          <button
            key={name}
            role="tab"
            aria-selected={tab === name && !here}
            className={`tab${tab === name && !here ? " selected" : ""}`}
            onClick={() => choose(name)}
          >
            {t(name === "suggested" ? "dialog.suggested" : name === "starred" ? "dialog.starredTab" : "dialog.allLocations")}
          </button>
        ))}
        <span className="grow" />
        {find}
      </div>
      )}
      {columns && !emptyFolder && <WalkColumns sort={sort} onSort={setSort} />}
      <div className={`picker-list${walking ? " walking" : ""}`} role="listbox" aria-label={t("dialog.folders")} ref={list}>
        {atPlaces && places.map(({ place: each, label, icon }, index) => (
          <div
            key={each} role="option" tabIndex={index ? -1 : 0} aria-selected={each === "my-drive" && picked?.id === about.rootFolderId}
            className={`picker-row${each === "my-drive" && picked?.id === about.rootFolderId ? " selected" : ""}${shut(each) ? " off" : ""}`}
            aria-disabled={shut(each) || undefined} aria-description={shut(each) ? rootShut?.why : undefined} data-tip={shut(each) ? rootShut?.why : undefined}
            onClick={() => !shut(each) && setPicked(each === "my-drive" ? rootFile : null)} onDoubleClick={() => !shut(each) && walkTo(each)}
            onKeyDown={(event) => rowKeys(event, { pick: () => !shut(each) && setPicked(each === "my-drive" ? rootFile : null), open: () => !shut(each) && walkTo(each) })}
          >
            <Icon name={icon} size={20} />
            <span className="grow">{label()}</span>
            {/* Only My Drive takes items at the top; the other places are walked into. */}
            {each === "my-drive" && !rootShut && (
              <button className="outline-button picker-go" tabIndex={-1} disabled={current?.id === about.rootFolderId || busy} onClick={(event) => (event.stopPropagation(), void submit(rootFile))}>
                {action}
              </button>
            )}
            {!shut(each) && (
              <button className="icon-button small" tabIndex={-1} aria-label={t("dialog.open")} onClick={(event) => (event.stopPropagation(), walkTo(each))}>
                <Icon name="right" size={18} />
              </button>
            )}
          </div>
        ))}
        {atComputers && <WalkEmpty words={t("dialog.noComputers")} />}
        {emptyFolder && <WalkEmpty words={t(here?.id === here?.driveId ? "dialog.driveEmpty" : "drives.computerEmpty")} />}
        {folders === null && !atPlaces && <div className="muted pad">{t("app.loading")}</div>}
        {searching && !words.trim() && (
          <div className="picker-search-empty">
            <div className="empty-art small" aria-hidden />
            <p>{searchIn(within ? within.name : t("place.everywhere"))}</p>
          </div>
        )}
        {/* No folder found is said under the same picture. */}
        {searching && words.trim() && folders?.length === 0 && (
          <div className="picker-search-empty">
            <div className="empty-art small" aria-hidden />
            <p>{t("dialog.searchNone")}</p>
          </div>
        )}
        {folders?.length === 0 && !atPlaces && !atComputers && !emptyFolder && !searching && (
          <div className="muted pad">{t("dialog.noFolders")}</div>
        )}
        {folders?.map((folder, index) => (
          <div
            key={folder.id}
            role="option"
            tabIndex={picked ? (picked.id === folder.id ? 0 : -1) : index ? -1 : 0}
            aria-selected={picked?.id === folder.id}
            onKeyDown={(event) => rowKeys(event, { pick: () => setPicked(off(folder) ? null : folder), open: () => !off(folder) && open(folder), up: trail.length ? up : undefined })}
            className={`picker-row${picked?.id === folder.id ? " selected" : ""}${off(folder) ? " off" : ""}${folder.mimeType === FOLDER ? "" : " file"}`}
            aria-disabled={off(folder) || undefined} aria-description={refused(folder)?.why} data-tip={refused(folder)?.why}
            onClick={() => !off(folder) && setPicked(folder)}
            onDoubleClick={() => !off(folder) && open(folder)}
          >
            {isRoot(folder) ? (
              <Icon name="drive" size={20} />
            ) : folder.id === folder.driveId ? (
              <Icon name="sharedDrive" size={20} />
            ) : (
              <KindIcon kind={shownKind(folder)} shared={folder.shared} size={folder.mimeType === FOLDER ? 20 : 16}
                color={picked?.id === folder.id && (folder.folderColorRgb ?? API_FOLDER_COLOR).toLowerCase() === API_FOLDER_COLOR ? "var(--accent)" : folder.folderColorRgb} />
            )}
            <span className="grow">{isRoot(folder) ? t("nav.myDrive") : folder.name}</span>
            {columns && <span className="picker-date">{formatDate(folder.modifiedTime)}</span>}
            {/* The row's own button does the dialog's work there at once, and shows when pointed at. */}
            {!off(folder) && (<>
            {!refused(folder) && (
              <button className="outline-button picker-go" tabIndex={-1} disabled={folder.id === current?.id || busy} onClick={(event) => (event.stopPropagation(), void submit(folder))}>
                {action}
              </button>
            )}
            {suggesting && (
              <button className="icon-button small" tabIndex={-1} aria-label={t("row.more")} aria-haspopup="menu"
                onClick={(event) => {
                  event.stopPropagation();
                  const box = event.currentTarget.getBoundingClientRect();
                  setRowMenu({ folder, x: startOf(box), y: box.bottom });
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
            { label: t("place.everywhere"), icon: <img src={serviceIconUrl("drive", 16)} srcSet={serviceIconSrcSet("drive", 16)} alt="" width={18} height={18} />, checked: everywhere, onSelect: () => refind({ everywhere: true }) },
            { label: t("dialog.searchScope", { where: scope.name }), checked: !everywhere, onSelect: () => refind({ everywhere: false }) },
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
              // The list behind shows it too.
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
          onNo={() => (setAsking(null), cancelled && notify(cancelled))}
          onYes={() => (setAsking(null), void submit(asking.to, true))}
        />
      )}
    </Dialog>
  );
}

/** The question over the picker: on its tinted ground, its words, Cancel and the action as words. */
function PickQuestion({ question, onYes, onNo }: { question: PickAsk; onYes: () => void; onNo: () => void }) {
  const keyboard = useDialogKeyboard();
  return (
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && onNo()} onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onNo())}>
      <div className="pick-question" {...keyboard} role="alertdialog">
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

/** "Search for a location in" a place, its name in bold with its quotes. */
function searchIn(where: string) {
  return <>{sentencePlaces({ where: <b>{t("dialog.searchInPlace", { where })}</b> }, (at) => t("dialog.searchIn", at))}</>;
}
