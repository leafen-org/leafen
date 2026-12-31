import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { readAndFollow } from "@/lib/followAcrossTabs";
import { activeDateLocale, countText } from "@/lib/i18n";
import { inviteMailTime } from "@/lib/inviteMail";
import { pageHref } from "@/lib/navigation";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { activePersistentGeneratedLabels } from "@/lib/persistentGeneratedLabels";
import { api } from "../../api";
import { BringInRows } from "../bringIn/BringInRows";
import type { BringIns } from "../bringIn/useBringIns";
import type { Session } from "../../types";
import { workspaceImportFormats, workspaceImportStatuses, type WorkspaceImportJob } from "../../workspaceImportWire.generated";
import { newId } from "../../lib/ids";
import {
  notionImportJobTopic, notionImportStopLabel, notionMigrationRunProgress, notionMigrationTakesText, notionMigrationTallyAgain,
  notionMigrationTallyText,
} from "../../lib/notionMigrationProgress";
import { nativeNotionImportErrorCodes, nativeNotionImportStatuses, type NativeNotionImportJob, type NativeNotionMigration } from "../../notionImportWire.generated";
import { NotionImportBlockIssues } from "./NotionImportBlockIssues";
import { NotionImportNotGiven } from "./NotionImportNotGiven";
import { NotionMigrationOmittedFiles } from "./NotionMigrationOmittedFiles";
import { NotionMigrationStopLines } from "./NotionMigrationStopLines";
import {
  workspaceImportBatchShortfall, workspaceImportEndedAs, workspaceImportIsCancellable, workspaceImportJobHeading, workspaceImportJobItems,
} from "./directLeafenArchiveImportModel";
import { ImportFailureLine } from "./ImportFailureLine";
import { ImportEnded } from "./ImportLeftOutKinds";
import { ImportNotWholeLines } from "./ImportNotWholeLines";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { IMPORTED_PEOPLE_PART } from "@/lib/importedPeopleMappingView";
import { bundleSourceWord } from "@/lib/bundleSourceWords";
import { moveSourceName } from "@/lib/moveSourceName";
import type { NotionImportArrival } from "./useNotionImportController";
import type { ImportRecords } from "./useImportRecords";
import { NotionMigrationTimeLeft } from "./NotionMigrationTimeLeft";
import styles from "./ImportBrowse.module.css";
import { ReadFailed } from "@/components/ReadFailed";
import historyStyles from "./ImportHistory.module.css";
import { sentenceGap } from "@/lib/sentenceGap";
import { relativeAgoLabel, sentenceWithTime } from "@/lib/relativeTime";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { jobCancelLateText, notionImportCancelState, workspaceImportCancelState } from "@/lib/jobCancelLate";
import { WorkspaceImportCancelLate } from "./ImportCancelLate";

const FINISHED = new Set<string>([workspaceImportStatuses.completed, workspaceImportStatuses.failed, workspaceImportStatuses.cancelled]);

// Migrations with a run behind it that ended: done, stopped (it says why and
// goes on from here), or done once before. One whose run goes on is under
// "N개 진행 중" until it ends.
const endedMigrations = (items: readonly NativeNotionMigration[]) =>
  items.filter((migration) => migration.runState !== "running"
    && (migration.runState === "done" || migration.runState === "failed" || migration.everDone));

/**
 * The import screen's "완료됨" — the person's finished imports into this
 * workspace, newest first, each opening the page it made — and "N개 진행 중",
 * the imports and moves going on, each saying how far it is and stopping
 * there; one that ends there goes to "완료됨".
 */
