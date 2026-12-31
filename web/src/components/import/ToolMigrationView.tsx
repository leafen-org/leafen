import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { notionImportFailure, notionImportFailureText, notionRequestFailureText } from "@/lib/notionImportFailure";
import { errorField } from "@/lib/errorField";
import { moveSourceName } from "@/lib/moveSourceName";
import { durableJobUnreachable } from "@/lib/durableJobPolling";
import { userErrorText } from "@/lib/settingsErrors";

import { api } from "../../api";
import type { BundleSource } from "../../bundleSourcesApi";
import { newId } from "../../lib/ids";
import { pageHref } from "../../lib/navigation";
import type { NativeNotionImportJob, NativeNotionImportRoot, NativeNotionMigration } from "../../notionImportWire.generated";
import type { Session } from "../../types";
import { MigrationReconnecting, NotionMigrationApprove, NotionMigrationDraftView } from "./NotionMigrationDraftView";
import { NotionImportBlockIssues } from "./NotionImportBlockIssues";
import { ImportEnded } from "./ImportLeftOutKinds";
import { MigrationOverwritten } from "./MigrationOverwritten";
import { NotionMigrationMoved } from "./NotionMigrationMoved";
import { NotionMigrationRenamed } from "./NotionMigrationRenamed";
import { notionMigrationTallyAgain, notionMigrationTallyText } from "@/lib/notionMigrationProgress";
import { UploadProgressBar } from "./UploadProgressBar";
import { bundleRootsNotMoved, readBundleRoots, ToolBundleRoots } from "./ToolBundleRoots";
import { useNotionMigrationDraft } from "./useNotionMigrationDraft";
import styles from "./ImportDialog.module.css";
import toolWindow from "./ToolImportWindow.module.css";
import { joinSentences } from "@/lib/sentenceGap";

// The migration of a tool's bundle, once Leafen has it: its top page — or
// the top pages and databases chosen, all of them until the person leaves
// one out, as databases that relate to each other move together — handed to
// an agent that plans the move with the person, as from Notion — moves go
// only through agents — or, for a tool moved before, the plan agreed then
// run again on the new bundle, with what else of its top the person adds.
// `onDone` says the run is over.

const pollMs = 1500;

export function ToolMigrationView({ source, earlier, session, workspaceId, onDone }: {
  source: BundleSource;
  earlier: NativeNotionMigration | null;
  session: Session;
  workspaceId: string;
  onDone(): void;
}) {
  return earlier
    ? <ToolMigrationMore source={source} migration={earlier} session={session} workspaceId={workspaceId} onDone={onDone} />
    : <ToolMigrationFirst source={source} session={session} workspaceId={workspaceId} onDone={onDone} />;
}

/**
 * A move run again: what the bundle has at its top that the move doesn't
 * take — left out the first time, or new in it — is offered before the run,
 * none of it chosen; with nothing of the kind, or its top unread, it runs at once.
 */
