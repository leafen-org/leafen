// A file's tools, wherever a file stands: on hover sharing it, its download,
// its details, writing it (its uploader's, a file of words) and ⋮, whose
// lines stand as menuOrder.ts has them. Editing what it is called is its
// uploader's (a picture or a PDF), its link for anyone where the workspace
// lets files be shared publicly, deleting it the uploader's own (asked
// first). The tab and the folder are its conversation's, so they are offered
// where it was shared. A file opened large has the same ⋮, its thread and
// its details among them, and a right-click on one opens its menu at the
// pointer. The windows stand apart from the tools, which show only while the
// file is under the pointer. One with no address of its own — a canvas, a
// list, one whose bytes are still to come — is neither downloaded, read raw,
// sent on nor given a link outside; a canvas and a list are shared from
// where they open.
import { useContext, useState, type MouseEvent, type ReactNode } from "react";

import { act, sayCant, sayDone } from "./act";
import { AskCard } from "./AskCard";
import { Confirm } from "./Confirm";
import { copyImage } from "./copyImage";
import { ExternalLink } from "./ExternalLink";
import { FileDetails, FileNameDetails } from "./FileDetails";
import { addFileTab, FileFolderLines, useNewFileFolder } from "./FileFolders";
import { isPdf, isVideo, openFileDetails, openingOf, PICTURES } from "./fileOpening";
import { FileSectionLines, FileStar } from "./FileSections";
import { FileFace } from "./FileFace";
import * as I from "./icons";
import { fileTodo } from "./list/ListHead";
import { isFileSaved, saveFile } from "./SavedFiles";
import { broadcast } from "./liveBus";
import { inOrder, MenuParts } from "./MenuParts";
import { FILE_TOOLS } from "./menuOrder";
import type { ShownFile } from "./MessageFiles";
import { shownName, usePublicFiles } from "./quick";
import { useVideoStill } from "./StillPicker";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer, Under } from "./Under";
import { PeopleContext } from "./usePeople";
import { WordsEdit } from "./WordsEdit";
import type { Word, Words } from "./words";
import { fileTarget } from "./mrkdwn";

/** Who sent a file and when, as its details and its share window say it;
 * the conversation it was shared in, what reads its message's thread, and
 * what closes its view where a window of its own comes in its place. */
export type SentBy = { sender: string; at?: Date; channel?: string; onThread?: () => void; back?: () => void; leave?: () => void };

/** What a folder does with a file it keeps, in its ⋮: moving it to another, taking it out. */
export type KeptIn = (close: () => void) => { move?: ReactNode; remove?: ReactNode };

export type FileTools = {
  /** The row over a file under the pointer. */
  tools: (file: ShownFile, by?: SentBy, corner?: () => void) => ReactNode;
  /** Those at the foot of its details, which share it themselves. */
  foot: (file: ShownFile, by?: SentBy) => ReactNode;
  /** Those of its line in the Files tab: download, its ☆ and ⋮. */
  line: (file: ShownFile, by?: SentBy) => ReactNode;
  /** Those of its line in a conversation's folder: download, its words edited
   * and ⋮, where it is moved or taken out of the folder in place of deleting it. */
  kept: (file: ShownFile, by: SentBy, ends: KeptIn) => ReactNode;
  /** Its ⋮ alone, under a file opened large. */
  menu: (file: ShownFile, by?: SentBy) => ReactNode;
  /** A picture's, a video's or a sound's ⋮ in a message; what plays can be held at the corner by it. */
  media: (file: ShownFile, by: SentBy, corner?: () => void) => ReactNode;
  /** The two over a picture in a message: its download and ⋮. */
  over: (file: ShownFile, by: SentBy) => ReactNode;
  /** Opens its menu at the pointer (a right-click on it), by the file its tools are of. */
  asked: (event: MouseEvent<HTMLElement>, files: ShownFile[], by?: SentBy) => void;
  /** The window for a picture's name and words. */
  describe: (file: ShownFile) => void;
  /** Deletes one for good, asked first. */
  remove: (file: ShownFile) => void;
  windows: ReactNode;
};