export function ImportHistory({ bringIns, onOpenBringIn, onOpenNotion, onRunStarted, records, session, view, workspaceId }: {
  /** What the person imported by a link, into any workspace or service. */
  bringIns?: BringIns;
  /** Opens the window of one of those, which stands over whichever tab its row goes to. */
  onOpenBringIn(id: string, from: HTMLElement): void;
  /** Opens the Notion window: to connect with another token, or to follow a run going on. */
  onOpenNotion?: (arrival?: NotionImportArrival) => void;
  /** A run again began from a row: it goes on under "N개 진행 중". */
  onRunStarted?: () => void;
  records: ImportRecords;
  session: Session;
  view: "running" | "completed";
  workspaceId: string;
}) {
  const { t } = useTranslation("importDialog");
  const [rerunning, setRerunning] = useState<Record<string, boolean>>({});
  // A run again that could not start, said under its row.
  const [rerunFailed, setRerunFailed] = useState<Record<string, string>>({});
  const running = view === "running";
  async function rerun(migration: NativeNotionMigration) {
    setRerunning((current) => ({ ...current, [migration.id]: true }));
    setRerunFailed((current) => ({ ...current, [migration.id]: "" }));
    try {
      const plan = await api.notionMigrationPlan(session, workspaceId, migration.id);
      const started = await api.runNotionMigration(session, workspaceId, migration.id, newId(), plan.revision);
      // The server's migration as it stands: an answer leaves a false or a 0
      // out (scripts/wire-field-tag.mjs), so the last run's end isn't kept.
      records.putMigration(started);
      onRunStarted?.();
    } catch (caught) {
      setRerunFailed((current) => ({ ...current, [migration.id]: productErrorMessage(caught, "workspaceImport.status") }));
    } finally {
      setRerunning((current) => ({ ...current, [migration.id]: false }));
    }
  }
  // A failed read of the imports or the migrations, said in the list's place
  // with a way to read again, never as no history (2026-11-20: a failed
  // migrations read left only the imports, or "기록 없음").
  if (records.readFailed) return (
    <div className={historyStyles.empty} data-error>
      <ReadFailed message={settingsErrorMessage(records.readFailed, t("history.loadFailed"))} onRetry={records.readAgainNow} />
    </div>
  );
  if (!records.jobs || !records.migrations) return <p className={historyStyles.empty} role="status">{t("history.loading")}</p>;
  // A row pressed to run again stays until the server's answer moves it.
  const migrations = running ? records.runningMigrations
    : records.migrations.filter((migration) => rerunning[migration.id] || endedMigrations([migration]).length > 0);
  const jobs = running ? records.runningJobs : records.jobs.filter((job) => FINISHED.has(job.status));
  const time = new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long", timeStyle: "short" });
  const shared = running ? bringIns?.going ?? [] : bringIns?.ended ?? [];
  const list = jobs.length === 0 && migrations.length === 0 && shared.length === 0
    ? (running ? null : <p className={historyStyles.empty} data-import-history-empty>{t("history.empty")}</p>)
    : (
      <ul className={historyStyles.list} data-import-history={view}>
        {bringIns && shared.length ? <BringInRows imports={shared} onOpen={onOpenBringIn} /> : null}
        {migrations.map((migration) => (
          // A run that ended says when it ended; a plan saved since doesn't
          // move it. One going on says when it began.
          <MigrationRow key={migration.id} migration={migration} rerunning={rerunning[migration.id] ?? false} rerunFailed={rerunFailed[migration.id] ?? ""} session={session}
            when={time.format(running ? migration.updatedAt : migration.runEndedAt || migration.updatedAt)}
            workspaceId={workspaceId} onRerun={() => void rerun(migration)} onChanged={records.refreshMoves} onOpenNotion={onOpenNotion} />
        ))}
        {jobs.map((job) => running ? <RunningJobRow key={job.id} job={job} session={session} when={time.format(job.created)} workspaceId={workspaceId} />
          : <EndedJobRow key={job.id} job={job} />)}
      </ul>
    );
  return running ? (
    <section className={historyStyles.running} data-import-running>
      <h3>{t("history.runningTitle")}</h3>
      {list}
    </section>
  ) : list;
}

/** A file import's name: a batch's, else its first page's, else its kind's. */
const jobTitle = (job: WorkspaceImportJob, kind: string) => (job.format === workspaceImportFormats.fileBatch && job.title)
  || job.rootPageTitle?.trim() || (job.rootPageId ? activePersistentGeneratedLabels().untitled : kind);