function ToolMigrationMore({ source, migration, session, workspaceId, onDone }: {
  source: BundleSource; migration: NativeNotionMigration; session: Session; workspaceId: string; onDone(): void;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const [more, setMore] = useState<NativeNotionImportRoot[] | null>(null);
  const [leftOut, setLeftOut] = useState<ReadonlySet<string>>(() => new Set());
  const [added, setAdded] = useState<NativeNotionImportRoot[] | null>(null);
  const sessionRef = useRef(session);
  sessionRef.current = session;
  useEffect(() => {
    const controller = new AbortController();
    const offer = (roots: NativeNotionImportRoot[]) => {
      if (controller.signal.aborted) return;
      setLeftOut(new Set(roots.map((root) => root.id)));
      setMore(roots);
      if (roots.length === 0) setAdded([]);
    };
    readBundleRoots(sessionRef.current, workspaceId, source.connectionId, controller.signal)
      .then((roots) => offer(bundleRootsNotMoved(roots, migration.roots)), () => offer([]));
    return () => controller.abort();
  }, [migration.roots, source.connectionId, workspaceId]);
  if (added) return <ToolMigrationAgain migration={migration} added={added} session={session} workspaceId={workspaceId} onDone={onDone} />;
  if (!more) return <div className={styles.jobPanel} role="status"><strong>{t("importDialog:migration.reading")}</strong></div>;
  return <ToolBundleRoots roots={more} legend={t("importDialog:tools.moreRoots")} leftOut={leftOut} optional onLeftOut={setLeftOut} onNext={setAdded} />;
}

function ToolMigrationFirst({ source, session, workspaceId, onDone }: {
  source: BundleSource; session: Session; workspaceId: string; onDone(): void;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const [roots, setRoots] = useState<NativeNotionImportRoot[] | null>(null);
  // The roots left out of the list, and the ones moving once it is agreed.
  const [leftOut, setLeftOut] = useState<ReadonlySet<string>>(() => new Set());
  const [chosen, setChosen] = useState<NativeNotionImportRoot[]>([]);
  const [failed, setFailed] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    readBundleRoots(session, workspaceId, source.connectionId, controller.signal)
      .then((read) => {
        setRoots(read);
        if (read.length === 1) setChosen(read);
      })
      .catch((error: unknown) => { if (!controller.signal.aborted) setFailed(notionRequestFailureText(t, error, t("importDialog:cantScanRoots"), true)); });
    return () => controller.abort();
  }, [session, source.connectionId, t, workspaceId]);
  const picked = chosen.length > 0;
  const draft = useNotionMigrationDraft({
    active: picked, connectionId: source.connectionId, follow: true, pick: null, roots: chosen, session, workspaceId, onResume: () => undefined,
  });
  const { start } = draft;
  const begun = useRef(false);
  useEffect(() => {
    if (!picked || begun.current) return;
    begun.current = true;
    void start();
  }, [picked, start]);
  const done = draft.migration?.runState === "done";
  useEffect(() => { if (done) onDone(); }, [done, onDone]);

  if (failed) return <div className={styles.serverStatus} role="alert" data-error>{failed}</div>;
  if (!roots) return <div className={styles.jobPanel} role="status"><strong>{t("importDialog:migration.reading")}</strong></div>;
  if (!picked) {
    // A bundle with more than one at its top: the person picks what moves, as from Notion.
    return <ToolBundleRoots roots={roots} legend={t("importDialog:wizard.chooseRoots")} leftOut={leftOut} onLeftOut={setLeftOut} onNext={setChosen} />;
  }
  // The draft's "가져오기" keeps to the window's foot, as in the Notion window.
  return (
    <>
      <NotionMigrationDraftView draft={draft} session={session} workspaceId={workspaceId} />
      <footer className={toolWindow.foot}><NotionMigrationApprove draft={draft} /></footer>
    </>
  );
}

