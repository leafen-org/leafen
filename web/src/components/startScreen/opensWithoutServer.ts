import { useEffect, useState } from "react";
import { readBuildKept } from "@/lib/keptBuild";
import { browserRecordCache } from "@/lib/recordCacheBrowserFacade";
import { serverChosenForPage } from "@/lib/serverOrigin";
import { readList } from "../../../../shared-web/src/offlineKept";

/** What of the server's still opens on this device while the server doesn't answer. */
export type OpensWithoutServer = "nothing" | "pages" | "files" | "pagesAndFiles";

/**
 * A page read here before opens from its copy on this device, as long as the
 * pages' own screens are here too: the browser keeps them once a page has been
 * open a while (public/sw.js), and the app's window brings its own.
 */
async function pagesHere(userId: string): Promise<boolean> {
  const { pageIds } = await browserRecordCache.listCachedBlockPageIds(userId, { cursorId: null, limit: 1 });
  return pageIds.length > 0 && (serverChosenForPage() || await readBuildKept());
}

/** The drive's files kept on this device for the person, which the drive and the office open. */
async function filesHere(userId: string): Promise<boolean> {
  const list = await readList();
  return list?.owner === userId && list.files.length > 0;
}

/**
 * What the person can still open here while the server is away: the pages they
 * read on this device, the files the drive keeps for them, both or neither.
 * Everything else waits for the server; the messenger keeps nothing to open
 * without it.
 */
export function useOpensWithoutServer(away: boolean, userId: string): OpensWithoutServer {
  const [opens, setOpens] = useState<OpensWithoutServer>("nothing");
  useEffect(() => {
    if (!away) return undefined;
    let current = true;
    void Promise.all([pagesHere(userId).catch(() => false), filesHere(userId).catch(() => false)]).then(([pages, files]) => {
      if (current) setOpens(pages ? files ? "pagesAndFiles" : "pages" : files ? "files" : "nothing");
    });
    return () => { current = false; };
  }, [away, userId]);
  return opens;
}