/** A file import that ended, as a card: its kind, when and how it ended, and the page it made. */
function EndedJobRow({ job }: { job: WorkspaceImportJob }) {
  const { t } = useTranslation("importDialog");
  // How it ended is the one its window said: a batch with nothing in failed.
  const endedAs = workspaceImportEndedAs(job) ?? "failed";
  const kind = t(`history.formats.${job.format}`);
  // One whose files aren't all in says how many are; one with everything in has no count to give.
  const partly = job.format === workspaceImportFormats.fileBatch && job.processedItems < job.totalItems;
  return (
    <li className={`${historyStyles.row} ${historyStyles.jobCard}`} data-import-history-job={endedAs}>
      <span className={`${historyStyles.main} ${historyStyles.named}`}>
        <strong>{jobTitle(job, kind)}</strong>
        <span>{sentenceWithTime((time) => t(`history.ended.${endedAs}`, { kind, time }), relativeAgoLabel(new Date(job.updated).toISOString()))}
          {partly ? ` · ${t("job.items", { count: job.totalItems, processed: countText(job.processedItems), total: countText(job.totalItems) })}` : ""}</span>
      </span>
      <span className={historyStyles.actions}>
        {endedAs === "completed" && job.rootPageId ? (
          <a className={`${styles.choose} ${historyStyles.open} ${historyStyles.openImported}`} href={pageHref(job.rootPageId)}>
            {t("history.openImported")}<ArrowUpRightIcon size="small" aria-hidden="true" />
          </a>
        ) : null}
      </span>
      {/* Why it ended unfinished and what to do, as its window says it
          (2026-11-20: an import whose page was deleted for good said
          only "실패" here, or "진행 중" for the page's 30 days); a
          batch with some of its files left out, how many and why. */}
      {endedAs === "failed" || workspaceImportBatchShortfall(job) ? <ImportFailureLine job={job} /> : null}
      {job.leftOut || job.missingFiles ? <span className={historyStyles.details}><ImportNotWholeLines job={job} /></span> : null}
    </li>
  );
}

/** A file import going on: its kind, when it began, how far it is, and a way to stop it. */
function RunningJobRow({ job, session, when, workspaceId }: { job: WorkspaceImportJob; session: Session; when: string; workspaceId: string }) {
  const { t } = useTranslation(["importDialog", "common"]);
  const [stopping, setStopping] = useState(false);
  async function stop() {
    setStopping(true);
    try {
      await api.cancelWorkspaceImport(session, workspaceId, job.id);
    } catch {
      // Too late, it is in its last step or ended: the next read says how,
      // and its last step says so where the button was (jobCancelLate.ts).
    } finally {
      setStopping(false);
    }
  }
  const items = workspaceImportJobItems(job);
  const kind = t(`importDialog:history.formats.${job.format}`);
  // Its last step is let finish: why, how long and what then, in the button's place.
  const late = workspaceImportCancelState(job);
  return (
    <li className={historyStyles.row} data-import-history-job="running">
      <span className={`${historyStyles.main} ${historyStyles.named}`}>
        <strong>{jobTitle(job, kind)}</strong>
        <span>{kind} · {workspaceImportJobHeading(job)} · {when}</span>
      </span>
      <span className={historyStyles.actions}>
        {workspaceImportIsCancellable(job) ? (
          <button type="button" className={`${styles.choose} ${historyStyles.open}`} data-import-history-job-cancel disabled={stopping}
            onClick={() => void stop()}>{t("common:actions.cancel")}</button>
        ) : null}
      </span>
      {items ? <span className={historyStyles.details}><small data-import-history-job-count>{items}</small></span> : null}
      {late?.finishing ? <span className={historyStyles.details}><WorkspaceImportCancelLate job={job} /></span> : null}
    </li>
  );
}

