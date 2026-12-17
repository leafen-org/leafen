// What people say of a canvas or a list, in threads at what they are about:
// a block of the canvas or an item of the list. Read whole as the file
// opens and kept as the live line tells of each.
import { useContext, useEffect, useMemo, useRef, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { Composer } from "./Composer";
import { Confirm } from "./Confirm";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { richBlocks } from "./richtext";
import { fromNow } from "./useTodos";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import { watch } from "./watching";
import type { Words } from "./words";

export type Comment = {
  id: string;
  anchor: string;
  // What the canvas said there as it was commented on.
  quote?: string;
  thread?: string;
  user: string;
  text: string;
  blocks?: unknown;
  created: number;
  edited?: number;
  resolved?: number;
  resolved_by?: string;
};
export type Talk = { first: Comment; replies: Comment[] };

/** A file's comments as threads, the oldest first; null until they are read,
 * with why when they couldn't be and a way to read them again. */
export function useComments(file: string): { talks: Talk[] | null; at: (anchor: string) => Talk[]; put: (comment: Comment) => void; why: string; again: () => void } {
  const [all, setAll] = useState<Comment[] | null>(null);
  const [why, setWhy] = useState("");
  const turn = useRef(0);
  const load = async () => {
    const mine = ++turn.current;
    const read: Comment[] = [];
    let cursor = "";
    do {
      const answer = await callMethod("files.comments.list", { file, ...(cursor ? { cursor } : {}) });
      // One that failed leaves what is shown, says why, and is read again
      // when asked or as the line comes back.
      if (mine !== turn.current) return;
      if (!answer.ok) return setWhy(answer.error);
      read.push(...(answer.comments as Comment[]));
      cursor = (answer.response_metadata as { next_cursor: string }).next_cursor;
    } while (cursor);
    setAll(read);
    setWhy("");
  };
  useEffect(() => {
    setAll(null);
    const leave = watch(file);
    void load();
    return () => {
      turn.current++;
      leave();
    };
  }, [file]);
  const put = (comment: Comment) => setAll((now) => (now ? [...now.filter((one) => one.id !== comment.id), comment].sort((a, b) => a.created - b.created || (a.id < b.id ? -1 : 1)) : now));
  useLive((event) => {
    if (event.type === "hello") void load();
    if (event.type !== "file_comment" || event.file_id !== file) return;
    if (event.gone) setAll((now) => now?.filter((one) => one.id !== event.gone && one.thread !== event.gone) ?? now);
    else if (event.comment) {
      const comment = event.comment as Comment;
      put(comment);
      // A settled thread written in is open again.
      if (comment.thread) setAll((now) => now?.map((one) => (one.id === comment.thread ? { ...one, resolved: undefined, resolved_by: undefined } : one)) ?? now);
    }
  });
  const talks = useMemo(() => all?.filter((one) => !one.thread).map((first) => ({ first, replies: all.filter((one) => one.thread === first.id) })) ?? null, [all]);
  return { talks, at: (anchor) => talks?.filter((talk) => talk.first.anchor === anchor) ?? [], put, why, again: () => void load() };
}

type Shared = { t: Words; language: string; me: string; names: Record<string, string>; file: string; owner: boolean };

/** Who may be named in a comment. */
function usePeopleHere() {
  const { users } = useContext(PeopleContext);
  return useMemo(() => Object.values(users).filter((one) => !one.deleted && !one.is_bot).map((one) => ({ id: one.id, name: one.name || one.real_name || one.id })), [users]);
}

/** A thread: what started it and its replies, with a box to reply in; or,
 * with none yet, the box that starts one. */
export function TalkView(props: Shared & {
  talk?: Talk; anchor: string; quote?: string; resolves?: boolean; onStarted?: (comment: Comment) => void; put: (comment: Comment) => void;
  // What the box says, where it differs (a list item's thread).
  placeholder?: string;
}) {
  const { t, talk } = props;
  const people = usePeopleHere();
  const add = async (text: string, blocks?: string) => {
    const answer = await callMethod("files.comments.add", {
      file: props.file,
      text,
      ...(blocks ? { blocks } : {}),
      ...(talk ? { thread: talk.first.id } : { anchor: props.anchor, ...(props.quote ? { quote: props.quote.slice(0, 300) } : {}) }),
    });
    if (!answer.ok) return answer.error;
    props.put(answer.comment as Comment);
    if (!talk) props.onStarted?.(answer.comment as Comment);
    return null;
  };
  const settle = () => void act("files.comments.resolve", { file: props.file, id: talk!.first.id, resolved: String(!talk!.first.resolved) });
  return (
    <section className="m-talk" aria-label={t("commentsWord")}>
      {talk?.first.quote && <blockquote className="m-rt-quote m-talk-quote">{talk.first.quote}</blockquote>}
      {talk && [talk.first, ...talk.replies].map((comment, at) => <CommentLine key={comment.id} {...props} comment={comment} settle={props.resolves && at === 0 ? settle : undefined} />)}
      {talk?.first.resolved && <p className="m-dim m-talk-settled"><I.CheckCircle size={14} /> {t("resolvedBy", { name: props.names[talk.first.resolved_by ?? ""] ?? "" })}</p>}
      <Composer
        key={talk?.first.id ?? "new"}
        t={t}
        language={props.language}
        people={people}
        names={props.names}
        placeholder={props.placeholder ?? t(talk ? "replyPlaceholder" : "addComment")}
        thread
        opensToWrite
        onSend={(text, _also, blocks) => add(text, blocks)}
      />
    </section>
  );
}

function CommentLine(props: Shared & { comment: Comment; settle?: () => void }) {
  const { t, comment, names } = props;
  const people = usePeopleHere();
  const [editing, setEditing] = useState(false);
  const [removing, setRemoving] = useState(false);
  const mine = comment.user === props.me;
  const who = names[comment.user] ?? comment.user;
  const blocks = richBlocks(comment.blocks);
  const save = async (text: string, kept?: string) => {
    const answer = await callMethod("files.comments.edit", { id: comment.id, text, ...(kept ? { blocks: kept } : {}) });
    if (answer.ok) setEditing(false);
    return answer.ok ? null : answer.error;
  };
  return (
    <div className="m-comment" role="listitem">
      <Avatar name={who} size={28} id={comment.user} />
      <div>
        <strong>{who}</strong> <span className="m-time">{fromNow(props.language, comment.created / 1000)}</span>
        {editing ? (
          <Composer t={t} language={props.language} people={people} names={names} draft={blocks.length ? blocks : [{ type: "rich_text",
            elements: [{ type: "rich_text_section", elements: [{ type: "text", text: comment.text }] }] }]} inlineEdit={{ onSave: save, onCancel: () => setEditing(false) }} />
        ) : (
          <div className="m-text">
            {blocks.length ? <RichBlocks blocks={blocks} names={names} me={props.me} /> : <MrkdwnText text={comment.text} names={names} me={props.me} />}
            {comment.edited && <span className="m-edited"> {t("edited")}</span>}
          </div>
        )}
      </div>
      <span className="m-comment-tools">
        {props.settle && (
          <button type="button" className="m-icon-button" aria-label={t(comment.resolved ? "reopenThread" : "resolveThread")} title={t(comment.resolved ? "reopenThread" : "resolveThread")} onClick={props.settle}>
            <I.CheckCircle size={16} filled={Boolean(comment.resolved)} />
          </button>
        )}
        {mine && <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={() => setEditing(true)}><I.Edit size={16} /></button>}
        {(mine || props.owner) && <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setRemoving(true)}><I.Trash size={16} /></button>}
      </span>
      {removing && (
        <Confirm
          t={t}
          title={t("deleteCommentConfirm")}
          help={t("deleteCommentHelp")}
          yes={t("delete")}
          danger
          onClose={() => setRemoving(false)}
          onYes={() => (setRemoving(false), void act("files.comments.delete", { file: props.file, id: comment.id }))}
        />
      )}
    </div>
  );
}