export function useFileTools(t: Words, me: string): FileTools {
  const { users } = useContext(PeopleContext);
  const [menu, setMenu] = useState("");
  const [under, setUnder] = useState<"" | "sections" | "folders" | "opens">("");
  const [naming, setNaming] = useState<ShownFile | null>(null);
  const newFolder = useNewFileFolder(t);
  const still = useVideoStill(t);
  const [deleting, setDeleting] = useState<ShownFile | null>(null);
  const [describing, setDescribing] = useState<ShownFile | null>(null);
  const [writing, setWriting] = useState<ShownFile | null>(null);
  // A file whose link for anyone is shown, and the links made or taken away
  // here since the files were read.
  const [linking, setLinking] = useState<ShownFile | null>(null);
  const [links, setLinks] = useState<Record<string, string>>({});
  const linkOf = (file: ShownFile) => links[file.id] ?? file.link;
  const publicFiles = usePublicFiles();
  const [pointed, setPointed] = useState<{ x: number; y: number; file: ShownFile; by?: SentBy } | null>(null);
  const close = () => (setMenu(""), setUnder(""), setPointed(null));
  const item = (word: Word, run: () => void, Icon?: typeof I.Plus, danger = false, After?: typeof I.Plus) => (
    <button type="button" role="menuitem" className={danger ? "m-menu-danger" : undefined} onClick={() => (close(), run())}>
      {Icon && <Icon size={16} />}
      <span>{t(word)}</span>
      {After && <After size={14} />}
    </button>
  );
  const sections = (file: ShownFile) => (
    <SubmenuRow open={under === "sections"} onOpen={() => setUnder("sections")} onClose={() => setUnder("")} row={<><span>{t("addToSection")}</span><I.CaretRight size={14} /></>}>
      <Submenu><FileSectionLines t={t} file={file.id} name={file.title || file.name} onDone={close} /></Submenu>
    </SubmenuRow>
  );
  // A document opens in a tab, a new browser tab, and in its view; a file
  // of words or any other is read raw. Its tab and its folder are where it
  // was shared, so only offered there.
  const opensAsPages = (file: ShownFile) => openingOf(file) === "document";
  const top = (file: ShownFile, by?: SentBy) => me && file.url && by?.channel ? by.channel : "";
  const tops = (file: ShownFile, by?: SentBy) => top(file, by) ? {
    "add-to-folder": (
      <SubmenuRow open={under === "folders"} onOpen={() => setUnder("folders")} onClose={() => setUnder("")} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
        <Submenu><FileFolderLines t={t} file={file} channel={top(file, by)} onDone={close} onNew={() => newFolder.ask(file, top(file, by))} /></Submenu>
      </SubmenuRow>
    ),
    "add-as-tab": (opensAsPages(file) || PICTURES.has(file.mimetype)) && item("addAsTab", () => void addFileTab(t, file, top(file, by))),
  } : {};
  const edits = (file: ShownFile) => file.user === me && (PICTURES.has(file.mimetype) || isPdf(file)) &&
    item("fileDetails", () => (PICTURES.has(file.mimetype) ? setDescribing(file) : setNaming(file)));
  // One file's ⋮ stands under its view and at the foot of its details at once: each opens its own.
  const more = (file: ShownFile, large: boolean, by?: SentBy, ends?: KeptIn, corner?: () => void) => {
    const own = `${large ? "view" : "row"} ${file.id}`;
    return (
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={menu === own}
          onClick={() => (menu === own ? close() : setMenu(own))}>
          {large ? <I.Dots size={20} /> : <I.Kebab size={16} />}
        </button>
        {menu === own && (
          <Under label={t("moreActions")} className="m-file-under" onClose={close}>
            <MenuParts t={t} menu="file" rows={{
              thread: large && by?.onThread && item("fileViewThread", by.onThread),
              "copy-link": item("copyFileLink", () => broadcast({ type: "copy_file_link", file: file.id })),
              "new-tab": !large && fileTarget(file.url ?? "") && item(opensAsPages(file) ? "fileOpenNewTab" : "viewRawFile", () => window.open(fileTarget(file.url ?? "")!, "_blank", "noreferrer"), undefined, false, I.OpenInNew),
              corner: corner && item("pinToCorner", corner),
              details: (large || ends) && item("fileDetailsView", () => openFileDetails(file, by?.sender ?? "", by?.at, by?.back)),
              edit: edits(file),
              save: me && item(isFileSaved(file.id) ? "removeFromSaved" : "addToSaved", () => saveFile(t, file.id, sayDone), I.Bookmark),
              todo: me && item("addTodo", () => fileTodo(t, file.id, sayDone), I.CheckCircle),
              "add-to-section": me && sections(file),
              ...tops(file, by),
              "external-link": outside(file, by),
              delete: !ends && file.user === me && item(file.clip ? "deleteClip" : "deleteFile", () => setDeleting(file), undefined, true),
              ...ends?.(close),
            }} />
          </Under>
        )}
      </span>
    );
  };
  const copied = (file: ShownFile) => PICTURES.has(file.mimetype) &&
    item("copyImage", () => void copyImage(file.url!).then((went) => (went ? sayDone(t("imageCopied")) : sayCant(t("imageNotCopied")))));
  const outside = (file: ShownFile, by?: SentBy) => file.url && (publicFiles || linkOf(file)) && me &&
    item(linkOf(file) ? "viewExternalLink" : "createExternalLink", () => (by?.leave?.(), setLinking(file)));
  // A picture's or a video's own ⋮ in a message: sharing it and where it opens too — its thread, a window of its own, the corner.
  const media: FileTools["media"] = (file, by, corner) => {
    const own = `media ${file.id}`;
    return (
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={menu === own}
          onClick={() => (menu === own ? close() : setMenu(own))}>
          <I.Kebab size={16} />
        </button>
        {menu === own && (
          <Under label={t("moreActions")} className="m-file-under" onClose={close}>
            <MenuParts t={t} menu="given" rows={{
              share: me && file.url && item("shareFileButton", () => share(file, by)),
              "copy-link": item("copyLink", () => broadcast({ type: "copy_file_link", file: file.id })),
              "copy-image": copied(file),
              // A picture has its own button for it.
              download: !PICTURES.has(file.mimetype) && file.download && item("download", () => Object.assign(document.createElement("a"), { href: file.download, download: file.name }).click()),
              details: item("fileDetailsView", () => openFileDetails(file, by.sender, by.at, by.back)),
              corner: corner && !isVideo(file) && item("pinToCorner", corner),
              edit: file.user === me && PICTURES.has(file.mimetype) && item("imageDetails", () => setDescribing(file)),
              still: file.user === me && Boolean(me) && isVideo(file) && item("editStill", () => still.ask(file)),
              save: me && PICTURES.has(file.mimetype) && item(isFileSaved(file.id) ? "removeFromSaved" : "addToSaved", () => saveFile(t, file.id, sayDone)),
              todo: me && PICTURES.has(file.mimetype) && item("addTodo", () => fileTodo(t, file.id, sayDone)),
              "external-link": PICTURES.has(file.mimetype) && outside(file),
              "open-in": (
                <SubmenuRow open={under === "opens"} onOpen={() => setUnder("opens")} onClose={() => setUnder("")} row={<><span>{t("mediaOpenIn")}</span><I.CaretRight size={14} /></>}>
                  <Submenu>
                    {by.onThread && item("mediaOpenInThread", by.onThread)}
                    {fileTarget(file.url ?? "") && item("openInNewWindow", () => window.open(fileTarget(file.url ?? "")!, "_blank", "noreferrer"))}
                    {corner && isVideo(file) && item("pinToCorner", corner)}
                  </Submenu>
                </SubmenuRow>
              ),
              "add-to-section": me && sections(file),
              ...tops(file, by),
              delete: file.user === me && item(file.clip ? "deleteClip" : "deleteFile", () => setDeleting(file), undefined, true),
            }} />
          </Under>
        )}
      </span>
    );
  };
  const downloads = (file: ShownFile) => file.download && (
    <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
  );
  const over: FileTools["over"] = (file, by) => <span className="m-picture-tools" data-file={file.id}>{downloads(file)}{media(file, by)}</span>;
  const writes = (file: ShownFile) => file.url && file.user === me && file.editable && (
    <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={() => setWriting(file)}><I.Edit size={16} /></button>
  );
  const first = (file: ShownFile) => <>{downloads(file)}{writes(file)}</>;
  const share = (file: ShownFile, by?: SentBy) => broadcast({ type: "share_file", file, sender: by?.sender, at: by?.at?.getTime() });
  const asked: FileTools["asked"] = (event, files, by) => {
    // The nearest thing around the pointer that holds one file's tools is that file.
    let holder = event.target as HTMLElement | null;
    while (holder && holder !== event.currentTarget && !holder.querySelector("[data-file]")) holder = holder.parentElement;
    const own = holder && holder !== event.currentTarget ? holder.querySelectorAll<HTMLElement>("[data-file]") : [];
    const file = own.length === 1 ? files.find((one) => one.id === own[0].dataset.file) : undefined;
    if (!file?.url || (event.target as Element).closest(".m-menu")) return;
    event.preventDefault();
    setPointed({ x: event.clientX, y: event.clientY, file, by });
  };
  const pointedMenu = pointed && (
    <AtPointer key={`${pointed.x},${pointed.y}`} at={pointed} label={pointed.file.title || pointed.file.name} className="m-file-menu" onClose={close}>
      <MenuParts t={t} menu="given" rows={{
        share: me && item("shareFileButton", () => share(pointed.file, pointed.by)),
        "copy-link": item("copyLink", () => broadcast({ type: "copy_file_link", file: pointed.file.id })),
        "copy-image": copied(pointed.file),
        download: item("download", () => Object.assign(document.createElement("a"), { href: pointed.file.download, download: pointed.file.name }).click()),
        details: item("fileDetailsView", () => openFileDetails(pointed.file, pointed.by?.sender ?? "", pointed.by?.at, pointed.by?.back)),
        edit: pointed.file.user === me && PICTURES.has(pointed.file.mimetype) && item("imageDetails", () => setDescribing(pointed.file)),
        save: me && item(isFileSaved(pointed.file.id) ? "removeFromSaved" : "huddlesSaveLater", () => saveFile(t, pointed.file.id, sayDone)),
        "add-to-section": me && sections(pointed.file),
        "external-link": outside(pointed.file),
        delete: pointed.file.user === me && item(pointed.file.clip ? "deleteClip" : "deleteFile", () => setDeleting(pointed.file), undefined, true),
      }} />
    </AtPointer>
  );
  const foot = (file: ShownFile, by?: SentBy) => <span className="m-file-tools">{first(file)}{more(file, false, by)}</span>;
  const row = (file: ShownFile, by?: SentBy) => (
    <span className="m-file-line-tools">
      <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
      <FileStar t={t} file={file.id} name={file.title || file.name} />
      {more(file, false, by)}
    </span>
  );
  const kept: FileTools["kept"] = (file, by, ends) => <span className="m-file-line-tools">{first(file)}{more(file, false, by, ends)}</span>;
  const tools = (file: ShownFile, by?: SentBy, corner?: () => void) => (
    <span className="m-file-tools" data-file={file.id}>
      {inOrder(FILE_TOOLS, {
        share: me && file.url && <button type="button" className="m-icon-button" aria-label={t("shareFile")} title={t("shareFile")} onClick={() => share(file, by)}><I.Forward size={16} /></button>,
        download: downloads(file),
        details: <button type="button" className="m-icon-button" aria-label={t("fileDetailsView")} title={t("fileDetailsView")} onClick={() => openFileDetails(file, by?.sender ?? "", by?.at, by?.back)}><I.Info size={16} /></button>,
        edit: writes(file),
      })}
      {more(file, false, by, undefined, corner)}
    </span>
  );
  const windows = (
    <>
      {pointedMenu}
      {still.window}
      {deleting && (
        <Confirm
          t={t}
          title={t(deleting.clip ? "deleteClipConfirm" : "deleteFileConfirm")}
          help={t("deleteFileHelp")}
          yes={t("delete")}
          danger
          onClose={() => setDeleting(null)}
          onYes={() => {
            const file = deleting;
            setDeleting(null);
            void act("files.delete", { file: file.id });
          }}
        >
          <AskCard t={t} language={document.documentElement.lang} name={deleting.title || deleting.name} owner={deleting.user} created={deleting.created} me={me}
            names={{ [me]: users[me] ? shownName(users[me]) : "" }} mark={<FileFace file={deleting} />} />
        </Confirm>
      )}
      {linking && (
        <ExternalLink
          t={t}
          me={me}
          file={{ id: linking.id, user: linking.user, link: linkOf(linking) }}
          onLink={(link) => setLinks((now) => ({ ...now, [linking.id]: link }))}
          onClose={() => setLinking(null)}
        />
      )}
      {describing && (
        <FileDetails t={t} picture={describing.url} name={describing.title} alt={describing.alt} onClose={() => setDescribing(null)}
          onDone={(details) => {
            setDescribing(null);
            void act("files.edit", { file: describing.id, title: details.name, alt_txt: details.alt });
          }} />
      )}
      {writing && <WordsEdit t={t} file={writing} onClose={() => setWriting(null)} />}
      {naming && (
        <FileNameDetails t={t} name={naming.title || naming.name} onClose={() => setNaming(null)}
          onDone={(name) => (setNaming(null), void act("files.edit", { file: naming.id, title: name }))} />
      )}
      {newFolder.window}
    </>
  );
  return { tools, foot, line: row, kept, asked, menu: (file, by) => more(file, true, by), media, over, describe: setDescribing, remove: setDeleting, windows };
}
