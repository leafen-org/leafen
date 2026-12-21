// A file put at its conversation's top from its ⋮, as Slack's: "탭으로 추가"
// — it stands there as a tab of its own — and "폴더에 추가 ›" — into one of
// the conversation's folders, or a new one named first (or "사용 가능한 폴더
// 없음" above "새 폴더" where there are none). Each says where it went.
import { useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { acted, sayDone } from "./act";
import { FolderNameWindow } from "./FolderWindows";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { folderNamed, useFolders, type Folder } from "./useFolders";
import type { Words } from "./words";

/** Puts a file at a conversation's top as a tab of its own, and says so. */
export async function addFileTab(t: Words, file: ShownFile, channel: string) {
  const answer = await acted("conversations.tabs.add", { channel, file_id: file.id });
  if (answer.ok) sayDone(t("fileTabAdded", { name: fileNameInLine(file.title || file.name) }));
}

/** Puts a file in a folder, and says so. */
async function intoFolder(t: Words, file: ShownFile, channel: string, folder: Pick<Folder, "id" | "title">) {
  const answer = await acted("bookmarks.add", { channel_id: channel, type: "file", title: file.title || file.name, entity_id: file.id, parent_id: folder.id });
  if (answer.ok) sayDone(t("fileFolderAdded", { name: fileNameInLine(file.title || file.name), folder: folderNamed(t, folder.title) }));
}

/** The lines of "폴더에 추가 ›": the conversation's folders, then "새 폴더". */
export function FileFolderLines(o: { t: Words; file: ShownFile; channel: string; onDone: () => void; onNew: () => void }) {
  const { t } = o;
  const folders = useFolders(o.channel);
  return (
    <>
      {folders.known && folders.items.length === 0 && <div className="m-menu-group">{t("folderNone")}</div>}
      {folders.items.map((folder) => (
        <button key={folder.id} type="button" role="menuitem" onClick={() => (o.onDone(), void intoFolder(t, o.file, o.channel, folder))}>
          <I.Folder size={16} /><span>{folderNamed(t, folder.title)}</span>
        </button>
      ))}
      <div className="m-menu-line" role="separator" />
      <button type="button" role="menuitem" onClick={() => (o.onDone(), o.onNew())}><I.Plus size={16} /><span>{t("folderNew")}</span></button>
    </>
  );
}

/** "폴더 만들기" for a file, which goes in the folder made. */
export function useNewFileFolder(t: Words) {
  const [asked, setAsked] = useState<{ file: ShownFile; channel: string } | null>(null);
  const window = asked && (
    <FolderNameWindow t={t} channel={asked.channel} onClose={() => setAsked(null)}
      onMade={(folder) => void intoFolder(t, asked.file, asked.channel, folder)} />
  );
  return { ask: (file: ShownFile, channel: string) => setAsked({ file, channel }), window };
}