/** A migration with a run behind it: how it stands, why it stopped, what it left out. */
function MigrationRow({ migration, onChanged, onOpenNotion, onRerun, rerunFailed, rerunning, session, when, workspaceId }: {
  migration: NativeNotionMigration;
  onOpenNotion?: (arrival?: NotionImportArrival) => void;
  onChanged(): void;
  onRerun(): void;
  /** Why its run again could not start, under it. */
  rerunFailed: string;
  rerunning: boolean;
  session: Session;
  when: string;
  workspaceId: string;
}) {
  const { t } = useTranslation("importDialog");
  const [job, setJob] = useState<NativeNotionImportJob | null>(null);
  const [planRevision, setPlanRevision] = useState(0);
  // How long the next run takes and what it redoes, said before its press:
  // the longer end the server reckons from how long the run before took
  // (notion_migration_estimate_took.go), in hours and minutes.
  const [againMinutes, setAgainMinutes] = useState(0);
  const [acting, setActing] = useState(false);
  const running = rerunning || migration.runState === "running";
  // A run going on says how far it is and can be stopped here, as in its
  // window (2026-11-06: the row said only "다시 가져오는 중…" for half an hour).
  useEffect(() => {
    if (!migration.importJobId) return;
    const controller = new AbortController();
    const stop = readAndFollow(notionImportJobTopic(session.user.id, migration.importJobId), 3000, migration.runState === "running",
      () => api.notionImportJob(session, workspaceId, migration.importJobId, { signal: controller.signal }),
      (value) => { if (value && typeof value === "object") setJob(value as NativeNotionImportJob); });
    return () => {
      stop();
      controller.abort();
    };
  }, [migration.importJobId, migration.runState, session, workspaceId]);
  // A plan an agent changed since the last run is said before the next one.
  useEffect(() => {
    if (running || migration.source) return;
    const controller = new AbortController();
    api.notionMigrationPlan(session, workspaceId, migration.id, { signal: controller.signal })
      .then((plan) => {
        setPlanRevision(plan.revision);
        setAgainMinutes(plan.estimate?.maxMinutes ?? 0);
      })
      .catch(() => undefined);
    return () => controller.abort();
  }, [migration.id, migration.source, running, session, workspaceId]);
  const stopped = !running && migration.runState === "failed";
  const canceled = stopped && job?.status === nativeNotionImportStatuses.canceled;
  const planChanged = !running && planRevision > migration.runPlanRevision && migration.runPlanRevision > 0;
  // A stopped run goes on where it stopped; otherwise one done (or canceled)
  // runs again from the start, but another tool's, from its card.
  const resumeShown = stopped && !canceled && Boolean(job);
  const rerunShown = !resumeShown && !migration.source && !running;
  // A run that never ended done is the first one, not one again (2026-11-06:
  // a first migration retried after it stopped said "다시 가져오는 중…").
  const status = running ? t(migration.everDone ? "history.rerunning" : "migration.running") : canceled ? t("history.status.cancelled") : stopped ? t("history.status.failed") : t("history.status.completed");
  // A run going on says what it is doing and how far, as its Notion window
  // (2026-11-07: "12971개 중 12971개" stood an hour while the comments came);
  // the last run's job, until the new one is read, says nothing.
  const going = job?.status === nativeNotionImportStatuses.queued || job?.status === nativeNotionImportStatuses.running;
  const progress = running && job && going ? notionMigrationRunProgress(t, job, moveSourceName(migration)) : null;
  const report = migration.runReport;
  const comments = running || migration.runState !== "done" ? ""
    : report.commentsUnavailable ? (migration.source ? "" : t("migration.commentsUnavailable"))
    : report.commentsUnreadable > 0 ? t("migration.commentsUnreadable", { count: report.commentsUnreadable }) : "";
  async function act(call: () => Promise<NativeNotionImportJob>) {
    setActing(true);
    try {
      setJob(await call());
    } catch {
      // The next read says how it stands.
    } finally {
      setActing(false);
      onChanged();
    }
  }
  return (
    <li className={historyStyles.row} data-import-history-migration={running ? "running" : stopped ? "stopped" : "done"}>
      <span className={`${historyStyles.main} ${historyStyles.named}`}>
        <strong>{migration.roots[0]?.title?.trim() || t("history.migration")}{migration.roots.length > 1 ? ` ${t("history.rootsMore", { count: migration.roots.length - 1 })}` : ""}</strong>
        <span>{migration.source ? t("history.toolMigration", { name: moveSourceName(migration) }) : t("history.migration")} · {status} · {when}</span>
      </span>
      <span className={historyStyles.actions}>
        {/* A run going on opens its window, as its card on "둘러보기";
            another tool's has its own window, from its card. */}
        {running && !migration.source && onOpenNotion ? (
          <button type="button" className={`${styles.choose} ${historyStyles.open}`} data-import-history-progress-open
            onClick={() => onOpenNotion?.()}>{t("progressView.open")}</button>
        ) : null}
        {/* Stopping keeps its place for the whole run, and can be pressed
            while the run's job takes it: not before the new run's job is
            read, nor while it publishes (2026-11-13: it came and went under
            the pointer, and "진행 보기" moved onto where it had been). */}
        {running ? (
          <button type="button" className={`${styles.choose} ${historyStyles.open}`} data-import-history-cancel
            disabled={acting || !going || !job?.canCancel}
            onClick={() => { if (job) void act(() => api.cancelNotionImportJob(session, workspaceId, job.id)); }}>{job ? notionImportStopLabel(t, job) : t("cancelImport")}</button>
        ) : null}
        {/* A token Notion no longer takes is replaced where its message says,
            and the run goes on through the new connection (2026-11-06: the row
            said to connect again and gave no way to). */}
        {stopped && !canceled && job?.errorCode === nativeNotionImportErrorCodes.tokenRejected && onOpenNotion ? (
          <button type="button" className={`${styles.choose} ${historyStyles.open}`} data-import-history-connect
            onClick={() => onOpenNotion?.("token")}>{t("useAnotherToken")}</button>
        ) : null}
        {/* A run that failed goes on where it stopped, as its message says. */}
        {resumeShown && job ? (
          <button type="button" className={`${styles.choose} ${historyStyles.open}`} data-import-history-retry disabled={acting}
            onClick={() => void act(() => api.retryNotionImportJob(session, workspaceId, job.id))}>{t("retry")}</button>
        ) : migration.source || running ? null : (
          // A run going on shows how to stop it, not one that can't start
          // (2026-11-06: the disabled button looked like a live link).
          <button type="button" className={`${styles.choose} ${historyStyles.open}`} data-import-history-rerun
            onClick={onRerun}>{stopped && !migration.everDone ? t("migration.runAgain") : t("history.rerun")}</button>
        )}
        {/* The last run's report and top page stay through a run again; a
            first run's come when it is done, not while it runs. */}
        {migration.runReport.reportPageId && (!running || migration.everDone) ? (
          <a className={`${styles.choose} ${historyStyles.open}`} href={pageHref(migration.runReport.reportPageId)} data-import-history-report>{t("history.report")}</a>
        ) : null}
        {migration.importTopPageId && (running ? migration.everDone : !(stopped && !migration.everDone)) ? (
          <a className={`${styles.choose} ${historyStyles.open}`} href={pageHref(migration.importTopPageId)}>{t("history.open")}</a>
        ) : null}
      </span>
      {/* What the run is doing and what it left say so under the name and
          the buttons, across the row, so their changing length never moves
          a button (2026-11-13: the progress line breaking in two moved them). */}
      <span className={historyStyles.details}>
        {progress ? <NotionMigrationTimeLeft text={progress.left} /> : null}
        {progress ? (
          <small data-import-history-progress={progress.stage}>{progress.count ? `${progress.phase} · ${progress.count}` : progress.phase}</small>
        ) : null}
        {progress?.leftWhy ? <small data-notion-migration-left-why>{progress.leftWhy}</small> : null}
        {/* Past the point where it stops, its greyed stop button says why,
            how long and what then here (jobCancelLate.ts). */}
        {running && going && job && notionImportCancelState(job)?.finishing ? (
          <small role="status" data-job-cancel-late="finishing">{jobCancelLateText(t, "notionImport", notionImportCancelState(job)!)}</small>
        ) : null}
        {rerunFailed ? <small className={historyStyles.failed} role="alert" data-import-history-rerun-failed>{rerunFailed}</small> : null}
        {planChanged ? <small data-import-history-plan-changed>{t("history.planChanged")}</small> : null}
        {/* Its press starts the run at once, so how long it takes and what it
            redoes are said before it, as its window and the agent say them
            (2026-11-16: the row's button started a run of an hour unsaid) —
            within a minute as the server's sentence says a run that short. */}
        {rerunShown && againMinutes > 0 ? (
          <small data-import-history-rerun-lead>{notionMigrationTakesText(t, againMinutes)}</small>
        ) : null}
        {/* The step it stopped at, why, and what trying again does. */}
        {stopped && !canceled && job ? <NotionMigrationStopLines compact job={job} migration={migration} source={moveSourceName(migration)} /> : null}
        {/* Comments a finished run left in Notion, as its window and report say
            (2026-11-13: a run that skipped most blocks' comments said only "완료"). */}
        {comments ? <small data-import-history-comments-left>{comments}</small> : null}
        {/* A run again that ended says what it made new, changed and left as it was. */}
        {!running && migration.runState === "done" && notionMigrationTallyAgain(report.tally) ? (
          <small data-import-history-tally>{notionMigrationTallyText(t, report.tally)}</small>
        ) : null}
        {/* Files Notion no longer gave, with not to delete the originals
            meanwhile and copying them again once restored, as its window has
            it: told to wait there, a person who closed the window comes back
            to this row. */}
        {running ? null : <NotionMigrationOmittedFiles row migration={migration} onCopied={onChanged} session={session} workspaceId={workspaceId} />}
        {/* The Notion people it kept by their Notion name are mapped to
            members under Settings › People, and the row goes there
            (2026-11-19: told "later in Settings' import", a person found
            only this row's buttons here). */}
        {!running && migration.runState === "done" && report.peopleKept > 0 ? (
          <small data-import-history-people-kept>
            {t("history.peopleKept", { count: report.peopleKept })}{sentenceGap(t("history.peopleKept", { count: report.peopleKept }))}
            <button type="button" className={styles.choose} data-import-history-people-open
              onClick={() => requestSettingsWindow({ section: "people", part: IMPORTED_PEOPLE_PART })}>{t("history.peopleKeptOpen")}</button>
          </small>
        ) : null}
        {/* Those its plan invites the workspace had no room for, or whom a
            rule keeps out: how many, and what lets them in — the move ended
            without them, and importing again goes on from them. */}
        {!running && migration.runState === "done" && (report.peopleNotInvited ?? 0) > 0 ? (
          <small data-import-history-people-not-invited>
            {t("history.peopleNotInvited", { count: report.peopleNotInvited })}{sentenceGap(t("history.peopleNotInvited", { count: report.peopleNotInvited }))}
            <button type="button" className={styles.choose} data-import-history-members-open
              onClick={() => requestSettingsWindow({ section: "people" })}>{t("history.peopleNotInvitedOpen")}</button>
          </small>
        ) : null}
        {!running && migration.runState === "done" && (report.peopleInviteRefused ?? 0) > 0 ? (
          <small data-import-history-people-refused>{t("history.peopleInviteRefused", { count: report.peopleInviteRefused })}</small>
        ) : null}
        {/* Invited isn't mailed: past the limits on invitation mail the rest go in turn, said until the last has, and a
            server that sends no mail sends none; the links to hand on are with the waiting invitations. */}
        {!running && migration.runState === "done" && (report.peopleMailLater ?? 0) > 0 && (report.peopleMailLaterUntil ?? 0) > Date.now() ? (
          <PeopleMailLine text={t("history.peopleMailLater", { count: report.peopleMailLater, ...inviteMailTime(report.peopleMailLaterUntil ?? 0) })} />
        ) : null}
        {!running && migration.runState === "done" && (report.peopleMailUnsent ?? 0) > 0 ? (
          <PeopleMailLine text={t("history.peopleMailUnsent", { count: report.peopleMailUnsent })} />
        ) : null}
        {!running && migration.runState === "done" ? <ImportEnded ended={migration.ended} tool={moveSourceName(migration)} /> : null}
        {/* Another tool's next state comes as a new bundle, from its card. */}
        {migration.source && !running ? <small>{t(bundleSourceWord(migration.sourceTool, "importAgain"), { name: moveSourceName(migration) })}</small> : null}
      </span>
      {/* A canceled run's are not in the report; its window says what it left. */}
      {!running && !canceled && job && (job.report.notGivenIssues ?? 0) + job.report.blockIssues + job.report.propertyIssues + job.report.viewIssues > 0 ? (
        <div className={historyStyles.issues}><NotionImportNotGiven job={job} /><NotionImportBlockIssues job={job} source={moveSourceName(migration)} /></div>
      ) : null}
    </li>
  );
}

/** A line on the mail of those a move invited, with the way to their invitations. */
function PeopleMailLine({ text }: { text: string }) {
  const { t } = useTranslation("importDialog");
  return <small data-import-history-people-mail>
    {text}{sentenceGap(text)}
    <button type="button" className={styles.choose} data-import-history-members-open
      onClick={() => requestSettingsWindow({ section: "people" })}>{t("history.peopleNotInvitedOpen")}</button>
  </small>;
}
