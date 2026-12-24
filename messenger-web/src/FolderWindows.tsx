// The windows of the folders at a conversation's top: "링크 추가" — the
// address, then a name with an emoji before it, and, not from within a folder,
// which one it goes in: chosen where there are some, else the one this first
// link makes, whose name may be given — and "링크 편집"; "폴더 만들기" and
// "폴더 이름 변경"; and what asks before a link or a file goes, or a folder
// with something in it (an empty one goes unasked).
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState, type ReactNode } from "react";

import { acted } from "./act";
import { ClearableInput } from "./ClearableInput";
import { Confirm, Over } from "./Confirm";
import { EmojiFace } from "./EmojiFace";
import { EmojiPicker } from "./EmojiPicker";
import * as I from "./icons";
import { linkTarget } from "./mrkdwn";
import { SelectField } from "./SelectField";
import { Under } from "./Under";
import { folderNamed, type Folder, type KeptLink } from "./useFolders";
import type { Words } from "./words";
import "./folderWindows.css";

/** An address as it is kept, "" for one no link may open: one written without
 * its scheme is a web page's ("example.com:8080" names a port, not a scheme). */
export function addressOf(typed: string): string {
  const words = typed.trim();
  const whole = linkTarget(/^[a-z][a-z0-9+.-]*:(?!\d)/i.test(words) ? words : `https://${words}`);
  if (!whole) return "";
  try {
    const url = new URL(whole);
    return url.protocol === "mailto:" || url.host.includes(".") || url.host.startsWith("localhost") ? whole : "";
  } catch {
    return "";
  }
}

/** The frame of these windows, and of a tab's name (TabNameWindow.tsx): a form of fields, its change at its end. */
export function FolderWindow(o: { t: Words; title: string; yes: string; ready: boolean; onClose: () => void; onSave: () => Promise<boolean>; children: ReactNode }) {
  const { t } = o;
  const [going, setGoing] = useState(false);
  return (
    <Over onClose={o.onClose}>
      <form className="m-modal m-folder-window" role="dialog" aria-label={o.title} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          if (!o.ready || going) return;
          setGoing(true);
          void o.onSave().then((went) => (setGoing(false), went && o.onClose()));
        }}>
        <div className="m-dialog-head">
          <h2>{o.title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        {o.children}
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={o.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!o.ready || going}>{o.yes}</button>
        </div>
      </form>
    </Over>
  );
}

/** "링크 추가" into a folder, or one of `folders` when none is named, or "링크 편집" of one there. */
export function LinkWindow(o: { t: Words; channel: string; folder?: Folder; folders?: Folder[]; link?: KeptLink; onClose: () => void; onAdded?: (folder: string) => void }) {
  const { t, link } = o;
  const [address, setAddress] = useState(link?.link ?? "");
  const [name, setName] = useState(link?.title ?? "");
  const [emoji, setEmoji] = useState(link?.emoji ?? "");
  const [picking, setPicking] = useState(false);
  // The name of the folder the first link makes, once its maker gives one.
  const [folderName, setFolderName] = useState<string | null>(null);
  const kept = addressOf(address);
  const choices = o.folder || link ? [] : (o.folders ?? []);
  // One alone is where it goes.
  const [into, setInto] = useState(o.folder?.id ?? (choices.length === 1 ? choices[0]!.id : ""));
  const save = async () => {
    const said = { channel_id: o.channel, title: name.trim() || kept, link: kept, emoji };
    if (link) return (await acted("bookmarks.edit", { ...said, bookmark_id: link.id })).ok;
    let parent = into;
    if (!parent && folderName?.trim()) {
      const made = await acted("bookmarks.folders.add", { channel_id: o.channel, title: folderName.trim() });
      if (!made.ok) return false;
      parent = made.folder.id;
    }
    const added = await acted("bookmarks.add", { ...said, type: "link", ...(parent ? { parent_id: parent } : {}) });
    if (added.ok) o.onAdded?.(added.bookmark.parent_id);
    return added.ok;
  };
  return (
    <FolderWindow t={t} title={t(link ? "folderLinkEdit" : "folderLinkAdd")} yes={t(link ? "save" : "add")} ready={Boolean(kept) && (choices.length === 0 || Boolean(into))} onClose={o.onClose} onSave={save}>
      <label className="m-profile-field">
        <span className="m-field-label">{t("folderLinkAddress")}</span>
        <input autoFocus value={address} placeholder="https://docs.acme.com" onChange={(event) => setAddress(event.target.value)} />
      </label>
      {kept && (
        <div className="m-link-named">
          <label className="m-field-label" htmlFor="m-link-name">{t("folderLinkName")}</label>
          <div className="m-name-field m-link-name">
            <span className="m-menu-holder">
              <button type="button" className="m-icon-button" aria-label={t("emoji")} aria-expanded={picking} onClick={() => setPicking(!picking)}>
                {emoji ? <EmojiFace name={emoji.replace(/^:|:$/g, "")} /> : <I.LinkIcon size={16} />}
                <I.Caret size={12} />
              </button>
              {picking && (
                <Under plain label={t("emoji")} onClose={() => setPicking(false)}>
                  <EmojiPicker t={t} onClose={() => setPicking(false)} onPick={(picked) => (setPicking(false), setEmoji(`:${picked}:`))} />
                </Under>
              )}
            </span>
            <input id="m-link-name" value={name} maxLength={80} placeholder={t("folderNameHint")} onChange={(event) => setName(event.target.value)} />
          </div>
        </div>
      )}
      {kept && choices.length > 0 && (
        <div className="m-link-named">
          <span className="m-field-label">{t("tabFolder")}</span>
          <SelectField label={t("tabFolder")} value={into} placeholder={t("folderPick")} options={choices.map((one) => ({ value: one.id, label: folderNamed(t, one.title) }))} onChange={setInto} />
        </div>
      )}
      {kept && !link && !o.folder && choices.length === 0 && (folderName === null ? (
        <div className="m-pref-alert" role="note">
          <I.Info size={20} />
          <p>{t("folderLinkGoesIn", { folder: folderNamed(t, "") })}{" "}
            <button type="button" className="m-pref-alert-link" onClick={() => setFolderName(folderNamed(t, ""))}>{t("folderNameEdit")}</button>
          </p>
        </div>
      ) : (
        <label className="m-profile-field">
          <span className="m-field-label">{t("folderName")}</span>
          <input autoFocus value={folderName} maxLength={80} placeholder={t("folderNameHint")} onChange={(event) => setFolderName(event.target.value)} />
        </label>
      ))}
    </FolderWindow>
  );
}

