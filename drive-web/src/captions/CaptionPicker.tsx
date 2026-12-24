// The window that picks a caption track's file: its search over the drive, and
// its tabs — recent files, an upload from the computer, My Drive, the shared
// drives and what is shared with the person — their files as cards or as a
// list, a folder walked into.
import { Fragment, useEffect, useRef, useState } from "react";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { readText } from "@leafen/shared-web/readText";
import { api, ApiError, FOLDER, quoted, SHORTCUT, type DriveFile } from "../api";
import { formatDate, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { dateGroup, recency } from "../files/dateGroups";
import { ListEnd, usePages } from "../files/pages";
import { Thumbnail } from "../files/Thumbnail";
import { useKeyboardBack } from "../shell/keyboardPlace";
import { useDrive } from "../state";

type Tab = "recent" | "upload" | "my-drive" | "drives" | "shared";
const TABS: [Tab, Parameters<typeof t>[0]][] = [
  ["recent", "captions.tabRecent"], ["upload", "captions.tabUpload"], ["my-drive", "nav.myDrive"], ["drives", "nav.sharedDrives"], ["shared", "nav.sharedWithMe"],
];

/** The most a track's file holds, as the drive takes one. */
const CAPTION_MOST = 1 << 20;

/** A file picked: one in the drive, or one from the computer, read. */
export type PickedCaption = { name: string; sourceFileId?: string; content?: string };

export function CaptionPicker({ onPick, onClose }: { onPick: (picked: PickedCaption) => void; onClose: () => void }) {
  const { about, fail } = useDrive();
  useKeyboardBack();
  const [tab, setTab] = useState<Tab>("recent");
  const [trail, setTrail] = useState<DriveFile[]>([]);
  const [words, setWords] = useState("");
  const [cards, setCards] = useState(true);
  const [picked, setPicked] = useState<DriveFile | null>(null);
  const here = trail[trail.length - 1];
  const searching = words.trim() !== "";
  const linked = /\/(?:file\/d|folders)\/([\w-]+)/.exec(words)?.[1];
  const live = `trashed = false`;
  const [q, order] =
    linked ? ["", ""]
    : searching ? [`name contains ${quoted(words.trim())} and ${live}`, "folder,name"]
    : here ? [`${quoted(here.id)} in parents and ${live}`, "folder,name"]
    // What the person took out of their views is found by its name, not among the recent, where a file opened by its shortcut is itself.
    : tab === "recent" ? [`mimeType != ${quoted(FOLDER)} and mimeType != ${quoted(SHORTCUT)} and removedByMe = false and ${live}`, "recency desc"]
    : tab === "my-drive" ? [`${quoted(about.rootFolderId)} in parents and ${live}`, "folder,name"]
    : tab === "shared" ? [`sharedWithMe = true and ${live}`, "folder,name"]
    : ["", ""];
  const atDrives = tab === "drives" && !here && !searching && !linked;
  const { items, more } = usePages(
    (token) =>
      atDrives
        ? api.driveTops(token)
        : q
          ? api.list(q, order, token, here?.driveId).then((answer) => ({ items: answer.files, next: answer.nextPageToken }))
          : Promise.resolve({ items: [], next: undefined }),
    `${atDrives}\n${q}\n${order}`, 0, fail,
  );
  // A file's address pasted is the file itself.
  const [linkedFile, setLinkedFile] = useState<DriveFile | null>(null);
  useEffect(() => {
    setLinkedFile(null);
    if (!linked) return;
    let on = true;
    api.get(linked).then((file) => on && setLinkedFile(file), () => undefined);
    return () => void (on = false);
  }, [linked]);
  // Recent files are under the day they were last used.
  const grouped = tab === "recent" && !here && !searching && !linked;
  const shown = linked ? (linkedFile ? [linkedFile] : []) : items;
  const choose = (file: DriveFile) => (file.mimeType === FOLDER ? (setTrail([...trail, file]), setWords(""), setPicked(null)) : onPick({ name: file.name, sourceFileId: file.id }));
  const go = (to: Tab) => (setTab(to), setTrail([]), setWords(""), setPicked(null));
  const fromComputer = useRef<HTMLInputElement>(null);
  // Its letters are read as the drive reads those of a file picked from it.
  const read = async (file: File) => {
    if (file.size > CAPTION_MOST) throw new ApiError(413, "captionTooLarge", "");
    const told = readText(new Uint8Array(await file.arrayBuffer()));
    if (!told) throw new ApiError(400, "captionLettersUnknown", "");
    onPick({ name: file.name, content: told.text });
  };
  const take = (files: FileList | null) => files?.[0] && void read(files[0]).catch(fail);
  return (
    <div className="scrim caption-scrim" onMouseDown={(event) => event.target === event.currentTarget && onClose()}
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
      <div className="caption-picker" role="dialog" aria-label={t("captions.pickTitle")}>
        <div className="caption-picker-head">
          {/* While searching, the head leads back instead of naming the window, and the tabs give way. */}
          {searching ? (
            <button className="text-button caption-picker-back" onClick={() => (setWords(""), setPicked(null))}>
              <Icon name="back" size={20} /> {t("captions.back")}
            </button>
          ) : (
            <>
              <img src={serviceIconUrl("drive", 24)} srcSet={serviceIconSrcSet("drive", 24)} alt="" width={20} height={20} />
              <h2>{t("captions.pickTitle")}</h2>
            </>
          )}
          <label className="caption-picker-search">
            <Icon name="search" size={20} />
            <input value={words} placeholder={t("captions.pickSearch")} aria-label={t("captions.pickSearch")} onChange={(event) => (setWords(event.target.value), setPicked(null))} />
          </label>
          <button className="icon-button" aria-label={t("dialog.close")} onClick={onClose}><Icon name="close" size={20} /></button>
        </div>
        {!searching && <div className="tabs caption-picker-tabs" role="tablist">
          {TABS.map(([name, label]) => (
            <button key={name} role="tab" aria-selected={tab === name && !searching} className={`tab${tab === name && !searching ? " selected" : ""}`} onClick={() => go(name)}>
              {t(label)}
            </button>
          ))}
        </div>}
        {tab === "upload" && !searching ? (
          <div className="caption-picker-drop" onDragOver={(event) => event.preventDefault()} onDrop={(event) => (event.preventDefault(), take(event.dataTransfer.files))}>
            <div className="empty-art small" aria-hidden />
            <p>{t("captions.dropHere")}</p>
            <button className="pill-button primary" onClick={() => fromComputer.current?.click()}>{t("captions.browse")}</button>
            <input ref={fromComputer} type="file" accept=".srt,.vtt,text/vtt,application/x-subrip" hidden onChange={(event) => take(event.target.files)} />
          </div>
        ) : (
          <>
            <div className="caption-picker-bar">
              {here ? (
                <span className="caption-picker-trail">
                  <button className="text-button" onClick={() => (setTrail([]), setPicked(null))}>{t(TABS.find(([name]) => name === tab)?.[1] ?? "nav.myDrive")}</button>
                  {trail.map((folder, index) => (
                    <span key={folder.id}><Icon name="right" size={20} /><button className="text-button" onClick={() => setTrail(trail.slice(0, index + 1))}>{folder.name}</button></span>
                  ))}
                </span>
              ) : <span className="grow" />}
              <span className="caption-picker-views" role="group">
                <button className={`icon-button small${cards ? "" : " on"}`} aria-label={t("view.list")} aria-pressed={!cards} onClick={() => setCards(false)}><Icon name="list" size={18} /></button>
                <button className={`icon-button small${cards ? " on" : ""}`} aria-label={t("view.grid")} aria-pressed={cards} onClick={() => setCards(true)}><Icon name="grid" size={18} /></button>
              </span>
            </div>
            <div className={`caption-picker-list${cards ? " cards" : ""}`} role="listbox" aria-label={t("captions.pickTitle")}>
              {shown === null && <div className="muted pad">{t("app.loading")}</div>}
              {shown?.length === 0 && <div className="muted pad">{t("captions.noFiles")}</div>}
              {shown?.map((file, index) => (
                <Fragment key={file.id}>
                {grouped && dateGroup(recency(file)) !== dateGroup(recency(shown[index - 1] ?? {} as DriveFile), "") && (
                  <h3 className="caption-picker-group">{dateGroup(recency(file))}</h3>
                )}
                <div role="option" tabIndex={0} aria-selected={picked?.id === file.id} className={`caption-picker-item${picked?.id === file.id ? " selected" : ""}`}
                  onClick={() => setPicked(file)} onDoubleClick={() => choose(file)} onKeyDown={(event) => event.key === "Enter" && choose(file)}>
                  {cards && <span className="caption-picker-picture">{file.mimeType === FOLDER ? <KindIcon kind="folder" size={64} /> : <Thumbnail file={file} size={64} />}</span>}
                  <span className="caption-picker-name">
                    {file.id === file.driveId ? <Icon name="sharedDrive" size={16} /> : <KindIcon kind={shownKind(file)} color={file.folderColorRgb} size={16} />}
                    <span>{file.name}</span>
                  </span>
                  {!cards && <span className="muted">{formatDate(file.modifiedTime)}</span>}
                </div>
                </Fragment>
              ))}
              {shown && <ListEnd more={more} />}
            </div>
          </>
        )}
        {picked && picked.mimeType !== FOLDER && (
          <div className="caption-picker-foot">
            <button className="pill-button primary" onClick={() => choose(picked)}>{t("captions.select")}</button>
            <button className="text-button" onClick={onClose}>{t("dialog.cancel")}</button>
          </div>
        )}
      </div>
    </div>
  );
}
