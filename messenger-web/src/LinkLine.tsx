// A link's line among a conversation's files and links: its title over where
// it is, or, with no title known, where it is over its path; pointed at, it
// says a press opens it, and at its end its ⓘ shows where it was shared
// (LinkDetails.tsx) and its ⋮ copies it or puts it in one of the conversation's
// folders.
import { copyText } from "@leafen/shared-web/copyText";
import { useState } from "react";

import { acted, sayDone } from "./act";
import type { ConversationLink } from "./conversationsWire.generated";
import { FolderNameWindow } from "./FolderWindows";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { linkTarget } from "./mrkdwn";
import { Submenu, SubmenuRow } from "./Submenu";
import { Under } from "./Under";
import { folderNamed, hostOf, useFolders, type Folder } from "./useFolders";
import type { Words } from "./words";

/** What stands on its two lines. */
export function linesOf(link: ConversationLink): [string, string] {
  const host = hostOf(link.url);
  if (link.title && link.title !== link.url) return [link.title, host];
  try {
    const { pathname, search, hash } = new URL(link.url);
    const rest = `${pathname}${search}${hash}`;
    return [host || link.url, rest === "/" ? "" : rest];
  } catch {
    return [link.url, ""];
  }
}

/** The lines of "폴더에 추가 ›": the conversation's folders, then "새 폴더". */
function LinkFolders({ t, channel, onPick, onNew }: { t: Words; channel: string; onPick: (folder: Folder) => void; onNew: () => void }) {
  const folders = useFolders(channel);
  return (
    <Submenu>
      {folders.known && folders.items.length === 0 && <div className="m-menu-group">{t("folderNone")}</div>}
      {folders.items.map((folder) => (
        <button key={folder.id} type="button" role="menuitem" onClick={() => onPick(folder)}><I.Folder size={16} /><span>{folderNamed(t, folder.title)}</span></button>
      ))}
      <div className="m-menu-line" role="separator" />
      <button type="button" role="menuitem" onClick={onNew}><I.Plus size={16} /><span>{t("folderNew")}</span></button>
    </Submenu>
  );
}

export function LinkLine({ t, channel, link, changes }: { t: Words; channel: string; link: ConversationLink; changes: boolean }) {
  const [open, setOpen] = useState(false);
  const [under, setUnder] = useState(false);
  const [naming, setNaming] = useState(false);
  const [first, second] = linesOf(link);
  const close = () => (setOpen(false), setUnder(false));
  const into = async (folder: Folder) => {
    close();
    const answer = await acted("bookmarks.add", { channel_id: channel, type: "link", title: first, link: link.url, parent_id: folder.id });
    if (answer.ok) sayDone(t("fileFolderAdded", { name: first, folder: folderNamed(t, folder.title) }));
  };
  const inside = (
    <>
      <span className="m-file-mark m-link-mark"><I.LinkIcon size={20} /></span>
      <span className="m-attached-words">
        <strong>{first}</strong>
        {second && <small className="m-file-kind">{second}</small>}
        {second && <small className="m-file-press">{t("fileOpenNewTab")}</small>}
      </span>
    </>
  );
  // It opens only where a message's would (linkTarget); another stands as its words.
  const target = linkTarget(link.url);
  return (
    <div className="m-files-line m-files-row">
      {target ? <a className="m-files-open" href={target} target="_blank" rel="noreferrer">{inside}</a> : <span className="m-files-open">{inside}</span>}
      <span className="m-file-tools">
        <button type="button" className="m-icon-button" aria-label={t("linkDetailsView")} title={t("linkDetailsView")} onClick={() => broadcast({ type: "open_link", link })}><I.Info size={16} /></button>
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={16} /></button>
          {open && (
            <Under label={t("moreActions")} className="m-file-under" onClose={close}>
              <button type="button" role="menuitem" onClick={() => (close(), void copyText(link.url).then(() => sayDone(t("linkCopied"))))}><span>{t("copyLink")}</span></button>
              {changes && (
                <SubmenuRow open={under} onOpen={() => setUnder(true)} onClose={() => setUnder(false)} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
                  <LinkFolders t={t} channel={channel} onPick={(folder) => void into(folder)} onNew={() => (close(), setNaming(true))} />
                </SubmenuRow>
              )}
            </Under>
          )}
        </span>
      </span>
      {naming && <FolderNameWindow t={t} channel={channel} onClose={() => setNaming(false)} onMade={(folder) => void into(folder)} />}
    </div>
  );
}