function ToolMigrationAgain({ migration: initial, added, session, workspaceId, onDone }: {
  migration: NativeNotionMigration; added: readonly NativeNotionImportRoot[]; session: Session; workspaceId: string; onDone(): void;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const [migration, setMigration] = useState(initial);
  const [ran, setRan] = useState(false);
  // The run's import, read once it ends: what it moved and what it left whole or not.
  const [job, setJob] = useState<NativeNotionImportJob | null>(null);
  const [error, setError] = useState("");
  const [reconnecting, setReconnecting] = useState(false);
  // The run is followed until it ends, through a session renewed meanwhile
  // and requests lost while the server is busy or away (2026-11-05: two runs
  // again under heavy load ended with the window still running).
  const sessionRef = useRef(session);
  sessionRef.current = session;
  const begun = useRef(false);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    const controller = new AbortController();
    const signal = controller.signal;
    const stopped = () => signal.aborted;
    const pause = (ms: number) => new Promise((resolve) => window.setTimeout(resolve, ms));
    const ask = async <T,>(call: (current: Session) => Promise<T>) => {
      for (let delay = pollMs; ; delay = Math.min(delay * 2, 5_000)) {
        try {
          const answer = await call(sessionRef.current);
          if (!stopped()) setReconnecting(false);
          return answer;
        } catch (caught) {
          if (stopped() || !durableJobUnreachable(caught)) throw caught;
          setReconnecting(true);
          await pause(delay);
        }
      }
    };
    void (async () => {
      // The new bundle is scanned as Notion's next state would be, then the
      // plan the person agreed to runs again.
      let current = await ask((now) => api.scanNotionMigration(now, workspaceId, initial.id));
      while (!stopped() && current.status === "scanning") {
        setMigration(current);
        setError("");
        setReconnecting(false);
        current = await ask((now) => api.scanNotionMigration(now, workspaceId, initial.id));
      }
      if (stopped()) return;
      const plan = await ask((now) => api.notionMigrationPlan(now, workspaceId, initial.id));
      const requestId = newId();
      current = await ask((now) => api.runNotionMigration(now, workspaceId, initial.id, requestId, plan.revision, added));
      while (!stopped() && current.runState === "running") {
        setMigration(current);
        setError("");
        setReconnecting(false);
        await pause(pollMs);
        current = await ask((now) => api.notionMigration(now, workspaceId, initial.id));
      }
      if (!stopped()) {
        setMigration(current);
        setError("");
        setReconnecting(false);
        const ended = current.importJobId ? await api.notionImportJob(sessionRef.current, workspaceId, current.importJobId).catch(() => null) : null;
        if (stopped()) return;
        setJob(ended);
        setRan(current.runState === "done");
        // A run whose import failed says why; running again goes on from what moved.
        if (current.runState === "failed") {
          const failure = notionImportFailure(t, ended, moveSourceName(current), current.sourceTool);
          setError(joinSentences([t("importDialog:migration.stopped"), failure.text, failure.reference]));
        }
      }
    })().catch((caught: unknown) => {
      if (stopped()) return;
      setReconnecting(false);
      // A run the server refuses says why and what to do, as a stopped run
      // does; only a read that failed says the state didn't read.
      const code = String(errorField(caught, "code") ?? "");
      setError(code.startsWith("LEAFEN_NOTION_MIGRATION_")
        ? joinSentences([t("importDialog:migration.stopped"), notionImportFailureText(t, code, moveSourceName(initial), initial.sourceTool)])
        : userErrorText(caught, t("importDialog:migration.readFailed")));
    });
    return () => controller.abort();
    // Once: a later session or language reads through the refs and t.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initial.id, workspaceId]);
  const done = ran;
  useEffect(() => { if (done) onDone(); }, [done, onDone]);
  const percent = useMemo(() => (migration.status === "scanning" ? 0 : done ? 100 : 50), [done, migration.status]);
  const tool = moveSourceName(migration);
  const report = migration.runReport;
  // Ended, it says what it brought, as a first run's window does: what moved,
  // what it made new, changed and left as it was, and its report; what it was
  // going to do is said only while it runs.
  return (
    <div className={styles.jobPanel} data-tool-migration-again={done ? "done" : "running"}>
      <strong>{done ? t("importDialog:migration.done") : t("importDialog:tools.again")}</strong>
      {!done ? (
        <UploadProgressBar className={styles.progressTrack} label={t("importDialog:tools.again")}
          progress={{ phase: migration.status === "scanning" ? "preparing" : "uploading", percent }} />
      ) : null}
      {!done ? <p>{t("importDialog:tools.againLead", { name: tool })}</p> : null}
      {done && job ? <NotionMigrationMoved report={report} job={job} source={tool} /> : null}
      {done ? <ImportEnded ended={migration.ended} tool={tool} /> : null}
      {done && notionMigrationTallyAgain(report.tally) ? <small data-notion-migration-tally>{notionMigrationTallyText(t, report.tally)}</small> : null}
      {done ? <MigrationOverwritten report={report} /> : null}
      {done ? <NotionMigrationRenamed report={report} /> : null}
      {done && report.filesSkipped > 0 ? <p>{t("importDialog:tools.filesSkipped", { count: report.filesSkipped })}</p> : null}
      {done && report.reportPageId ? (
        <a className={styles.secondary} href={pageHref(report.reportPageId)} data-notion-migration-report>
          {t("importDialog:migration.openReport")}
        </a>
      ) : null}
      {done && migration.importTopPageId ? (
        <a className={styles.primary} href={pageHref(migration.importTopPageId)} data-notion-migration-open>
          {t("importDialog:migration.open")}
        </a>
      ) : null}
      {done && job ? <NotionImportBlockIssues job={job} source={tool} /> : null}
      {error ? <div className={styles.serverStatus} role="alert" data-error>{error}</div> : null}
      {reconnecting ? <MigrationReconnecting /> : null}
    </div>
  );
}
