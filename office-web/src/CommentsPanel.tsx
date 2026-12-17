// The drive's comments on the open file, beside the editor: kept outside
// the file, so anyone who may comment does — reading it while someone else
// edits it too. Each comment has its replies; a reply resolves it or opens
// it again; an author edits nothing here but deletes their own.
import { useCallback, useEffect, useRef, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { useDraft } from "./drafts";
import { entered } from "./entered";
import { t } from "./i18n";
import { refusalOf, saidOf } from "./refusals";

type Person = { displayName: string; me: boolean };
type Reply = { id: string; content: string; action?: string; author: Person; createdTime: string };
type Comment = { id: string; content: string; resolved: boolean; author: Person; createdTime: string; replies: Reply[] };

const fields = "comments(id,content,resolved,createdTime,author(displayName,me),replies(id,content,action,createdTime,author(displayName,me)))";

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetchSignedIn(path, { ...init, headers: init.body ? { "Content-Type": "application/json" } : undefined });
  if (!response.ok) throw await refusalOf(response);
  return (response.status === 204 ? undefined : await response.json()) as T;
}

/** `mayComment` false: the comments read only, as the original shows them to one who may only view — no box, no reply, no resolving. */
export function CommentsPanel({ fileId, mayComment = true, onClose }: { fileId: string; mayComment?: boolean; onClose: () => void }) {
  const base = `/drive/v3/files/${encodeURIComponent(fileId)}/comments`;
  const [comments, setComments] = useState<Comment[] | null>(null);
  const [draft, setDraft] = useState("");
  const [replies, setReplies] = useState<Record<string, string>>({});
  const [showResolved, setShowResolved] = useState(false);
  const [failed, setFailed] = useState("");
  const load = useCallback(() => {
    call<{ comments: Comment[] }>(`${base}?fields=${encodeURIComponent(fields)}`).then((list) => setComments(list.comments), (error: unknown) => setFailed(saidOf(error)));
  }, [base]);
  useEffect(load, [load]);
  useDraft([draft, ...Object.values(replies)].some((words) => words.trim()));
  const act = (work: Promise<unknown>) => work.then(load, (error: unknown) => setFailed(saidOf(error)));
  // What is being sent isn't sent again by a second press before the drive has answered.
  const sending = useRef(new Set<string>());
  const send = (what: string, work: () => Promise<unknown>) => {
    if (sending.current.has(what)) return;
    sending.current.add(what);
    void act(work().finally(() => sending.current.delete(what)));
  };
  const add = () => {
    if (!draft.trim()) return;
    send("new", () => call(`${base}?fields=id`, { method: "POST", body: JSON.stringify({ content: draft.trim() }) }).then(() => setDraft("")));
  };
  const reply = (comment: Comment, action?: "resolve" | "reopen") => {
    const content = (replies[comment.id] ?? "").trim();
    if (!content && !action) return;
    send(comment.id, () => call(`${base}/${comment.id}/replies?fields=id`, { method: "POST", body: JSON.stringify({ content, ...(action ? { action } : {}) }) })
      .then(() => setReplies((now) => ({ ...now, [comment.id]: "" }))));
  };
  const shown = (comments ?? []).filter((comment) => showResolved || !comment.resolved);
  const when = (iso: string) => new Date(iso).toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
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
            <strong>{comment.author.displayName}</strong>
            <span className="muted small">{when(comment.createdTime)}</span>
            <span className="head-gap" />
            {mayComment && (
              <button className="text-button" onClick={() => reply(comment, comment.resolved ? "reopen" : "resolve")}>
                {comment.resolved ? t("comments.reopen") : t("comments.resolve")}
              </button>
            )}
            {comment.author.me && (
              <button className="text-button" onClick={() => void act(call(`${base}/${comment.id}`, { method: "DELETE" }))}>{t("comments.delete")}</button>
            )}
          </header>
          <p className="comment-text">{comment.content}</p>
          {comment.replies.map((answer) => (
            <div key={answer.id} className="comment-reply">
              <strong>{answer.author.displayName}</strong>{" "}
              {answer.action === "resolve" && <span className="muted small">{t("comments.markedResolved")}</span>}
              {answer.action === "reopen" && <span className="muted small">{t("comments.markedReopened")}</span>}
              {answer.content && <p className="comment-text">{answer.content}</p>}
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