/** "폴더 만들기" — a link put in it, when one is being moved, or what onMade puts there —, or "폴더 이름 변경" of one there. */
export function FolderNameWindow(o: { t: Words; channel: string; folder?: Pick<Folder, "id" | "title">; moving?: KeptLink; onMade?: (folder: Folder) => void; onClose: () => void }) {
  const { t, folder } = o;
  const [name, setName] = useState(folder ? folderNamed(t, folder.title) : "");
  const save = async () => {
    if (folder) return (await acted("bookmarks.folders.rename", { channel_id: o.channel, folder_id: folder.id, title: name.trim() })).ok;
    const made = await acted("bookmarks.folders.add", { channel_id: o.channel, title: name.trim() });
    if (made.ok && o.moving) await acted("bookmarks.move", { channel_id: o.channel, bookmark_id: o.moving.id, parent_id: made.folder.id });
    // A folder made is empty.
    if (made.ok) o.onMade?.({ id: made.folder.id, title: made.folder.title, bookmarks: [] });
    return made.ok;
  };
  return (
    <FolderWindow t={t} title={t(folder ? "folderRename" : "folderMake")} yes={t(folder ? "save" : "folderCreate")} ready={Boolean(name.trim())} onClose={o.onClose} onSave={save}>
      <label className="m-field-label" htmlFor="m-folder-name">{t("folderName")}</label>
      <ClearableInput t={t} id="m-folder-name" value={name} placeholder={t("folderNameHint")} onChange={setName} />
    </FolderWindow>
  );
}

/** Takes a folder away, and says whether it went. */
export const removeFolder = (channel: string, folder: string) =>
  acted("bookmarks.folders.remove", { channel_id: channel, folder_id: folder }).then((answer) => answer.ok);

/** Asks before a link, or a file, goes from its folder. */
export function LinkRemove(o: { t: Words; channel: string; folder: Folder; link: KeptLink; onClose: () => void }) {
  const { t } = o;
  const file = o.link.file;
  return (
    <Confirm t={t} danger title={t(file ? "folderFileRemove" : "folderLinkRemove")} yes={t(file ? "remove" : "delete")} onClose={o.onClose}
      onYes={() => (o.onClose(), void acted("bookmarks.remove", { channel_id: o.channel, bookmark_id: o.link.id }))}>
      <p>{sentencePlaces({
        folder: <strong>{folderNamed(t, o.folder.title)}</strong>,
        link: <strong>{file ? fileNameInLine(file.title || file.name) : o.link.title}</strong>,
      }, (at) => t(file ? "folderFileRemoveAsk" : "folderLinkRemoveAsk", at))}</p>
    </Confirm>
  );
}

/** Asks before a folder goes with the links in it, saying how many. */
export function FolderRemove(o: { t: Words; channel: string; where: string; folder: Folder; onClose: () => void; onGone: () => void }) {
  const { t } = o;
  const count = o.folder.bookmarks.length;
  return (
    <Confirm t={t} danger title={t("folderRemoveAsk", { count })} yes={t("delete")} onClose={o.onClose}
      onYes={() => (o.onClose(), void removeFolder(o.channel, o.folder.id).then((went) => went && o.onGone()))}>
      <p>{sentencePlaces({ where: <strong>{o.where}</strong>, folder: <strong>{folderNamed(t, o.folder.title)}</strong> }, (at) => t("folderRemoveHelp", at))}</p>
    </Confirm>
  );
}
