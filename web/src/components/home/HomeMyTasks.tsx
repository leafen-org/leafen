import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { readMyTaskSources, readMyTasksToTheEnd, saveMyTaskSources } from "@/databaseToolbarConfigApi";
import type { DatabaseMyTask, DatabaseMyTaskSources } from "@/databaseToolbarConfigWire.generated";
import { displayDate } from "@/lib/displayDate";
import { dateKey, rangeArrow, shownDate, shownEndDate } from "@/components/database/dateUtils";
import { dueOf } from "@/components/myTasks/myTaskDue";
import { lazyScreen } from "@/lib/lazyScreen";
import { isServerUnreachable, retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import type { Session } from "@/types";
import { CalendarIcon, CheckboxIcon, Plus, TaskPileIcon } from "@/icons/leafen";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { MyTaskSourcesDialog } from "@/components/myTasks/MyTaskSourcesDialog";
import { pickedMyTaskSources, useMyTasksRead } from "@/components/myTasks/useMyTasksRead";
import { useTaskChangesHeard, type TasksReadEnd } from "@/components/myTasks/useTaskChangesHeard";
import { HomeSectionHead } from "./HomeRecents";
import { taskHref } from "./homeTaskHref";
import styles from "./HomeView.module.css";
import widgets from "./HomeWidgets.module.css";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { ownWords } from "@/lib/textDirection";

type Ready = { state: "ready"; tasks: DatabaseMyTask[] };
type Load = { state: "loading" } | { state: "failed" } | { state: "offline" } | Ready;

// The tasks last read in each workspace this visit, shown while the server
// doesn't answer.
const lastRead = new Map<string, Ready>();

/**
 * The day and time a task is due on for the reader, as "YYYY-MM-DD[THH:MM]"
 * on their clock: a time kept on another zone falls on the reader's day, as
 * its date cell in "내 작업" beside it shows it (shownDate) — read as the
 * first letters of what was stored, a task due in New York on the evening of
 * December 1 read "December 1" here and "December 2, 10:00" there for a
 * reader in Seoul. A day is the day written.
 */
function dueKey(task: DatabaseMyTask) {
  const shown = shownDate(dueOf(task));
  return shown ? `${dateKey(shown.date)}${shown.time ? `T${shown.time}` : ""}` : "";
}

/**
 * A task's due day as the screen writes a day (displayDate), "December 1,
 * 2026" as "내 작업" beside it writes it, a range "… → …": written as stored
 * ("2026-12-01") it read a third way on one screen. The days are
 * the reader's (dueKey).
 */
function dueText(task: DatabaseMyTask) {
  const due = dueOf(task), start = shownDate(due)?.date, end = shownEndDate(due)?.date;
  if (!start) return "";
  return end && dateKey(end) !== dateKey(start) ? `${displayDate(start)} ${rangeArrow()} ${displayDate(end)}` : displayDate(start);
}

/**
 * The tasks assigned to the reader in the task databases "내 작업" takes
 * them from (pickedMyTaskSources), for Home's "예정된 이벤트" — only the
 * reader's, never someone else's or one assigned to no one. All of them, read a window at a
 * time (readMyTasksToTheEnd): the first shows at once, then the whole list;
 * read again, the list in view stays until the whole list replaces it. Its
 * databases changed elsewhere are read again as the list below it does
 * (useTaskChangesHeard), its sources read at once with that list's (sameTaskReads.ts).
 */
export function useHomeMyTasks(session: Session, workspaceId: string): { load: Load; reload(): void } {
  const [load, setLoad] = useState<Load>({ state: "loading" });
  const shown = useRef(load);
  shown.current = load;
  const [attempt, setAttempt] = useState(0), [tries] = useState(triesInRow);
  const [sources, setSources] = useState<DatabaseMyTaskSources | null>(null);
  const [readEnd, setReadEnd] = useState<TasksReadEnd | null>(null);
  const key = `${session.user.id}\u0000${workspaceId}`;
  useEffect(() => {
    const controller = new AbortController(), began = performance.now();
    const ended = () => setReadEnd({ attempt, at: performance.now(), took: performance.now() - began });
    let stopRetry: (() => void) | undefined;
    // Which databases to hear changes of; unread, the next read asks again.
    readMyTaskSources(session, workspaceId, controller.signal).then((read) => { if (!controller.signal.aborted) setSources(read); }, () => undefined);
    // Reading again keeps this workspace's tasks in view until the answer.
    const inView = shown.current.state === "ready" && lastRead.get(key) === shown.current;
    if (!inView) setLoad({ state: "loading" });
    readMyTasksToTheEnd(session, workspaceId, { signal: controller.signal, own: true,
      onFirst: (first) => { if (!inView && !controller.signal.aborted) setLoad({ state: "ready", tasks: first }); } })
      .then((tasks) => {
        if (controller.signal.aborted) return;
        ended();
        const ready: Ready = { state: "ready", tasks };
        lastRead.set(key, ready);
        setLoad(ready);
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        if (!isServerUnreachable(error)) {
          ended();
          // Those in view stay where a read again is refused.
          if (!inView) setLoad({ state: "failed" });
          return;
        }
        // Without its server Home shows the tasks it last read, or that they
        // aren't available offline, and reads them when the server answers.
        setLoad(lastRead.get(key) ?? { state: "offline" });
        stopRetry = retryWhenServerMayAnswer(() => setAttempt((value) => value + 1), tries);
      });
    return () => {
      controller.abort();
      stopRetry?.();
    };
  }, [attempt, key, session, tries, workspaceId]);
  const reload = useCallback(() => setAttempt((value) => value + 1), []);
  useTaskChangesHeard(sources, readEnd, attempt, reload);
  return { load, reload };
}

/** A day as tasks' due dates write it, in the reader's time. */
function localDay(date: Date) {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/**
 * Home's "예정된 이벤트": the reader's open tasks due today or later, soonest
 * first — taken from the dated tasks (no calendar connection).
 */
export function HomeUpcoming({ load, workspaceId }: { load: Load; workspaceId: string }) {
  const { t } = useTranslation("homeView");
  const today = new Date();
  const todayKey = localDay(today);
  const tomorrowKey = localDay(new Date(today.getFullYear(), today.getMonth(), today.getDate() + 1));
  const upcoming = load.state === "ready" ? load.tasks
    .map((task) => ({ task, key: dueKey(task) }))
    .filter(({ task, key }) => !task.done && key && key.slice(0, 10) >= todayKey)
    .sort((left, right) => left.key.localeCompare(right.key))
    .slice(0, 8) : [];
  const day = ({ task, key }: { task: DatabaseMyTask; key: string }) => {
    const shownKey = key.slice(0, 10);
    return shownKey === todayKey ? t("today") : shownKey === tomorrowKey ? t("tomorrow") : dueText(task);
  };
  return (
    <section className={styles.homeSection} aria-labelledby="home-upcoming-title" data-home-upcoming>
      <HomeSectionHead id="home-upcoming-title" widget="upcoming" icon={<CalendarIcon size="small" aria-hidden="true" />}>{t("upcoming")}</HomeSectionHead>
      {load.state === "ready" && upcoming.length === 0 ? <p className={styles.myTasksNote}>{t("upcomingEmpty")}</p> : null}
      {upcoming.length > 0 ? (
        <ul className={styles.myTasksList}>
          {upcoming.map(({ task, key }) => (
            <li key={task.rowId}>
              <a className={styles.homeRow} href={taskHref(task, workspaceId)} data-my-task={task.rowId}>
                <span className={styles.myTaskIcon} aria-hidden="true">
                  <PageIconGlyph page={{ icon: task.icon, iconType: task.icon ? task.iconType : "none", hasContent: task.hasContent }} size={16} emojiBox={18} />
                </span>
                <span className={styles.myTaskTitle} {...ownWords()}>{task.title || task.untitledName || untitledPageDisplayTitle("page")}</span>
                <span className={styles.homeRowNote}>{day({ task, key })}</span>
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}

// The view, its tools and windows come with their code once Home shows them (lazyScreen).
const HomeMyTasksView = lazyScreen(() => import("./HomeMyTasksView"), { entry: true });

/**
 * Home's "내 작업": with no source, the card that says what it is for
 * beside sample tasks (HomeMyTasksStart); with sources, the "내 작업" page's
 * first view itself (HomeMyTasksView). A task opens over the home (taskHref).
 */
export function HomeMyTasks({ session, workspaceId, workspaceName, samples = true, onSourcesSaved }: {
  session: Session; workspaceId: string; workspaceName: string;
  /** The card beside sample tasks — the workspace owner's home; a guest's or a member's has none (HomeMyTasksStart). */
  samples?: boolean;
  onSourcesSaved(): void;
}) {
  const { t } = useTranslation("homeView");
  const read = useMyTasksRead(session, workspaceId, { keepOffline: true });
  const [tools, setTools] = useState<HTMLElement | null>(null);
  const [picking, setPicking] = useState(false);
  const picked = pickedMyTaskSources(read.sources);
  const shown = read.sources !== null && read.tasks !== null;
  const view = shown && picked.length > 0;
  useEffect(() => {
    if (shown && window.location.hash === "#my-tasks") document.getElementById("my-tasks")?.scrollIntoView({ block: "start" });
  }, [shown]);
  const saveSources = async (ids: string[]) => {
    read.setSources(await saveMyTaskSources(session, workspaceId, ids));
    read.reload();
    onSourcesSaved();
  };
  return (
    <section id="my-tasks" className={styles.homeSection} aria-labelledby="home-my-tasks-title" data-home-my-tasks data-home-widget>
      {view ? (
        <div className={widgets.taskHead}>
          <h2 id="home-my-tasks-title" className={styles.sectionHead}><CheckboxIcon size="small" aria-hidden="true" /><span>{t("myTasks")}</span></h2>
          <span ref={setTools} className={widgets.taskTools} data-home-my-tasks-tools />
        </div>
      ) : <HomeSectionHead id="home-my-tasks-title" widget="myTasks" icon={<CheckboxIcon size="small" aria-hidden="true" />}>{t("myTasks")}</HomeSectionHead>}
      {!shown && !read.failed && !read.offline ? <p className={styles.myTasksNote}>{t("myTasksLoading")}</p> : null}
      {read.failed && !shown ? <p className={styles.myTasksNote} role="status">{t("myTasksFailed")}</p> : null}
      {read.offline && !shown ? <p className={styles.myTasksNote} role="status">{t("myTasksOffline")}</p> : null}
      {shown && !view ? <HomeMyTasksStart workspaceName={workspaceName} samples={samples} onAddSources={() => setPicking(true)} /> : null}
      {/* What the view waits for holds the view alone, not Home with the head its tools go in. */}
      {view && tools ? <Suspense fallback={null}>
        <HomeMyTasksView session={session} workspaceId={workspaceId} read={read} tools={tools} onSourcesSaved={onSourcesSaved}
          waiting={<p className={styles.myTasksNote}>{t("myTasksLoading")}</p>} />
      </Suspense> : null}
      {picking && read.sources ? (
        <MyTaskSourcesDialog candidates={read.sources.candidates} picked={[...picked]} onClose={() => setPicking(false)} onSave={saveSources} />
      ) : null}
    </section>
  );
}

// The sample tasks: each with its day from today and whether it is work or personal.
const SAMPLE_TASKS = [
  { key: "sampleTaskOne", days: 0, kind: "sampleWork" }, { key: "sampleTaskTwo", days: 1, kind: "sampleWork" },
  { key: "sampleTaskThree", days: 7, kind: "sampleWork" }, { key: "sampleTaskFour", days: 0, kind: "samplePersonal" },
  { key: "sampleTaskFive", days: 7, kind: "samplePersonal" },
] as const;

/**
 * "내 작업" with no source: what it is
 * for and "작업 출처 추가하기", which opens the same sources window as the
 * "내 작업" page, beside sample tasks — on the home of the workspace's
 * owner, who made it, alone. A guest's home has none: samples beside a
 * guest's own tasks read as the workspace's. Nor has a member's who joined
 * a workspace someone else made — their "내 작업" says only that their tasks
 * will show there — as tasks they never made, dated from today, read to them
 * as tasks someone gave them.
 */
function HomeMyTasksStart({ workspaceName, samples, onAddSources }: { workspaceName: string; samples: boolean; onAddSources(): void }) {
  const { t } = useTranslation("homeView");
  const today = new Date();
  const day = (days: number) => displayDate(new Date(today.getFullYear(), today.getMonth(), today.getDate() + days));
  return (
    <div className={widgets.frame}><div className={widgets.card} data-home-my-tasks-start data-samples={samples ? undefined : "none"}>
      <div className={widgets.text}>
        <span className={widgets.mark} aria-hidden="true"><TaskPileIcon size="empty" /></span>
        <p>{t("myTasksStartHint", { workspace: workspaceName })}</p>
        <button type="button" className={widgets.start} aria-haspopup="dialog" onClick={onAddSources}>{t("myTasksAddSources")}</button>
      </div>
      {samples ? <div className={widgets.taskSample} aria-hidden="true">
        {SAMPLE_TASKS.map(({ key, days, kind }) => (
          <div key={key} className={widgets.taskSampleRow}>
            <span className={widgets.taskBox} />
            <span className={widgets.sampleName}>{t(key)}</span>
            <span className={widgets.taskWhen}>{day(days)}</span>
            <span className={widgets.taskKind}>{t(kind)}</span>
          </div>
        ))}
        <div className={widgets.taskSampleRow} data-new><Plus size="regular" className={widgets.sampleIcon} /><span>{t("sampleNewTask")}</span></div>
      </div> : null}
    </div></div>
  );
}
