// The drive's comments on the open file, beside the editor: kept outside
// the file, so anyone who may comment does — reading it while someone else
// edits it too. Each comment has its replies; a reply resolves it or opens
// it again; an author edits nothing here but deletes their own.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useCallback, useEffect, useRef, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { giveWordsBack } from "@leafen/shared-web/wordsBack";
import { useDraft } from "./drafts";
import { entered } from "./entered";
import { spokenBundle, t } from "./i18n";
import { refusalOf, saidOf } from "./refusals";
import type { CommentBody, Comment as CommentRecord, CommentList, Reply as ReplyRecord } from "./commentsWire.generated";
import type { DriveUser } from "./filesWire.generated";

// The drive's comments and replies (contracts/drive-comments-wire.json), with the fields asked for of them.
type Person = Pick<DriveUser, "displayName" | "me">;
type Reply = Pick<ReplyRecord, "id" | "content" | "action" | "createdTime"> & { author: Person };
type Comment = Pick<CommentRecord, "id" | "content" | "resolved" | "createdTime"> & { author: Person; replies: Reply[] };
type Comments = Partial<Omit<CommentList, "comments">> & { comments: Comment[] };

const fields = "comments(id,content,resolved,createdTime,author(displayName,me),replies(id,content,action,createdTime,author(displayName,me)))";

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetchSignedIn(path, { ...init, headers: init.body ? { "Content-Type": "application/json" } : undefined });
  if (!response.ok) throw await refusalOf(response);
  return (response.status === 204 ? undefined : await response.json()) as T;
}

/** `mayComment` false: the comments read only to one who may only view — no box, no reply, no resolving. */
export function CommentsPanel({ fileId, mayComment = true, onClose }: { fileId: string; mayComment?: boolean; onClose: () => void }) {
  const base = `/drive/v3/files/${encodeURIComponent(fileId)}/comments`;
  const [comments, setComments] = useState<Comment[] | null>(null);
  const [draft, setDraft] = useState("");
  const [replies, setReplies] = useState<Record<string, string>>({});
  const [showResolved, setShowResolved] = useState(false);
  const [failed, setFailed] = useState("");
  const load = useCallback(() => {
    call<Comments>(`${base}?fields=${encodeURIComponent(fields)}`).then((list) => setComments(list.comments), (error: unknown) => setFailed(saidOf(error)));
  }, [base]);
  useEffect(load, [load]);
  useDraft([draft, ...Object.values(replies)].some((words) => words.trim()));
  const act = (work: Promise<unknown>) => work.then(load, (error: unknown) => setFailed(saidOf(error)));
  // A comment's resolving isn't sent again by a second press before the drive has answered. Words leave their box as
  // they go, so what is typed straight after is the next comment's or reply's; words that didn't go come back to it.
  const sending = useRef(new Set<string>());
  const send = (what: string, work: () => Promise<unknown>) => {
    if (sending.current.has(what)) return false;
    sending.current.add(what);
    void act(work().finally(() => sending.current.delete(what)));
    return true;
  };
  const add = () => {
    const content = draft.trim();
    if (!content) return;
    setDraft("");
    void act(call(`${base}?fields=id`, { method: "POST", body: JSON.stringify({ content } satisfies CommentBody) }).catch((error: unknown) => {
      giveWordsBack(content, setDraft);
      throw error;
    }));
  };
  const reply = (comment: Comment, action?: "resolve" | "reopen") => {
    const content = (replies[comment.id] ?? "").trim();
    if (!content && !action) return;
    const answer = () => call(`${base}/${comment.id}/replies?fields=id`, { method: "POST", body: JSON.stringify({ content, ...(action ? { action } : {}) } satisfies CommentBody) })
      .catch((error: unknown) => {
        if (content) giveWordsBack(content, (change) => setReplies((now) => ({ ...now, [comment.id]: change(now[comment.id] ?? "") })), " ");
        throw error;
      });
    if (send(comment.id, answer) && content) setReplies((now) => ({ ...now, [comment.id]: "" }));
  };
  const shown = (comments ?? []).filter((comment) => showResolved || !comment.resolved);
  const when = (iso: string) => new Date(iso).toLocaleString(spokenBundle() || "en", { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
  return (
    <aside className="comments" aria-label={t("comments.title")}>
      <div className="comments-head">
        <h2>{t("comments.title")}</h2>
        <span className="head-gap" />
        <label className="comments-resolved">
          <input type="checkbox" checked={showResolved} onChange={(event) => setShowResolved(event.target.checked)} />
          {t("comments.showResolved")}
        </label>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <p className="muted small">{t("comments.note")}</p>
      {mayComment && (
        <div className="comments-new">
          <textarea value={draft} onChange={(event) => setDraft(event.target.value)} placeholder={t("comments.placeholder")} aria-label={t("comments.placeholder")} rows={3} />
          <button className="pill primary" disabled={!draft.trim()} onClick={add}>{t("comments.add")}</button>
        </div>
      )}
      {failed && <p role="alert">{failed}</p>}
      {comments && shown.length === 0 && <p className="muted">{t("comments.none")}</p>}
      {shown.map((comment) => (
        <article key={comment.id} className={`comment${comment.resolved ? " resolved" : ""}`}>
          <header>
            <span className="comment-who">
              <strong>{comment.author.displayName}</strong>
              <span className="muted small">{when(comment.createdTime)}</span>
            </span>
            {mayComment && (
              <button className="text-button" onClick={() => reply(comment, comment.resolved ? "reopen" : "resolve")}>
                {comment.resolved ? t("comments.reopen") : t("comments.resolve")}
              </button>
            )}
            {comment.author.me && (
              <button className="text-button" onClick={() => void act(call(`${base}/${comment.id}`, { method: "DELETE" }))}>{t("comments.delete")}</button>
            )}
          </header>
          <p className="comment-text" data-own-words>{comment.content}</p>
          {comment.replies.map((answer) => (
            <div key={answer.id} className="comment-reply">
              {answer.action === "resolve" || answer.action === "reopen"
                ? sentencePlaces({ who: <strong>{answer.author.displayName}</strong> }, (at) => t(answer.action === "resolve" ? "comments.resolvedBy" : "comments.reopenedBy", at),
                  (said) => <span className="muted small">{said}</span>)
                : <strong>{answer.author.displayName}</strong>}
              {answer.content && <p className="comment-text" data-own-words>{answer.content}</p>}
            </div>
          ))}
          {mayComment && (
            <div className="comment-answer">
              <input value={replies[comment.id] ?? ""} onChange={(event) => setReplies({ ...replies, [comment.id]: event.target.value })}
                onKeyDown={(event) => entered(event) && reply(comment)} placeholder={t("comments.reply")} aria-label={t("comments.reply")} />
            </div>
          )}
        </article>
      ))}
    </aside>
  );
}
