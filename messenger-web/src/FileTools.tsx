// A file's tools, as Slack's wherever a file stands: on hover 다운로드,
// 편집 (its uploader's, a file of words), 공유, 세부정보 and ⋮ — 저장됨에
// 추가, 해야 할 일 추가, 원시 파일 보기 ↗ (a document's: 새 탭에서 열기 ↗),
// 파일 링크 복사; 파일 세부정보 편집 (its uploader's, a picture or a PDF),
// 탭으로 추가 (a document's), 폴더에 추가 › (FileFolders.tsx), 섹션에 추가 ›,
// 외부 링크 생성... (or 보기..., once made — ExternalLink.tsx) where the
// workspace lets files be shared publicly; and, the uploader's own, 파일
// 삭제 (asked first). The tab and the folder are its conversation's, so
// they are offered where it was shared. A file opened large has the same ⋮,
// 스레드 보기 and its details among them, and a right-click on one opens
// Slack's own menu of it at the pointer. The windows stand apart from the
// tools, which show only while the file is under the pointer. One with no
// address of its own — a canvas, a list, one whose bytes are still to come
// — is neither downloaded, read raw, sent on nor given a link outside; a
// canvas and a list are shared from where they open.
import { useState, type MouseEvent, type ReactNode } from "react";

import { act, sayCant, sayDone } from "./act";
import { Confirm } from "./Confirm";
import { copyImage } from "./copyImage";
import { ExternalLink } from "./ExternalLink";
import { FileDetails, FileNameDetails } from "./FileDetails";
import { addFileTab, FileFolderLines, useNewFileFolder } from "./FileFolders";
import { isPdf, openFileDetails, openingOf, PICTURES } from "./fileOpening";
import { FileSectionLines, FileStar } from "./FileSections";
import * as I from "./icons";
import { fileTodo } from "./list/ListHead";
import { isFileSaved, saveFile } from "./SavedFiles";
import { broadcast } from "./liveBus";
import type { ShownFile } from "./MessageFiles";
import { usePublicFiles } from "./quick";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer, Under } from "./Under";
import { WordsEdit } from "./WordsEdit";
import type { Word, Words } from "./words";
import { fileTarget } from "./mrkdwn";

/** Who sent a file and when, as its details and its share window say it;
 * the conversation it was shared in, and what reads its message's thread. */
export type SentBy = { sender: string; at?: Date; channel?: string; onThread?: () => void; back?: () => void };

export type FileTools = {
  /** The row over a file under the pointer. */
  tools: (file: ShownFile, by?: SentBy) => ReactNode;
  /** Those at the foot of its details, which share it themselves. */
  foot: (file: ShownFile, by?: SentBy) => ReactNode;
  /** Those of its line in the Files tab: download, its ☆ and ⋮. */
  line: (file: ShownFile, by?: SentBy) => ReactNode;
  /** Those of its line in a conversation's folder: download, its words
   * edited and ⋮, which ends as the folder says in place of deleting it. */
  kept: (file: ShownFile, by: SentBy, ends: (close: () => void) => ReactNode) => ReactNode;
  /** Its ⋮ alone, under a file opened large. */
  menu: (file: ShownFile, by?: SentBy) => ReactNode;
  /** A video's ⋮ over it in a message, which can also hold it at the corner. */
  media: (file: ShownFile, by: SentBy, corner?: () => void) => ReactNode;
  /** Opens its menu at the pointer (a right-click on it), by the file its tools are of. */
  asked: (event: MouseEvent<HTMLElement>, files: ShownFile[], by?: SentBy) => void;
  /** The window for a picture's name and words. */
  describe: (file: ShownFile) => void;
  /** Deletes one for good, asked first. */
  remove: (file: ShownFile) => void;
  windows: ReactNode;
};

