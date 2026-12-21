// A folder's tab at a conversation's top, as Slack's: its name, + for a file
// or a link and ⋮ (rename it, delete it), and what it holds in one box: a
// link with its emoji, its name and where it leads, opened when pressed, its
// own ⋮ to copy, edit, move or delete it; a file (FolderFileLine.tsx), which
// moves the same way and is taken out. Either moves to a folder made for it
// too. An empty one says what it is for.
import { copyText } from "@leafen/shared-web/copyText";
import { useEffect, useRef, useState } from "react";

import { act, sayDone } from "./act";
import { FolderFileLine } from "./FolderFileLine";
import { FolderFilePick } from "./FolderFilePick";
import { EmojiFace } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import { FolderNameWindow, FolderRemove, LinkRemove, LinkWindow, removeFolder } from "./FolderWindows";
import * as I from "./icons";
import { Submenu, SubmenuRow } from "./Submenu";
import { Under } from "./Under";
import { folderNamed, hostOf, useFolders, type KeptLink } from "./useFolders";
import type { Words } from "./words";
import "./folders.css";

export function FolderPane(o: { t: Words; language: string; me: string; names: Record<string, string>; channel: string; where: string; folder: string; changes: boolean; onGone: () => void }) {
  const { t, channel } = o;
  const read = useFolders(channel);
  const folder = read.items.find((one) => one.id === o.folder);
  const [open, setOpen] = useState<"" | "more" | "head" | "middle" | "file" | "add" | "rename" | "remove">("");
  const [menu, setMenu] = useState("");
  const [moving, setMoving] = useState(false);
  const [asked, setAsked] = useState<{ what: "edit" | "move" | "remove"; link: KeptLink } | null>(null);
  // One that was here and that someone deleted: the messages again.
  const was = useRef("");
  useEffect(() => {
    if (folder) was.current = folder.id;
    else if (read.known && !read.why && was.current === o.folder) o.onGone();
  }, [folder, read.known, read.why, o.folder]);
  if (!folder) return <div className="m-files-pane">{read.why && <ReadFailed t={t} why={read.why} words={t("foldersFailed")} onRetry={read.again} />}</div>;
  const shut = () => (setMenu(""), setMoving(false));
  const ask = (what: "edit" | "move" | "remove", link: KeptLink) => (shut(), setAsked({ what, link }));
  const others = read.items.filter((one) => one.id !== folder.id);
  // Where what is moved goes: the conversation's other folders, or a new one.
  const moves = (one: KeptLink, close: () => void) => (
    <SubmenuRow open={moving} onOpen={() => setMoving(true)} onClose={() => setMoving(false)} row={<><span>{t("folderLinkMove")}</span><I.CaretRight size={14} /></>}>
      <Submenu>
        {others.length > 0 && <div className="m-menu-group">{t("folderMoveTo")}</div>}
        {others.map((into) => (
          <button key={into.id} type="button" role="menuitem"
            onClick={() => (close(), shut(), void act("bookmarks.move", { channel_id: channel, bookmark_id: one.id, parent_id: into.id }))}>
            <I.Folder size={16} /><span>{folderNamed(t, into.title)}</span>
          </button>
        ))}
        {others.length > 0 && <div className="m-menu-line" role="separator" />}
        <button type="button" role="menuitem" onClick={() => (close(), ask("move", one))}><I.Plus size={16} /><span>{t("folderNew")}</span></button>
      </Submenu>
    </SubmenuRow>
  );
  // What + adds, asked under whichever + was pressed.
  const adds = (from: "head" | "middle") => (
    <span className="m-menu-holder">
      <button type="button" className="m-green m-folder-add" aria-label={t("add")} title={t("add")} aria-expanded={open === from} onClick={() => setOpen(open === from ? "" : from)}><I.Plus size={18} /></button>
      {open === from && (
        <Under label={t("add")} onClose={() => setOpen("")}>
          <button type="button" role="menuitem" onClick={() => setOpen("file")}><I.Files size={16} /><span>{t("tabFile")}</span></button>
          <button type="button" role="menuitem" onClick={() => setOpen("add")}><I.LinkIcon size={16} /><span>{t("tabLink")}</span></button>
        </Under>
      )}
    </span>
  );
  const remove = () => {
    if (folder.bookmarks.length > 0) return setOpen("remove");
    setOpen("");
    void removeFolder(channel, folder.id).then((went) => went && o.onGone());
  };
  return (
    <div className="m-files-pane m-folder-pane">
      <div className="m-folder-head">
        <h2>{folderNamed(t, folder.title)}</h2>
        {o.changes && (
          <>
            {adds("head")}
            <span className="m-menu-holder">
              <button type="button" className="m-folder-more" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open === "more"} onClick={() => setOpen(open === "more" ? "" : "more")}><I.Kebab size={18} /></button>
              {open === "more" && (
                <Under label={t("moreActions")} onClose={() => setOpen("")}>
                  <button type="button" role="menuitem" onClick={() => setOpen("rename")}><span>{t("folderRename")}</span></button>
                  <div className="m-menu-line" role="separator" />
                  <button type="button" role="menuitem" className="m-danger-item" onClick={remove}><span>{t("folderRemove")}</span></button>
                </Under>
              )}
            </span>
          </>
        )}
      </div>
      {folder.bookmarks.length > 0 && (
        <div className="m-files-list">
          {folder.bookmarks.map((one) => one.file ? (
            <FolderFileLine key={one.id} t={t} language={o.language} me={o.me} names={o.names} file={one.file}
              ends={(close) => o.changes && (
                <>
                  {moves(one, close)}
                  <div className="m-menu-line" role="separator" />
                  <button type="button" role="menuitem" className="m-danger-item" onClick={() => (close(), ask("remove", one))}>
                    <span>{t("folderFileRemove")}</span>
                  </button>
                </>
              )} />
          ) : (
            <div key={one.id} className="m-files-line m-folder-line">
              <a href={one.link || undefined} target="_blank" rel="noreferrer noopener">
                <span className="m-file-mark m-link-mark">{one.emoji ? <EmojiFace name={one.emoji.replace(/^:|:$/g, "")} /> : <I.LinkIcon size={18} />}</span>
                <span className="m-attached-words"><strong>{one.title}</strong>{one.link && <small>{hostOf(one.link)}</small>}</span>
              </a>
              <span className="m-menu-holder">
                <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={menu === one.id} onClick={() => setMenu(menu === one.id ? "" : one.id)}><I.Kebab size={16} /></button>
                {menu === one.id && (
                  <Under label={t("moreActions")} onClose={shut}>
                    {one.link && <button type="button" role="menuitem" onClick={() => (shut(), void copyText(one.link).then(() => sayDone(t("linkCopied"))))}><span>{t("copyLink")}</span></button>}
                    {o.changes && <button type="button" role="menuitem" onClick={() => ask("edit", one)}><span>{t("folderLinkEdit")}</span></button>}
                    {o.changes && (
                      <>
                        <div className="m-menu-line" role="separator" />
                        {moves(one, shut)}
                      </>
                    )}
                    {o.changes && <div className="m-menu-line" role="separator" />}
                    {o.changes && (
                      <button type="button" role="menuitem" className="m-danger-item" onClick={() => ask("remove", one)}>
                        <span>{t("folderLinkRemove")}</span>
                      </button>
                    )}
                  </Under>
                )}
              </span>
            </div>
          ))}
        </div>
      )}
      {folder.bookmarks.length === 0 && (
        <div className="m-folder-empty">
          <I.Folder size={48} />
          <h3>{t("folderEmpty")}</h3>
          <p>{t("folderEmptyHelp", { where: o.where })}</p>
          {o.changes && adds("middle")}
        </div>
      )}
      {open === "file" && <FolderFilePick t={t} names={o.names} channel={channel} folder={folder.id} onClose={() => setOpen("")} />}
      {open === "add" && <LinkWindow t={t} channel={channel} folder={folder} onClose={() => setOpen("")} />}
      {asked?.what === "edit" && <LinkWindow t={t} channel={channel} folder={folder} link={asked.link} onClose={() => setAsked(null)} />}
      {asked?.what === "move" && <FolderNameWindow t={t} channel={channel} moving={asked.link} onClose={() => setAsked(null)} />}
      {asked?.what === "remove" && <LinkRemove t={t} channel={channel} folder={folder} link={asked.link} onClose={() => setAsked(null)} />}
      {open === "rename" && <FolderNameWindow t={t} channel={channel} folder={folder} onClose={() => setOpen("")} />}
      {open === "remove" && <FolderRemove t={t} channel={channel} where={o.where} folder={folder} onClose={() => setOpen("")} onGone={o.onGone} />}
    </div>
  );
}
