// The comments beside the document, each card level with the part it is
// about: a press opens it to reply, resolve, change or delete.
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { linkTo, type DriveUser } from "../api";
import { initials } from "../format";
import { language, t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { useDriveIfAny } from "../state";
import { CommentField } from "./CommentField";
import { regionsOfComment, timeOf } from "./comments";
import { clockOf } from "./MediaView";
import { previewApi, type DriveComment, type DriveReply } from "./previewApi";

/** A comment's time as its card writes it: the hour, then "today" or the day. */
export function commentTime(iso: string): string {
  const when = new Date(iso);
  const hour = when.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
  if (when.toDateString() === new Date().toDateString()) return t("comment.today", { time: hour });
  return `${hour} ${when.toLocaleDateString(language(), when.getFullYear() === new Date().getFullYear() ? { month: "short", day: "numeric" } : { year: "numeric", month: "short", day: "numeric" })}`;
}

/** The comments' column beside what is previewed: a card and the space before it. */
export const SIDE = 306;
const GAP = 8;

export type CardsProps = {
  fileId: string;
  mayComment: boolean;
  comments: DriveComment[];
  /** Where each comment's part starts, from the document's top; null where it has none or can't be found. */
  tops: Map<string, number>;
  active: string | null;
  onActive: (id: string | null) => void;
  /** The one being written: where it stands, and the film's moment it is at. */
  draft: { top: number; time?: number } | null;
  /** A film's: the cards stand so that the last starts level with its player's row. */
  foot?: boolean;
  onDraft: (text: string, assignee: string | null) => Promise<boolean>;
  onDraftEnd: () => void;
  change: (work: () => Promise<unknown>) => Promise<boolean>;
  /** Asks whether those a comment names may open the file, and lets them where the person says so. */
  onReply: (comment: DriveComment, text: string, assignee: string | null) => Promise<boolean>;
};

export function CommentCards(props: CardsProps) {
  const { comments, tops, active, onActive, draft, foot = false } = props;
  const about = useDriveIfAny()?.about;
  const column = useRef<HTMLDivElement>(null);
  const [placed, setPlaced] = useState<Map<string, number>>(new Map());
  const [tall, setTall] = useState(0);
  // A film's column keeps to the room under it and scrolls on its own, the film staying put.
  const [room, setRoom] = useState<number | null>(null);
  const order = [...comments.map((comment) => ({ id: comment.id, top: tops.get(comment.id) ?? 0 })), ...(draft ? [{ id: "draft", top: draft.top }] : [])].sort(
    (a, b) => a.top - b.top,
  );
  const key = JSON.stringify([order, active]);
  useLayoutEffect(() => {
    const place = () => {
      const cards = new Map([...(column.current?.querySelectorAll<HTMLElement>("[data-card]") ?? [])].map((card) => [card.dataset.card ?? "", card.offsetHeight]));
      const next = new Map<string, number>();
      // The one being read or written stands at its part; the others make room above and below it.
      const fixed = Math.max(0, order.findIndex((one) => one.id === (draft ? "draft" : active)));
      let bottom = -Infinity;
      for (let index = fixed; index < order.length; index++) {
        const top = Math.max(order[index].top, bottom + GAP, 0);
        next.set(order[index].id, top);
        bottom = top + (cards.get(order[index].id) ?? 0);
      }
      let top = order.length ? (next.get(order[fixed].id) ?? 0) : 0;
      for (let index = fixed - 1; index >= 0; index--) {
        top = Math.min(order[index].top, top - GAP - (cards.get(order[index].id) ?? 0));
        next.set(order[index].id, top);
      }
      const row = foot && order.length ? column.current?.closest(".pv-ground")?.querySelector(".pv-film-row") : null;
      if (row && column.current) {
        // Moved down together, never above the column's top: a stack taller than the room starts at the top and runs on below.
        const by = Math.max(0, row.getBoundingClientRect().top - column.current.getBoundingClientRect().top - (next.get(order[order.length - 1].id) ?? 0));
        next.forEach((at, id) => next.set(id, at + by));
        bottom += by;
      }
      const stage = foot ? column.current?.closest(".pv-stage") : null;
      const free = stage && column.current ? Math.floor(stage.getBoundingClientRect().bottom - column.current.getBoundingClientRect().top - 16) : null;
      setRoom((was) => (was === free ? was : free));
      setPlaced((was) => (next.size === was.size && [...next].every(([id, at]) => was.get(id) === at) ? was : next));
      setTall(Math.max(0, bottom));
    };
    place();
    const watch = new ResizeObserver(place);
    column.current?.querySelectorAll("[data-card]").forEach((card) => watch.observe(card));
    // A film's size comes as it loads and goes with the window: the cards follow its row.
    const film = foot ? column.current?.closest(".pv-ground")?.querySelector(".pv-film") : null;
    if (film) watch.observe(film);
    return () => watch.disconnect();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return (
    <div className={`pv-comments light-parts${foot ? " foot" : ""}`} ref={column} style={room === null ? { minHeight: tall + 16 } : { height: room }}>
      {comments.map((comment) => (
        <Card key={comment.id} {...props} comment={comment} top={placed.get(comment.id) ?? tops.get(comment.id) ?? 0} open={active === comment.id} onOpen={() => onActive(comment.id)} />
      ))}
      {draft && about && (
        <article className="pv-comment open" data-card="draft" style={{ top: placed.get("draft") ?? draft.top }}>
          {draft.time !== undefined && <p className="pv-at">{clockOf(draft.time)}</p>}
          <Who user={about.user} />
          <CommentField focus placeholder={t("comment.placeholder")} action={t("comment.comment")} onSend={props.onDraft} onCancel={props.onDraftEnd} />
        </article>
      )}
    </div>
  );
}

/** Who wrote it: a person's picture alone where no name is told, as to one who hasn't signed in. */
function Who({ user, time, children }: { user: DriveUser; time?: string; children?: ReactNode }) {
  const name = user.displayName || user.emailAddress;
  return (
    <header>
      <span className="avatar">{name ? initials(name) : <Icon name="person" size={20} filled />}</span>
      <span className="pv-who">
        {name && <b>{name}</b>}
        {time && <small>{commentTime(time)}</small>}
      </span>
      {children}
    </header>
  );
}

/** A comment's words, the people it names marked. */
function Words({ text }: { text: string }) {
  return (
    <p className="pv-words-said" data-own-words>
      {text.split(/((?:^|(?<=[\s(,;]))@[^\s@<>(),;]+@[^\s@<>(),;]+\.[^\s@<>(),;.!?:]+)/).map((part, index) => (index % 2 ? <mark key={index}>{part}</mark> : part))}
    </p>
  );
}

function Card({ comment, top, open, onOpen, fileId, mayComment, change, onReply, onActive }: CardsProps & { comment: DriveComment; top: number; open: boolean; onOpen: () => void }) {
  const notify = useDriveIfAny()?.notify;
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const said = comment.replies ?? [];
  const time = timeOf(regionsOfComment(comment));
  const more = (event: React.MouseEvent, items: MenuItem[]) => {
    event.stopPropagation();
    const box = event.currentTarget.getBoundingClientRect();
    setMenu({ items, x: fromStart(sidesOf(box).start - 180), y: box.bottom });
  };
  const own = (id: string, mine: boolean, remove: () => Promise<unknown>): MenuItem[] =>
    mine && mayComment
      ? [
          { label: t("comment.edit"), icon: "edit", onSelect: () => setEditing(id) },
          { label: t("comment.delete"), icon: "trash", onSelect: () => void change(remove) },
        ]
      : [];
  const link: MenuItem = {
    label: t("comment.link"),
    icon: "link",
    onSelect: () => void copyText(linkTo(`/drive/file/d/${fileId}/view?disco=${encodeURIComponent(comment.id)}`)).then((copied) => copied && notify?.(t("toast.linkCopied"))),
  };
  return (
    <article
      className={`pv-comment${open ? " open" : ""}${comment.resolved ? " resolved" : ""}`}
      data-card={comment.id}
      style={{ top }}
      tabIndex={0}
      aria-label={comment.author.displayName ? t("comment.by", { who: comment.author.displayName }) : t("comment.comment")}
      onClick={() => !open && onOpen()}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget) return;
        if (event.key === "Enter" || event.key === " ") (event.preventDefault(), event.stopPropagation(), onOpen());
      }}
    >
      {time !== undefined && <p className="pv-at">{clockOf(time)}</p>}
      <Who user={comment.author} time={comment.createdTime}>
        {open && mayComment && (
          <button
            className="icon-button small"
            aria-label={t(comment.resolved ? "comment.reopen" : comment.assigneeEmailAddress ? "comment.markDone" : "comment.resolve")}
            title={t(comment.resolved ? "comment.reopen" : comment.assigneeEmailAddress ? "comment.markDone" : "comment.resolve")}
            onClick={(event) => {
              event.stopPropagation();
              void change(() => previewApi.reply(fileId, comment.id, { action: comment.resolved ? "reopen" : "resolve" }));
            }}
          >
            <Icon name={comment.resolved ? "reopen" : "check"} size={20} />
          </button>
        )}
        {open && (
          <button className="icon-button small" aria-label={t("comment.more")} onClick={(event) => more(event, [link, ...own(comment.id, comment.author.me, () => previewApi.deleteComment(fileId, comment.id).then(() => onActive(null)))])}>
            <Icon name="more" size={20} />
          </button>
        )}
      </Who>
      {comment.assigneeEmailAddress && <p className="pv-given">{t("comment.assigned", { who: comment.assigneeEmailAddress })}</p>}
      {editing === comment.id ? (
        <CommentField
          focus
          initial={comment.content}
          placeholder={t("comment.placeholder")}
          action={t("comment.save")}
          tasks={false}
          onSend={(text) => change(() => previewApi.updateComment(fileId, comment.id, text)).then((done) => (done && setEditing(null), done))}
          onCancel={() => setEditing(null)}
        />
      ) : (
        <Words text={comment.content} />
      )}
      {said.map((reply) => (
        <div key={reply.id} className="pv-reply">
          <Who user={reply.author} time={reply.createdTime}>
            {open && reply.author.me && mayComment && reply.content && (
              <button className="icon-button small" aria-label={t("comment.more")} onClick={(event) => more(event, own(reply.id, true, () => previewApi.deleteReply(fileId, comment.id, reply.id)))}>
                <Icon name="more" size={20} />
              </button>
            )}
          </Who>
          <ReplyWords reply={reply} />
          {editing === reply.id ? (
            <CommentField
              focus
              initial={reply.content}
              placeholder={t("comment.replyPlaceholder")}
              action={t("comment.save")}
              tasks={false}
              onSend={(text) => change(() => previewApi.updateReply(fileId, comment.id, reply.id, text)).then((done) => (done && setEditing(null), done))}
              onCancel={() => setEditing(null)}
            />
          ) : (
            reply.content && <Words text={reply.content} />
          )}
        </div>
      ))}
      {open && mayComment && !editing && (
        <CommentField
          placeholder={t(comment.resolved ? "comment.reopenPlaceholder" : "comment.replyPlaceholder")}
          action={t("comment.reply")}
          stays
          onSend={(text, assignee) => onReply(comment, text, assignee)}
          onCancel={() => undefined}
        />
      )}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </article>
  );
}

function ReplyWords({ reply }: { reply: DriveReply }) {
  if (reply.action === "resolve") return <p className="pv-marked">{t("comment.markedResolved")}</p>;
  if (reply.action === "reopen") return <p className="pv-marked">{t("comment.markedReopened")}</p>;
  if (reply.assigneeEmailAddress) return <p className="pv-marked">{t("comment.assigned", { who: reply.assigneeEmailAddress })}</p>;
  return null;
}
