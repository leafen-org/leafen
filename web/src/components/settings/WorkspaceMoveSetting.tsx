import { useCallback, useEffect, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { displayDateTime } from "@/lib/displayDate";
import { followAcrossTabs, tellTabs } from "@/lib/followAcrossTabs";
import { countText } from "@/lib/i18n";
import { productErrorKnownCause, productErrorMessage } from "@/lib/productErrorPresentation";
import { openMovedWorkspace } from "@/lib/movedWorkspace";
import { onWorkspacesChanged } from "@/lib/workspacesChangedEvents";
import type { Session, Workspace } from "@/types";
import {
  workspaceMoveErrorCodes,
  type WorkspaceMoveCheck,
  type WorkspaceMoveIn,
  type WorkspaceMoveOut,
} from "@/workspaceMoveApi";
import { workspaceImportErrorCodes } from "@/workspaceImportWire.generated";
import { styles } from "./workspaceSettingsOverviewStyles";
import move from "./WorkspaceMoveSetting.module.css";
import { ChangedPages, moveWhere, WorkspaceMoveWhere } from "./WorkspaceMoveWhere";
import { WorkspaceMoveCounted } from "./WorkspaceMoveCounted";
import { WorkspaceMoveWaits } from "./WorkspaceMoveWaits";
import { movePublicText, offeredPairs, pairsAskedAgain, WorkspaceMoveConfirm, WorkspaceMovePeople, WorkspaceMoveSteps, type WorkspaceMovePairs } from "./WorkspaceMovePeople";
import { WorkspaceMovedFollowUp } from "./WorkspaceMovedFollowUp";
import { useMoveKeptInSight } from "./moveKeptInSight";
import { useCopyNotice } from "@/lib/copyNotice";
import { ReadFailed } from "@/components/ReadFailed";

// While a move runs, its state is read again this often.
const STATUS_MS = 2000;

type Translate = (key: string, options?: Record<string, unknown>) => string;

/**
 * Moving this workspace to another Leafen server, or one here: the new
 * workspace's owner makes a
 * code there; here its owner checks it, pairs the workspace's people with the
 * accounts there (the same email offered, and who made the code to whoever
 * moves it), and moves, asked once — the workspace stops
 * taking changes, its pages, files and comments go, and the counts on both
 * sides are shown. A matched person's private pages go to their account there;
 * an unmatched person's stay here. Leafen copies; the person's outside agent may guide it.
 */
export function WorkspaceMoveSetting({ session, workspace, only }: {
  session: Session;
  workspace: Workspace;
  /** The person has no other workspace here, and can't delete this one until they do. */
  only: boolean;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const copy = useCopyNotice();
  const [moveIn, setMoveIn] = useState<WorkspaceMoveIn | null>(null);
  const [moveOut, setMoveOut] = useState<WorkspaceMoveOut | null>(null);
  const [pasted, setPasted] = useState("");
  const [check, setCheck] = useState<WorkspaceMoveCheck | null>(null);
  const [pairs, setPairs] = useState<WorkspaceMovePairs>({});
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useAttemptNotice<string>(pasted);
  const mounted = useRef(true);
  const part = useRef<HTMLElement>(null);
  const { look, keep } = useMoveKeptInSight(part, [moveOut?.state, moveOut?.step, moveIn?.state, moveIn?.jobStatus].join(" "));

  // Either move's state that could not be read: the part says so with a way to read again.
  const [readFailed, setReadFailed] = useState(false);
  const load = useCallback((signal?: AbortSignal) => {
    const failed = () => { if (mounted.current && !signal?.aborted) setReadFailed(true); };
    api.workspaceMoveIn(session, workspace.id, signal).then((value) => { if (mounted.current) (keep(look()), setMoveIn(value)); }, failed);
    api.workspaceMoveOut(session, workspace.id, signal).then((value) => { if (mounted.current) (keep(look()), setMoveOut(value)); }, failed);
  }, [keep, look, session, workspace.id]);

  useEffect(() => {
    mounted.current = true;
    const controller = new AbortController();
    load(controller.signal);
    // Begun, waiting, ended or called back elsewhere — another window, the owner's agent —, it shows here too.
    const stopHearing = onWorkspacesChanged(() => load(controller.signal));
    return () => { mounted.current = false; stopHearing(); controller.abort(); };
  }, [load]);

  const sending = moveOut?.state === "sending";
  const receiving = moveIn?.state === "waiting" || moveIn?.state === "receiving"
    || (moveIn?.state === "importing" && moveIn.jobStatus !== "completed" && moveIn.jobStatus !== "failed") || moveIn?.undoing === true || moveIn?.unheard === true;
  // One of the person's tabs in sight asks for all of them, and a tab behind
  // asks nothing (followAcrossTabs).
  useEffect(() => {
    if (!sending && !receiving) return undefined;
    const controller = new AbortController();
    const topic = `workspace-move:${session.user.id}:${workspace.id}`;
    const stop = followAcrossTabs(topic, STATUS_MS, () => Promise.allSettled([
      api.workspaceMoveIn(session, workspace.id, controller.signal), api.workspaceMoveOut(session, workspace.id, controller.signal),
    ]).then(([moveIn, moveOut]) => tellTabs(topic, {
      moveIn: moveIn.status === "fulfilled" ? moveIn.value : undefined,
      moveOut: moveOut.status === "fulfilled" ? moveOut.value : undefined,
    })), (value) => {
      const told = value as { moveIn?: WorkspaceMoveIn; moveOut?: WorkspaceMoveOut } | undefined;
      if (!mounted.current || !told) return;
      keep(look());
      if (told.moveIn) setMoveIn(told.moveIn);
      if (told.moveOut) setMoveOut(told.moveOut);
    });
    return () => { controller.abort(); stop(); };
  }, [keep, look, sending, receiving, session, workspace.id]);

  async function act<T>(action: () => Promise<T>, apply: (value: T) => void) {
    // Whoever acts here is at it, however little of its rows shows; its button lets the keyboard go as it is pressed.
    const place = { ...look(), at: true };
    setBusy(true);
    setError("");
    try {
      const value = await action();
      if (mounted.current) (keep(place), apply(value));
    } catch (cause) {
      if (mounted.current) setError(moveMessage(cause, t));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  if (!moveIn || !moveOut) return readFailed ? (
    <section className={styles.section} aria-label={t("move.title")} data-workspace-move data-settings-part="move">
      <div className={styles.sectionTitle}>{t("move.title")}</div>
      <ReadFailed message={t("move.readFailed")} onRetry={() => { setReadFailed(false); load(); }} />
    </section>
  ) : null;
  const moved = moveOut.state === "moved";
  const empty = moveIn.state !== "none" || moveIn.pages === 0;
  // A move here that failed leaves nothing, and another can start: both ways stay open.
  const moveInFailed = moveIn.state === "importing" && (moveIn.jobStatus === "failed" || moveIn.jobStatus === "canceled" || moveIn.jobStatus === "cancelled");
  // One that stopped after its pages were in leaves them: only an empty workspace takes a move, so the next needs another.
  const moveInLeft = moveInFailed && moveIn.pages > 0;
  const where = moveWhere(moveOut);
  const say = (there: boolean) => void act(() => api.sayWorkspaceMoveWhere(session, workspace.id, there), setMoveOut);
  const sendForm = !moved && !sending && where !== "apart" && !moveIn.undoing && moveIn.pages > 0 && (moveIn.state === "none" || moveInFailed);
  // Where the words say to delete this workspace, what stands in the way of it.
  const deletes = only ? <span data-workspace-move-only>{t("move.onlyWorkspace")}</span> : null;
  const steps = <WorkspaceMoveSteps release={moveOut.release} />;
  const checkAgain = () => void act(() => api.checkWorkspaceMoveOut(session, workspace.id, pasted.trim()), (value) => {
    setPairs((chosen) => check ? pairsAskedAgain(check, value, chosen) : offeredPairs(value));
    setCheck(value);
  });

  return (
    <section ref={part} tabIndex={-1} className={`${styles.section} ${move.part}`} aria-label={t("move.title")} data-workspace-move data-settings-part="move">
      <div className={styles.sectionHeader}>
        <div>
          <div className={styles.sectionTitle}>{t("move.title")}</div>
          <div className={styles.organizationMeta}>{t("move.meta")}</div>
        </div>
      </div>

      {moved ? (
        <div className={styles.notice} data-tone="neutral" data-workspace-move-out="moved">
          <p>{t("move.moved", { address: moveOut.movedTo })}</p>
          {moveOut.report || !where ? <WorkspaceMoveCounted report={moveOut.report} /> : null}
          {moveOut.apart?.here.count ? <>
            <p>{t("move.changedHereStays")}</p>
            <ChangedPages kind="here" changed={moveOut.apart.here} />
          </> : null}
          {moveOut.public ? <p data-workspace-move-public>{movePublicText(t, "went", moveOut.public)}</p> : null}
          {where ? <WorkspaceMoveWhere move={moveOut} busy={busy} onSay={say} /> : <>
            <p>{t("move.movedHelp")} {deletes}</p>
            <div className={styles.sectionActions}>
              <button type="button" className={styles.primaryButton} onClick={() => openMovedWorkspace(moveOut.movedTo ?? "")} data-workspace-move-open>
                {t("move.openNew")}
              </button>
            </div>
          </>}
        </div>
      ) : where === "unheard" || where === "apart" ? (
        <WorkspaceMoveWhere move={moveOut} busy={busy} onSay={say} />
      ) : sending ? (
        <div className={styles.notice} data-tone="neutral" data-workspace-move-out="sending" role="status">
          <p>{t(`move.step.${moveOut.step || "export"}`, { address: moveOut.movedTo })}</p>
          {moveOut.step === "wait" ? <>
            <WorkspaceMoveWaits waits={moveOut.waits} />
            <div className={styles.sectionActions}>
              <button type="button" className={styles.secondaryButton} disabled={busy} data-workspace-move-cancel
                onClick={() => void act(() => api.cancelWorkspaceMoveOut(session, workspace.id), setMoveOut)}>
                {t("move.cancel")}
              </button>
            </div>
          </> : null}
        </div>
      ) : sendForm ? (
        <div className={`${styles.securityRow} ${move.row}`} data-workspace-move-out={moveOut.state}>
          <div className={styles.securityInstruction}>
            <strong>{t("move.outTitle")}</strong>
            {where ? <WorkspaceMoveWhere move={moveOut} busy={busy} onSay={say}>{steps}</WorkspaceMoveWhere>
              : moveOut.step === "kept" ? <><span>{t("move.kept", { address: moveOut.movedTo })}</span>{steps}</>
              : moveOut.state === "failed" ? <span className={styles.errorText}>
              {moveOut.errorCode === workspaceMoveErrorCodes.alreadyHere ? t("move.alreadyThere")
                : moveOut.errorCode === workspaceMoveErrorCodes.incomplete ? t("move.incomplete")
                : moveOut.errorCode === workspaceMoveErrorCodes.waited ? t("move.waited")
                : moveOut.errorCode === workspaceMoveErrorCodes.codeInvalid ? t("move.codeInvalid")
                : moveOut.errorCode === workspaceMoveErrorCodes.versionOlder ? t("move.versionOlder")
                : moveOut.errorCode === workspaceMoveErrorCodes.notPublic ? t("move.notPublic")
                : moveOut.errorCode === workspaceImportErrorCodes.invalid ? t("move.unreadable") : failedMoveText(t("move.failed"), moveOut.errorCode)}
              <WorkspaceMoveWaits waits={moveOut.waits} />
              {moveOut.report ? <WorkspaceMoveCounted report={moveOut.report} /> : null}</span>
              : steps}
            <label className={`${styles.field} ${move.code}`}>
              <span>{t("move.codeLabel")}</span>
              <textarea rows={3} value={pasted} disabled={busy} placeholder="leafen-workspace-move-1:…" data-workspace-move-code
                onChange={(event) => { setPasted(event.target.value); setCheck(null); if (error) setError(""); }}
                {...(error === t("move.codeInvalid") || error === t("move.sameServer") ? { "aria-invalid": true as const, "aria-describedby": "workspace-move-error" } : {})} />
            </label>
            {error ? <div id="workspace-move-error" className={move.error} role="alert">{error}</div> : null}
            {check ? <WorkspaceMovePeople check={check} pairs={pairs} disabled={busy}
              onPair={(person, account) => setPairs((current) => ({ ...current, [person]: account }))} /> : null}
          </div>
          <div className={styles.sectionActions}>
            {check ? (
              <>
                <button type="button" className={styles.dangerButton} disabled={busy} data-workspace-move-start
                  onClick={() => { setError(""); setAsking(true); }}>
                  {t("move.start")}
                </button>
                <button type="button" className={styles.secondaryButton} disabled={busy} data-workspace-move-recheck onClick={checkAgain}>
                  {t("move.recheck")}
                </button>
                <button type="button" className={styles.secondaryButton} disabled={busy} onClick={() => setCheck(null)}>
                  {t("move.cancel")}
                </button>
              </>
            ) : (
              <button type="button" className={styles.secondaryButton} disabled={busy || !pasted.trim()} data-workspace-move-check
                onClick={checkAgain}>
                {t("move.check")}
              </button>
            )}
          </div>
          {check && asking ? (
            <WorkspaceMoveConfirm workspace={workspace.name || t("untitledWorkspace")} check={check} pairs={pairs} busy={busy} error={error ?? ""} onClose={() => setAsking(false)}
              onStart={() => void act(() => api.startWorkspaceMoveOut(session, workspace.id, pasted.trim(), pairs), (value) => {
                setAsking(false); setMoveOut(value); setCheck(null); setPasted("");
              })} />
          ) : null}
        </div>
      ) : null}

      {error && !sendForm ? <div id="workspace-move-error" className={move.error} role="alert">{error}</div> : null}
      {!moved && !sending && !empty ? (
        <div className={`${styles.securityRow} ${move.row}`} data-workspace-move-in="not-empty">
          <div className={styles.securityInstruction}>
            <strong>{t("move.inTitle")}</strong>
            <span role={moveIn.undoing ? "status" : undefined}>{t(moveIn.undoing ? "move.inUndoing" : "move.inNeedsEmpty")}</span>
          </div>
        </div>
      ) : null}

      {moveIn.moved ? <WorkspaceMovedFollowUp session={session} workspaceId={workspace.id} moved={moveIn.moved} /> : null}

      {!moved && !sending && empty ? (
        <div className={`${styles.securityRow} ${move.row}`} data-workspace-move-in={moveIn.state}>
          <div className={styles.securityInstruction}>
            <strong>{t("move.inTitle")}</strong>
            {moveIn.state === "waiting" ? (
              <>
                <label className={`${styles.field} ${move.code}`}>
                  <span>{t("move.inCodeLabel")}</span>
                  <textarea readOnly rows={3} value={moveIn.code ?? ""} onFocus={(event) => event.currentTarget.select()} data-workspace-move-in-code />
                </label>
                {moveIn.comes ? <span role="status" data-workspace-move-in-comes>{t("move.inComes")}</span> : null}
                <span>{t("move.inCodeHelp", { time: formatTime(moveIn.expiresAt ?? "") })}</span>
                <span data-workspace-move-in-invite>{t("move.inInvite")}</span>
                <span>{t("move.inOlder")}</span>
              </>
            ) : moveIn.state === "receiving" || (moveIn.state === "importing" && moveIn.jobStatus !== "completed") ? (
              <span role="status">{!moveInFailed ? t(moveIn.keptThere ? "move.inKeptUnseen" : moveIn.unasked ? "move.inUnasked" : "move.receiving")
                : moveInLeft ? t("move.inLeft")
                : moveIn.errorCode === workspaceMoveErrorCodes.alreadyHere ? t("move.alreadyHere")
                : moveIn.errorCode === workspaceImportErrorCodes.invalid ? t("move.inUnreadable") : failedMoveText(t("move.inFailed"), moveIn.errorCode)} {moveInLeft ? deletes : null}</span>
            ) : moveIn.state === "importing" ? <>
              <span>{t("move.movedIn", { pages: countText(moveIn.pages), files: countText(moveIn.files), comments: countText(moveIn.comments),
                pagesText: t("move.movedInPages", { count: moveIn.pages }), filesText: t("move.movedInFiles", { count: moveIn.files }),
                commentsText: t("move.movedInComments", { count: moveIn.comments }) })}</span>
              {moveIn.unheard || moveIn.keptThere ? <span role="status" data-workspace-move-in-unheard>
                {t(moveIn.short ? "move.inShort" : moveIn.keptThere ? "move.inKeptThere" : "move.inUnheard", { address: moveIn.from })}
                {moveIn.short || moveIn.keptThere ? <> {deletes}</> : null}</span> : null}
            </> : (
              <><span>{t("move.inHelp")}</span><span data-workspace-move-in-invite>{t("move.inInvite")}</span><span>{t("move.inOlder")}</span></>
            )}
          </div>
          <div className={styles.sectionActions}>
            {moveIn.state === "waiting" ? (
              <>
                <button type="button" className={styles.secondaryButton} onClick={() => void copy(moveIn.code ?? "")}>
                  {t("move.copy")}
                </button>
                <button type="button" className={styles.secondaryButton} disabled={busy} data-workspace-move-in-close
                  onClick={() => void act(() => api.closeWorkspaceMoveIn(session, workspace.id), setMoveIn)}>
                  {t("move.cancel")}
                </button>
              </>
            ) : moveIn.unasked && !moveInFailed ? (
              <button type="button" className={styles.secondaryButton} disabled={busy} data-workspace-move-in-close
                onClick={() => void act(() => api.closeWorkspaceMoveIn(session, workspace.id), setMoveIn)}>
                {t("move.cancel")}
              </button>
            ) : moveIn.state === "none" || (moveInFailed && !moveInLeft) ? (
              <button type="button" className={styles.secondaryButton} disabled={busy} data-workspace-move-in-open
                onClick={() => void act(() => api.openWorkspaceMoveIn(session, workspace.id), setMoveIn)}>
                {t("move.inOpen")}
              </button>
            ) : null}
          </div>
        </div>
      ) : null}
    </section>
  );
}

function formatTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : displayDateTime(date);
}

/** What stopped a move, after what it means for the workspace, when the server says. */
function failedMoveText(what: string, code?: string) {
  const known = code && code !== workspaceMoveErrorCodes.failed ? productErrorKnownCause(code, "workspaceImport.job") : "";
  return known ? `${what} ${known}` : what;
}

function moveMessage(error: unknown, t: Translate) {
  if (error instanceof LeafenApiError) {
    if (error.code === workspaceMoveErrorCodes.codeInvalid) return t("move.codeInvalid");
    if (error.code === workspaceMoveErrorCodes.sameServer) return t("move.sameServer");
    if (error.code === workspaceMoveErrorCodes.notEmpty) return t("move.notEmpty");
    if (error.code === workspaceMoveErrorCodes.versionOlder) return t("move.versionOlder");
    if (error.code === workspaceMoveErrorCodes.notPublic) return t("move.notPublic");
    if (error.code === workspaceMoveErrorCodes.failed) return t("move.requestFailed");
  }
  return productErrorMessage(error, "workspace.settings.update");
}
