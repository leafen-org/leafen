// What a rail tab holds, shown beside it while the pointer rests on it: the
// newest of the direct messages and the activity (the unread alone by a
// switch), the files (the starred alone), the to-dos going on, the workflows —
// each opened on its tab as it is pressed. The tab that is on, and Home, have
// none. The reader may turn them off (환경설정 › 접근성 › "탭을 마우스로
// 가리키면 미리보기가 나타남"); a finger and the keys open the tabs alone.
import { useEffect, useRef, useState, type PointerEvent, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import "./railPeek.css";

import { AT, ChannelWordsOf } from "./channelMark";
import { callMethod } from "./api";
import { ActivityRow, type FeedItem, type RowActions } from "./ActivityRow";
import { MissingCard } from "./DmsHead";
import { DmRow, useDms, type DmsOf } from "./dmRows";
import { EmojiWords } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import { kindOf, markOf } from "./fileKinds";
import type { Conversation } from "./Frame";
import { useGuest } from "./guest";
import { useCovered } from "./hidePeople";
import { GivenFace } from "./GivenFace";
import { useLive } from "./liveBus";
import { Faces, lineText, useNamesInLines } from "./mrkdwn";
import { useMyPref } from "./myPrefs";
import { narrow } from "./phone";
import { TAB_WORDS, type RailTab } from "./railTabs";
import { ReadEnd } from "./ReadEnd";
import { useMinute } from "./threadTime";
import { readFiles, type Filed } from "./readFiles";
import { Avatar } from "./ui";
import { useRead, type Read } from "./useRead";
import { useStarredFiles } from "./useStarredFiles";
import { fromNow, type Todo } from "./useTodos";
import type { Word, Words } from "./words";
import type { Workflow } from "./workflow/model";
import { WorkflowMark } from "./workflow/WorkflowMark";
import { readWorkflows } from "./workflow/WorkflowsTab";

// How long the pointer rests on a tab before its preview comes, and how long
// it may be off both on its way from one to the other.
const RESTS = 300;
const CROSSES = 120;

export type Peek = (tab: RailTab, close: () => void) => ReactNode;

/** The preview over the tab the pointer rests on: what each tab's button
 * hears of the pointer, and the preview itself. */
export function useRailPeek(o: { t: Words; on: string; peek?: Peek }) {
  const allowed = useMyPref("tab_previews") !== "false";
  const [shown, setShown] = useState<{ tab: RailTab; at: DOMRect } | null>(null);
  const timer = useRef(0);
  const soon = (run: () => void, wait: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(run, wait);
  };
  const close = () => {
    window.clearTimeout(timer.current);
    setShown(null);
  };
  useEffect(() => () => window.clearTimeout(timer.current), []);
  // The tab pressed, or come on by its key, shows itself.
  useEffect(close, [o.on]);
  useEffect(() => {
    if (!shown) return;
    const key = (event: KeyboardEvent) => event.key === "Escape" && (event.stopPropagation(), close());
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  }, [shown]);
  const leaves = () => soon(() => setShown(null), CROSSES);
  return {
    close,
    hover: (tab: RailTab) =>
      !o.peek || !allowed ? {} : {
        onPointerEnter: (event: PointerEvent<HTMLElement>) => {
          if (event.pointerType !== "mouse" || narrow()) return;
          const at = event.currentTarget.getBoundingClientRect();
          // One that has no preview takes the one shown away.
          if (tab === "home" || tab === o.on) return leaves();
          soon(() => setShown({ tab, at }), RESTS);
        },
        onPointerLeave: leaves,
      },
    window: shown && o.peek && (
      <div className="m-peek" role="dialog" aria-label={o.t(TAB_WORDS[shown.tab])} onPointerEnter={() => window.clearTimeout(timer.current)} onPointerLeave={leaves}
        // Its top 44 over its tab's, as low as the window takes it whole.
        style={{ insetInlineStart: sidesOf(shown.at).end + 6, insetBlockStart: Math.max(10, Math.min(shown.at.top - 44, window.innerHeight * 0.35 - 10)) }}>
        {o.peek(shown.tab, close)}
      </div>
    ),
  };
}

type Shown = { t: Words; title: ReactNode; only?: [Word, boolean, (on: boolean) => void]; children: ReactNode };

function Framed({ t, title, only, children }: Shown) {
  return (
    <>
      <div className="m-peek-head">
        {title}
        {only && (
          <label className="m-switch">
            <span>{t(only[0])}</span>
            <input type="checkbox" role="switch" checked={only[1]} onChange={(event) => only[2](event.target.checked)} />
          </label>
        )}
      </div>
      <div className="m-peek-list" role="list">{children}</div>
    </>
  );
}

/** A list read to its end with nothing in it says so. */
function None({ t, read, shown, words }: { t: Words; read: Pick<Read<unknown>, "known" | "left" | "why">; shown: number; words: Word }) {
  return read.known && !read.left && !read.why && shown === 0 ? <p className="m-empty">{t(words)}</p> : null;
}

/** The direct messages. */
export function DmsPeek({ of, onOpen }: { of: DmsOf; onOpen: (conversation: Conversation) => void }) {
  const { t } = of;
  const [unread, setUnread] = useState(false);
  const { items, read } = useDms({ ...of, on: true }, unread);
  return (
    <Framed t={t} title={t("directMessages")} only={["unreadOnly", unread, setUnread]}>
      {!useGuest() && <MissingCard t={t} />}
      {items.map((item) => <DmRow key={item.raw.channel.id} of={of} item={item} onOpen={onOpen} />)}
      <ReadEnd t={t} read={read} words={t("dmsFailed")} />
    </Framed>
  );
}

/** The activity, in what its tab's rows can do; one opens on its tab. */
export function ActivityPeek(o: { t: Words; language: string; me: string; names: Record<string, string>; placeName: (channel: string) => string; actions: RowActions }) {
  const { t } = o;
  const [unread, setUnread] = useState(false);
  const read = useRead<FeedItem>(`peek|${unread}`, async (cursor) => {
    const answer = await callMethod("activity.feed", { unread_only: unread ? "1" : "", limit: "30", cursor });
    if (!answer.ok) return { why: answer.error };
    return { items: (answer.items as FeedItem[]) ?? [], next: (answer.response_metadata as { next_cursor?: string })?.next_cursor ?? "" };
  });
  useLive((event) => event.type === "activity_changed" && read.reload());
  const now = useMinute();
  return (
    <Framed t={t} title={t("activity")} only={["unreadOnly", unread, setUnread]}>
      {read.items.map((feed) => (
        <ActivityRow key={feed.key} t={t} language={o.language} now={now} feed={feed} names={o.names} me={o.me} placeName={o.placeName} compact={false} picking={false} picked={false}
          onPick={() => undefined} opened={false} first={false} actions={o.actions} />
      ))}
      <ReadEnd t={t} read={read} words={t("activityFailed")} />
      <None t={t} read={read} shown={read.items.length} words="allCaughtUp" />
    </Framed>
  );
}

// The kinds the files' tab lists as it comes.
const KINDS = "list,canvas,spreadsheets,presentations,pdfs";
const GIVEN: Record<string, "canvas" | "list"> = { "application/vnd.slack-docs": "canvas", "application/vnd.slack-list": "list" };

/** The files, the newest first, or those starred. */
export function FilesPeek({ t, language, onOpen }: { t: Words; language: string; onOpen: (file: { id: string; kind: "canvas" | "list" | "file"; file?: Filed }) => void }) {
  const [starredOnly, setStarredOnly] = useState(false);
  const starred = useStarredFiles(starredOnly);
  const read = useRead<Filed>(starredOnly ? "" : "peek", (cursor) => readFiles({ types: KINDS }, cursor));
  const row = (one: { id: string; kind: "canvas" | "list" | "file"; title: string; file?: Filed; at?: number }) => (
    <button key={one.id} type="button" role="listitem" className="m-peek-row" disabled={one.kind === "file" && !one.file} onClick={() => onOpen(one)}>
      {one.kind === "file" ? <span className="m-file-mark" data-kind={one.file && kindOf(one.file)}>{markOf(one.file?.name ?? one.title)}</span>
        : <GivenFace kind={one.kind} size={20} />}
      <span className="m-peek-words">
        <strong><EmojiWords text={one.title || t("untitled")} /></strong>
        {one.at ? <small>{t("peekUpdated", { ago: fromNow(language, one.at) })}</small> : null}
      </span>
    </button>
  );
  return (
    <Framed t={t} title={t("files")} only={["peekStarred", starredOnly, setStarredOnly]}>
      {starredOnly
        ? starred.failed ? <ReadFailed t={t} why={starred.failed.why} words={t("filesNotRead")} onRetry={starred.failed.again} />
          : starred.files.length ? starred.files.map((one) => row({ ...one, file: one.file && { ...one.file, created: 0 } }))
          : !starred.waiting && <p className="m-empty">{t("filesStarredHelp")}</p>
        : read.items.map((file) => row({ id: file.id, kind: GIVEN[file.mimetype] ?? "file", title: file.title, file, at: file.created }))}
      {!starredOnly && <ReadEnd t={t} read={read} words={t("filesFailed")} />}
      {!starredOnly && <None t={t} read={read} shown={read.items.length} words="noFilesShown" />}
    </Framed>
  );
}

/** The to-dos going on: the reader's own, then those on messages, each under
 * when it was due and where. */
export function TodosPeek(o: { t: Words; language: string; me: string; names: Record<string, string>; placeName: (channel: string) => string; todos: Todo[]; onOpen: (todo: Todo) => void }) {
  const { t } = o;
  useNamesInLines();
  // A message of one the reader hid can't be found from here (Todos.tsx).
  const covered = useCovered(o.me);
  const open = o.todos.filter((todo) => !todo.done);
  return (
    <Framed t={t} title={<>{t("todos")} <small>{t("peekTodosOpen", { count: open.length })}</small></>}>
      {open.map((todo) => {
        const due = todo.due && (todo.due * 1000 < Date.now()
          ? <span className="m-overdue">{t("overdueChip", { when: fromNow(o.language, todo.due) })}</span>
          : <span>{t("dueLine", { when: fromNow(o.language, todo.due) })}</span>);
        return (
          <div key={todo.id} role="listitem">
            <div className="m-peek-facts">{due || (!todo.channel && <span>{t("todos")}</span>)}{todo.channel && <span><ChannelWordsOf id={todo.channel} said={`# ${AT}`} name={o.placeName(todo.channel)} /></span>}</div>
            <button type="button" className="m-peek-row" onClick={() => o.onOpen(todo)}>
              <Avatar name={o.names[o.me] ?? ""} size={36} id={o.me} />
              <span className="m-peek-words">
                <strong>{o.names[o.me] ?? ""}</strong>
                <span>{todo.channel && covered(todo.writer) ? t("todoMessageLost") : todo.channel && todo.gone ? t("todoMessageDeleted") : <Faces text={todo.channel ? lineText(todo.text || todo.title, o.names) : todo.title} />}</span>
              </span>
            </button>
          </div>
        );
      })}
      {open.length === 0 && <p className="m-empty">{t("peekNoTodos")}</p>}
    </Framed>
  );
}

/** The workflows one may start or manage. */
export function ToolsPeek({ t, onOpen }: { t: Words; onOpen: (id: string) => void }) {
  const read = useRead<Workflow>("workflows", readWorkflows);
  return (
    <Framed t={t} title={t("agentsAndTools")}>
      <div className="m-tabs" role="tablist"><button type="button" role="tab" aria-selected="true">{t("wfWorkflows")}</button></div>
      {read.items.map((one) => (
        <button key={one.id} type="button" role="listitem" className="m-peek-row" onClick={() => onOpen(one.can_manage ? one.id : "")}>
          <WorkflowMark workflow={one} size={36} />
          <span className="m-peek-words"><strong>{one.title}</strong><small>{one.description}</small></span>
        </button>
      ))}
      <ReadEnd t={t} read={read} words={t("workflowsFailed")} />
      <None t={t} read={read} shown={read.items.length} words="wfNoneYet" />
    </Framed>
  );
}
