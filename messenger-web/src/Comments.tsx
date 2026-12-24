// What people say of a canvas or a list, in threads at what they are about:
// a block of the canvas or an item of the list. Read whole as the file
// opens and kept as the live line tells of each.
import { useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { Composer } from "./Composer";
import { Confirm } from "./Confirm";
import type { FileComment } from "./filesWire.generated";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { filesOf, MessageFiles } from "./MessageFiles";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { richBlocks } from "./richtext";
import { useCommentsLater } from "./scheduledComments";
import type { SentFile } from "./sendFiles";
import { threadTime, useMinute } from "./threadTime";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import { watch } from "./watching";
import type { Words } from "./words";

export type Comment = FileComment;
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
      read.push(...answer.comments);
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
      // One with files another server keeps: read as that server answers them.
    } else void load();
  });
  const talks = useMemo(() => all?.filter((one) => !one.thread).map((first) => ({ first, replies: all.filter((one) => one.thread === first.id) })) ?? null, [all]);
  return { talks, at: (anchor) => talks?.filter((talk) => talk.first.anchor === anchor) ?? [], put, why, again: () => void load() };
}

// face: how large each comment's picture is (a canvas's, 36).
type Shared = { t: Words; language: string; me: string; names: Record<string, string>; file: string; owner: boolean; face?: number };

/** Who may be named in a comment. */
function usePeopleHere() {
  const { users } = useContext(PeopleContext);
  return useMemo(() => Object.values(users).filter((one) => !one.deleted && !one.is_bot).map((one) => ({ id: one.id, name: one.name || one.real_name || one.id })), [users]);
}

/** The words a thread is about, under who began it. */
export function Quoted({ names, user, words }: { names: Record<string, string>; user: string; words: string }) {
  const who = names[user] ?? user;
  return (
    <blockquote className="m-rt-quote m-talk-quote">
      <span className="m-talk-by"><Avatar name={who} size={16} id={user} /><strong>{who}</strong></span>
      {words}
    </blockquote>
  );
}

/** A thread: what started it and its replies, with a box to reply in; or,
 * with none yet, the box that starts one. */
export function TalkView(props: Shared & {
  talk?: Talk; anchor: string; quote?: string; onStarted?: (comment: Comment) => void; put: (comment: Comment) => void;
  // What the box says, where it differs (a list item's thread, a canvas's).
  placeholder?: string;
  // What stands between what it is about and its comments (a canvas's count of them).
  counted?: ReactNode;
}) {
  const { t, talk } = props;
  const people = usePeopleHere();
  const now = useMinute();
  const pane = useRef<HTMLElement>(null);
  const { edited, ...later } = useCommentsLater({ file: props.file, thread: talk?.first.id ?? "", anchor: props.anchor, quote: props.quote });
  const add = async (text: string, blocks?: string, files?: SentFile[]) => {
    const answer = await callMethod("files.comments.add", {
      file: props.file,
      text,
      ...(blocks ? { blocks } : {}),
      ...(files?.length ? { files: JSON.stringify(files) } : {}),
      ...(talk ? { thread: talk.first.id } : { anchor: props.anchor, ...(props.quote ? { quote: props.quote.slice(0, 300) } : {}) }),
    });
    if (!answer.ok) return answer.error;
    props.put(answer.comment);
    if (!talk) props.onStarted?.(answer.comment);
    // The box goes on under what was said, in view.
    else requestAnimationFrame(() => pane.current?.querySelector(".m-composer")?.scrollIntoView({ block: "nearest" }));
    return null;
  };
  return (
    <section ref={pane} className="m-talk" aria-label={t("commentsWord")}>
      {talk?.first.quote && <Quoted names={props.names} user={talk.first.user} words={talk.first.quote} />}
      {talk && props.counted}
      {talk && [talk.first, ...talk.replies].map((comment) => <CommentLine key={comment.id} {...props} comment={comment} now={now} />)}
      {talk?.first.resolved && <p className="m-dim m-talk-settled"><I.CheckCircle size={14} /> {t("resolvedBy", { name: props.names[talk.first.resolved_by ?? ""] ?? "" })}</p>}
      <Composer
        key={edited ? `scheduled-${edited.id}` : (talk?.first.id ?? "new")}
        t={t}
        language={props.language}
        people={people}
        names={props.names}
        placeholder={props.placeholder ?? t(talk ? "replyPlaceholder" : "addComment")}
        thread
        opensToWrite
        onSend={(text, _also, blocks) => add(text, blocks)}
        onSendFiles={edited ? undefined : (text, blocks, files) => add(text, blocks, files)}
        {...later} draft={edited?.blocks} editing={edited?.editing}
      />
    </section>
  );
}

function CommentLine(props: Shared & { comment: Comment; now: Date }) {
  const { t, comment, names } = props;
  const people = usePeopleHere();
  const [editing, setEditing] = useState(false);
  const [removing, setRemoving] = useState(false);
  const mine = comment.user === props.me;
  const who = names[comment.user] ?? comment.user;
  const blocks = richBlocks(comment.blocks);
  const files = useMemo(() => filesOf(comment.files) ?? [], [comment.files]);
  const at = new Date(comment.created);
  const words = blocks.length ? <RichBlocks blocks={blocks} names={names} me={props.me} /> : comment.text && <MrkdwnText text={comment.text} names={names} me={props.me} />;
  const save = async (text: string, kept?: string) => {
    const answer = await callMethod("files.comments.edit", { id: comment.id, text, ...(kept ? { blocks: kept } : {}) });
    if (answer.ok) setEditing(false);
    return answer.ok ? null : answer.error;
  };
  return (
    <div className="m-comment" role="listitem">
      <Avatar name={who} size={props.face ?? 28} id={comment.user} />
      <div>
        <strong>{who}</strong> <span className="m-time">{threadTime(t, props.language, at, props.now)}</span>
        {editing ? (
          <Composer t={t} language={props.language} people={people} names={names} draft={blocks.length ? blocks : [{ type: "rich_text",
            elements: [{ type: "rich_text_section", elements: [{ type: "text", text: comment.text }] }] }]} inlineEdit={{ onSave: save, onCancel: () => setEditing(false) }} />
        ) : (words || comment.edited) && (
          <div className="m-text">
            {words}
            {comment.edited && <span className="m-edited"> {t("edited")}</span>}
          </div>
        )}
        {files.length > 0 && <MessageFiles t={t} language={props.language} files={files} me={props.me} sender={who} at={at} />}
      </div>
      <span className="m-comment-tools">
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
