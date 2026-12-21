// The folders at a conversation's top and the links and files in them, as
// Slack's, read as they are shown and again as anyone changes them.
import { callMethod, list } from "./api";
import type { Bookmark, BookmarkFolder } from "./bookmarksWire.generated";
import { GIVEN_KINDS } from "./fileKinds";
import { useLive } from "./liveBus";
import { filesOf } from "./MessageFiles";
import { linkTarget } from "./mrkdwn";
import type { Filed } from "./readFiles";
import { useRead } from "./useRead";
import type { Words } from "./words";

// link is "" for an address no link may open (linkTarget): another
// organization's server answers for a channel it keeps.
export type KeptLink = Pick<Bookmark, "id" | "title" | "emoji" | "parent_id"> & { link: string; file?: Filed };
export type Folder = Pick<BookmarkFolder, "id" | "title"> & { bookmarks: KeptLink[] };

/** A folder's name; the one the first link made has none of its own. */
export const folderNamed = (t: Words, title: string) => title || t("folderFirst");

/** The address a link's line says: its host, without the www. */
export function hostOf(link: string): string {
  try {
    return new URL(link).host.replace(/^www\./, "");
  } catch {
    return link;
  }
}

type RawFile = { id: string; created?: number; mimetype?: string; url_private?: string };

/** A folder's file as the screens take one. In a channel another server
 * keeps it comes with no address: this server's own is asked by its ID. */
async function fileFrom(raw: RawFile): Promise<Filed | undefined> {
  let known = raw;
  if (!raw.url_private && !GIVEN_KINDS[raw.mimetype ?? ""]) {
    const own = await callMethod("files.info", { file: raw.id });
    if (own.ok) known = own.file as RawFile;
  }
  const file = filesOf([known])?.[0];
  return file && { ...file, created: known.created ?? raw.created ?? 0 };
}

export function useFolders(channel: string) {
  const read = useRead<Folder>(`folders ${channel}`, async () => {
    const answer = await callMethod("bookmarks.folders.list", { channel_id: channel });
    const items = list(answer, "folders");
    if (!items) return { why: answer.ok ? "network" : answer.error };
    const opened = async (one: Bookmark): Promise<KeptLink> => ({ ...one, link: linkTarget(one.link) ?? "", file: one.file && (await fileFrom(one.file as unknown as RawFile)) });
    return { items: await Promise.all(items.map(async (folder) => ({ ...folder, bookmarks: await Promise.all(folder.bookmarks.map(opened)) }))), next: "" };
  });
  useLive((event) => {
    const here = event.channel === channel && (event.type === "bookmarks_changed" || event.type === "conversation_tabs_changed");
    // A file deleted is gone from its folder too, which says only that it was deleted.
    const held = event.type === "file_deleted" && read.items.some((folder) => folder.bookmarks.some((one) => one.file?.id === event.file_id));
    if (here || held) read.reload();
  });
  return read;
}