export function useFileTools(t: Words, me: string): FileTools {
  const [menu, setMenu] = useState("");
  const [under, setUnder] = useState<"" | "sections" | "folders" | "opens">("");
  const [naming, setNaming] = useState<ShownFile | null>(null);
  const newFolder = useNewFileFolder(t);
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
  const line = <div className="m-menu-line" role="separator" />;
  const sections = (file: ShownFile) => (
    <SubmenuRow open={under === "sections"} onOpen={() => setUnder("sections")} onClose={() => setUnder("")} row={<><span>{t("addToSection")}</span><I.CaretRight size={14} /></>}>
      <Submenu><FileSectionLines t={t} file={file.id} onDone={close} /></Submenu>
    </SubmenuRow>
  );
  // A document opens in a tab, a new browser tab, and in its view; a file
  // of words or any other is read raw. Its tab and its folder are where it
  // was shared, so only offered there.
  const opensAsPages = (file: ShownFile) => openingOf(file) === "document";
  const top = (file: ShownFile, by?: SentBy) => me && file.url && by?.channel ? by.channel : "";
  const tops = (file: ShownFile, by?: SentBy) => top(file, by) && (
    <>
      {opensAsPages(file) && item("addAsTab", () => void addFileTab(t, file, top(file, by)))}
      <SubmenuRow open={under === "folders"} onOpen={() => setUnder("folders")} onClose={() => setUnder("")} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
        <Submenu><FileFolderLines t={t} file={file} channel={top(file, by)} onDone={close} onNew={() => newFolder.ask(file, top(file, by))} /></Submenu>
      </SubmenuRow>
    </>
  );
  const edits = (file: ShownFile) => file.user === me && (PICTURES.has(file.mimetype) || isPdf(file)) &&
    item("fileDetails", () => (PICTURES.has(file.mimetype) ? setDescribing(file) : setNaming(file)));
  // One file's ⋮ stands under its view and at the foot of its details at once: each opens its own.
  const more = (file: ShownFile, large: boolean, by?: SentBy, ends?: (close: () => void) => ReactNode) => {
    const own = `${large ? "view" : "row"} ${file.id}`;
    return (
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={menu === own}
          onClick={() => (menu === own ? close() : setMenu(own))}>
          {large ? <I.Dots size={20} /> : <I.Kebab size={16} />}
        </button>
        {menu === own && (
          <Under label={t("moreActions")} className="m-file-under" onClose={close}>
              {large && by?.onThread && item("fileViewThread", by.onThread)}
              {me && item(isFileSaved(file.id) ? "removeFromSaved" : "addToSaved", () => saveFile(t, file.id, sayDone), I.Bookmark)}
              {me && item("addTodo", () => fileTodo(t, file.id, sayDone), I.CheckCircle)}
              {large ? item("fileDetailsView", () => openFileDetails(file, by?.sender ?? "", by?.at, by?.back))
                : fileTarget(file.url ?? "") && item(opensAsPages(file) ? "fileOpenNewTab" : "viewRawFile", () => window.open(fileTarget(file.url ?? "")!, "_blank", "noreferrer"), undefined, false, I.OpenInNew)}
              {ends && item("fileDetailsView", () => openFileDetails(file, by?.sender ?? "", by?.at, by?.back))}
              {large && line}
              {item("copyFileLink", () => broadcast({ type: "copy_file_link", file: file.id }))}
              {me && line}
              {edits(file)}
              {tops(file, by)}
              {me && sections(file)}
              {file.url && (publicFiles || linkOf(file)) && me && item(linkOf(file) ? "viewExternalLink" : "createExternalLink", () => setLinking(file))}
              {(ends || file.user === me) && line}
              {ends ? ends(close) : file.user === me && item(file.clip ? "deleteClip" : "deleteFile", () => setDeleting(file), undefined, true)}
          </Under>
        )}
      </span>
    );
  };
  // A video's own ⋮, as Slack's over one in a message: 다운로드 · 파일 공유... ·
  // 링크 복사 | 다음에서 열기 › (스레드에서 · 새 창에서 · 모서리에 고정) · 세부정보
  // 보기 | 폴더에 추가 › · 섹션에 추가 › | 파일 삭제.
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
              {file.download && item("download", () => Object.assign(document.createElement("a"), { href: file.download, download: file.name }).click())}
              {me && file.url && item("shareFileButton", () => share(file, by))}
              {item("copyLink", () => broadcast({ type: "copy_file_link", file: file.id }))}
              {line}
              <SubmenuRow open={under === "opens"} onOpen={() => setUnder("opens")} onClose={() => setUnder("")} row={<><span>{t("mediaOpenIn")}</span><I.CaretRight size={14} /></>}>
                <Submenu>
                  {by.onThread && item("mediaOpenInThread", by.onThread)}
                  {fileTarget(file.url ?? "") && item("openInNewWindow", () => window.open(fileTarget(file.url ?? "")!, "_blank", "noreferrer"))}
                  {corner && item("pinToCorner", corner)}
                </Submenu>
              </SubmenuRow>
              {item("fileDetailsView", () => openFileDetails(file, by.sender, by.at, by.back))}
              {me && line}
              {tops(file, by)}
              {me && sections(file)}
              {file.user === me && line}
              {file.user === me && item(file.clip ? "deleteClip" : "deleteFile", () => setDeleting(file), undefined, true)}
          </Under>
        )}
      </span>
    );
  };
  const first = (file: ShownFile) => (
    <>
      {file.download && <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>}
      {file.url && file.user === me && file.editable && <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={() => setWriting(file)}><I.Edit size={16} /></button>}
    </>
  );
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
      {item("download", () => Object.assign(document.createElement("a"), { href: pointed.file.download, download: pointed.file.name }).click())}
      {line}
      {me && item("shareFileButton", () => share(pointed.file, pointed.by))}
      {item("copyLink", () => broadcast({ type: "copy_file_link", file: pointed.file.id }))}
      {PICTURES.has(pointed.file.mimetype) && item("copyImage", () => void copyImage(pointed.file.url!).then((went) => (went ? sayDone(t("imageCopied")) : sayCant(t("imageNotCopied")))))}
      {me && item(isFileSaved(pointed.file.id) ? "removeFromSaved" : "huddlesSaveLater", () => saveFile(t, pointed.file.id, sayDone))}
      {line}
      {pointed.file.user === me && PICTURES.has(pointed.file.mimetype) && item("imageDetails", () => setDescribing(pointed.file))}
      {item("fileDetailsView", () => openFileDetails(pointed.file, pointed.by?.sender ?? "", pointed.by?.at, pointed.by?.back))}
      {(publicFiles || linkOf(pointed.file)) && me && item(linkOf(pointed.file) ? "viewExternalLink" : "createExternalLink", () => setLinking(pointed.file))}
      {me && line}
      {me && sections(pointed.file)}
      {pointed.file.user === me && line}
      {pointed.file.user === me && item(pointed.file.clip ? "deleteClip" : "deleteFile", () => setDeleting(pointed.file), undefined, true)}
    </AtPointer>
  );
  const foot = (file: ShownFile, by?: SentBy) => <span className="m-file-tools">{first(file)}{more(file, false, by)}</span>;
  const row = (file: ShownFile, by?: SentBy) => (
    <span className="m-file-line-tools">
      <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
      <FileStar t={t} file={file.id} />
      {more(file, false, by)}
    </span>
  );
  const kept: FileTools["kept"] = (file, by, ends) => <span className="m-file-line-tools">{first(file)}{more(file, false, by, ends)}</span>;
  const tools = (file: ShownFile, by?: SentBy) => (
    <span className="m-file-tools" data-file={file.id}>
      {first(file)}
      {me && file.url && <button type="button" className="m-icon-button" aria-label={t("shareFile")} title={t("shareFile")} onClick={() => share(file, by)}><I.Forward size={16} /></button>}
      <button type="button" className="m-icon-button" aria-label={t("fileDetailsView")} title={t("fileDetailsView")} onClick={() => openFileDetails(file, by?.sender ?? "", by?.at, by?.back)}><I.Info size={16} /></button>
      {more(file, false, by)}
    </span>
  );
  const windows = (
    <>
      {pointedMenu}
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
        />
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
  return { tools, foot, line: row, kept, asked, menu: (file, by) => more(file, true, by), media, describe: setDescribing, remove: setDeleting, windows };
}
