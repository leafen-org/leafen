// The Files tab's "삭제됨", as Slack's: the reader's canvases and lists
// deleted in the last day, the last deleted first — each its trash mark,
// its name and how long ago it went —, and beside each ↶, which puts it
// back where it was shared and given (files_restore.go on the server).
import { acted } from "./act";
import { callMethod, list } from "./api";
import { EmojiWords } from "./EmojiFace";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { ReadEnd } from "./ReadEnd";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Gone = { id: string; title: string; mode: string; date_deleted: number };

/** How long ago a time was, as Slack's lists say it ("6시간 전"). */
export function agoWords(language: string, at: number): string {
  const seconds = Math.max(0, Date.now() / 1000 - at);
  const words = new Intl.RelativeTimeFormat(language, { numeric: "always" });
  if (seconds < 3600) return words.format(-Math.max(1, Math.floor(seconds / 60)), "minute");
  if (seconds < 86400) return words.format(-Math.floor(seconds / 3600), "hour");
  return words.format(-Math.floor(seconds / 86400), "day");
}

export function DeletedFiles({ t, language }: { t: Words; language: string }) {
  const read = useRead<Gone>("deleted files", async () => {
    const answer = await callMethod("files.listDeleted");
    const items = list<Gone>(answer, "files");
    return items ? { items, next: "" } : { why: answer.ok ? "network" : answer.error };
  });
  useLive((event) => {
    if (event.type === "file_deleted" || event.type === "file_change") read.reload();
  });
  const restore = async (one: Gone) => {
    if ((await acted("files.restore", { file: one.id })).ok) read.reload();
  };
  return (
    <div className="m-deleted-files">
      {read.items.length > 0 && (
        <div className="m-deleted-list" role="list">
          {read.items.map((one) => (
            <div key={one.id} role="listitem" className="m-deleted-line">
              <span className="m-deleted-mark"><I.Trash size={18} /></span>
              <span className="m-attached-words">
                <strong><EmojiWords text={one.title || t(one.mode === "list" ? "untitledList" : "untitled")} /></strong>
                <small>{t("deletedAgo", { when: agoWords(language, one.date_deleted) })}</small>
              </span>
              <button type="button" className="m-icon-button" aria-label={t(one.mode === "list" ? "restoreList" : "restoreCanvas")} title={t(one.mode === "list" ? "restoreList" : "restoreCanvas")}
                onClick={() => void restore(one)}>
                <I.Undo size={18} />
              </button>
            </div>
          ))}
        </div>
      )}
      <ReadEnd t={t} read={read} words={t("deletedFailed")} />
      {read.known && !read.why && read.items.length === 0 && <p className="m-empty">{t("deletedNone")}</p>}
    </div>
  );
}
