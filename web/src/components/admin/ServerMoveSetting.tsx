import { useCallback, useEffect, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import {
  administratorErrorCodes,
  type AdministratorServerMoveCounts as Counts,
  type AdministratorServerMoveIn as MoveIn,
  type AdministratorServerMoveOut as MoveOut,
  type AdministratorServerMoveServiceCount as ServiceCount,
} from "../../administratorWire.generated";
import { enterpriseLegalHoldErrorCodes } from "../../enterpriseLegalHoldWire.generated";
import { LeafenApiError } from "../../apiTransport";
import { followAcrossTabs, tellTabs } from "../../lib/followAcrossTabs";
import { countText } from "../../lib/i18n";
import { displayDateTime } from "@/lib/displayDate";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import { openMovedServer } from "../../lib/profileSwitch";
import { asSaved } from "../settings/settingsUnsaved";
import type { Session } from "../../types";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import { useCopyNotice } from "@/lib/copyNotice";
import { ReadFailed } from "../ReadFailed";
import { WorkspaceMoveWaits } from "../settings/WorkspaceMoveWaits";
import { useServiceDataName } from "./ServiceDataRestore";
import { joinSentences, together } from "@/lib/sentenceGap";
import { serverComputerContext } from "@/lib/serverComputer";
import { sureToKeepApart } from "./keepApart";
import { SettingField } from "./AdministratorSettingRows";
import { confirmServerChange } from "./ServerChangeWindow";

// While a move runs, its state is read again this often.
const STATUS_MS = 2000;
const COUNTS = ["people", "workspaces", "pages", "files", "edits"] as const satisfies readonly (keyof Counts)[];

type Translate = (key: string, options?: Record<string, unknown>) => string;

/**
 * Moving the whole server to another: on the new server, a code for an
 * hour; on this one, the code and
 * a confirmation, then this server finishes the work going on in it, stops taking changes, and its data —
 * people, pages, history, files, settings and the remote address — goes to
 * the new server, which starts again with it and shows what it counted
 * against what this one counted. Leafen copies; the person's outside agent
 * may guide it, the code put in here by the person.
 */
export function ServerMoveSetting({ session }: {
  session: Session;
}) {
  const { t } = useTranslation("serverConsole");
  const copy = useCopyNotice();
  const [moveIn, setMoveIn] = useState<MoveIn | null>(null);
  const [moveOut, setMoveOut] = useState<MoveOut | null>(null);
  const [pasted, setPasted] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useAttemptNotice<string>(pasted);
  // A server that replicates keeps itself apart under Continuous replication instead.
  // Whether a copy keeps in step, once read: "keep apart" waits for it.
  const [replicating, setReplicating] = useState<boolean | null>(null);
  const mounted = useRef(true);

  // Either move's state that could not be read: the part says so with a way to read again.
  const [readFailed, setReadFailed] = useState(false);
  const load = useCallback((signal?: AbortSignal) => {
    const failed = () => { if (mounted.current && !signal?.aborted) setReadFailed(true); };
    api.serverMoveIn(session, signal).then((value) => { if (mounted.current) setMoveIn(value); }, failed);
    api.serverMoveOut(session, signal).then((value) => { if (mounted.current) setMoveOut(value); }, failed);
    api.scheduledBackup(session, signal).then((value) => { if (mounted.current) setReplicating(value.schedule.replication.enabled); }, () => undefined);
  }, [session]);

  useEffect(() => {
    mounted.current = true;
    const controller = new AbortController();
    load(controller.signal);
    return () => { mounted.current = false; controller.abort(); };
  }, [load]);

  const moving = moveOut?.state === "waiting" || moveOut?.state === "copying" || moveOut?.state === "finishing";
  const receiving = moveIn?.state === "waiting" || moveIn?.state === "receiving" || moveIn?.state === "restoring";
  // A move under way is followed until it settles; the new server goes away
  // while it starts again. One of the person's tabs in sight asks for all of
  // them, and a tab behind asks nothing (followAcrossTabs).
  useEffect(() => {
    if (!moving && !receiving) return undefined;
    const controller = new AbortController();
    const topic = `server-move:${session.user.id}`;
    const stop = followAcrossTabs(topic, STATUS_MS, () => Promise.allSettled([
      api.serverMoveIn(session, controller.signal), api.serverMoveOut(session, controller.signal), api.scheduledBackup(session, controller.signal),
    ]).then(([moveIn, moveOut, backup]) => tellTabs(topic, {
      moveIn: moveIn.status === "fulfilled" ? moveIn.value : undefined,
      moveOut: moveOut.status === "fulfilled" ? moveOut.value : undefined,
      replicating: backup.status === "fulfilled" ? backup.value.schedule.replication.enabled : undefined,
    })), (value) => {
      const told = value as { moveIn?: MoveIn; moveOut?: MoveOut; replicating?: boolean } | undefined;
      if (!mounted.current || !told) return;
      if (told.moveIn) setMoveIn(told.moveIn);
      if (told.moveOut) setMoveOut(told.moveOut);
      if (told.replicating !== undefined) setReplicating(told.replicating);
    });
    return () => { controller.abort(); stop(); };
  }, [moving, receiving, session]);

  async function act<T>(action: () => Promise<T>, apply: (value: T) => void) {
    setBusy(true);
    setError("");
    try {
      const value = await action();
      if (mounted.current) apply(value);
    } catch (cause) {
      if (mounted.current) setError(moveMessage(cause, t));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  // Moving the whole server asks first in the common confirmation, which
  // says what follows, as every settings action that cannot be undone in
  // one step does; focus goes back to "이 서버 옮기기".
  async function startMove() {
    const code = pasted.trim();
    if (!await confirmServerChange({ title: t("serverMove.confirmQuestion"), body: t("serverMove.warning"),
      confirmLabel: t("serverMove.confirm") })) return;
    await act(() => api.startServerMoveOut(session, code), (value) => { setMoveOut(value); setPasted(""); });
  }

  async function keepApart() {
    if (await sureToKeepApart(t)) await act(() => api.keepServerApart(session), () => load());
  }

  if (!moveIn || !moveOut) return readFailed ? (
    <section className={styles.section} data-server-move data-settings-part="server-move">
      <div className={styles.sectionTitle}>{t("serverMove.title")}</div>
      <ReadFailed message={t("serverMove.readFailed")} onRetry={() => { setReadFailed(false); load(); }} />
    </section>
  ) : null;
  // What is wrong with the code pasted is said under its field.
  const codeError = error === t("serverMove.codeInvalid") || error === t("serverMove.sameServer") ? error : "";
  const errorLine = error && !codeError ? <div className={dataStyles.live} data-error="true" role="alert">{error}</div> : null;
  const movedAway = moveOut.state === "moved" || (moveOut.state === "none" && Boolean(moveOut.to));

  return (
    <section className={styles.section} aria-labelledby="administrator-server-move-title" data-server-move data-settings-part="server-move">
      <div id="administrator-server-move-title" className={styles.sectionTitle}>{t("serverMove.title")}</div>
      <p className={`${styles.settingNote} ${styles.lead}`}>{t("serverMove.meta")}</p>

      {moveIn.state === "moved" ? (
        <div className={styles.emailProviderBlock} data-server-move-in="moved">
          <div className={styles.organizationSubhead}><span>{t("serverMove.movedInTitle")}</span></div>
          <p className={styles.emailProviderMeta}>
            {t("serverMove.movedIn", { address: moveIn.from || t("serverMove.anotherServer"), time: formatTime(moveIn.movedAt) })}
          </p>
          <CountTable expected={moveIn.expected} actual={moveIn.actual} t={t} session={session} />
          <div className={dataStyles.actions}>
            <button type="button" className={styles.secondaryButton} disabled={busy}
              onClick={() => void act(() => api.closeServerMoveIn(session), setMoveIn)} data-server-move-in-dismiss>
              {t("serverMove.dismiss")}
            </button>
          </div>
          <p className={styles.emailProviderMeta}>{t("serverMove.movedInHelp", { context: serverComputerContext() })}</p>
        </div>
      ) : null}

      {movedAway ? (
        <div className={styles.emailProviderBlock} data-server-move-out="moved">
          <div className={styles.organizationSubhead}><span>{t("serverMove.outTitle")}</span></div>
          <p className={styles.emailProviderMeta}>{t("serverMove.movedOut", { address: moveOut.to })}</p>
          <div className={dataStyles.actions}>
            <button type="button" className={styles.primaryButton} onClick={() => openMovedServer(moveOut.to)} data-server-move-open>
              {t("serverMove.openNew")}
            </button>
            {replicating !== false ? null : (
              <button type="button" className={styles.secondaryButton} disabled={busy} data-server-move-apart
                onClick={() => void keepApart()}>
                {t("replication.keepApart")}
              </button>
            )}
          </div>
          {replicating !== false ? null : <p className={styles.emailProviderMeta}>{t("replication.keepApartHelp")}</p>}
        </div>
      ) : moving ? (
        <div className={styles.emailProviderBlock} data-server-move-out={moveOut.state}>
          <div className={styles.organizationSubhead}><span>{t("serverMove.outTitle")}</span></div>
          <p className={styles.emailProviderMeta} role="status">
            {t(moveOut.state === "waiting" ? "serverMove.waiting" : moveOut.state === "copying" ? "serverMove.copying" : "serverMove.finishing", { address: moveOut.to })}
          </p>
          {moveOut.state === "waiting" ? <>
            <div className={styles.emailProviderMeta}><WorkspaceMoveWaits waits={moveOut.waits} /></div>
            <div className={dataStyles.actions}>
              <button type="button" className={styles.secondaryButton} disabled={busy} data-server-move-cancel
                onClick={() => void act(() => api.cancelServerMoveOut(session), setMoveOut)}>
                {t("serverMove.cancel")}
              </button>
            </div>
          </> : <CountTable expected={moveOut.counts} t={t} session={session} />}
        </div>
      ) : !receiving && moveIn.state !== "moved" ? (
        <div className={styles.emailProviderBlock} data-server-move-out={moveOut.state}>
          <div className={styles.organizationSubhead}><span>{t("serverMove.outTitle")}</span></div>
          {moveOut.state === "failed" ? <MoveFailed move={moveOut} t={t} session={session} /> : null}
          <div className={styles.tunnelFields}>
            <SettingField title={t("serverMove.codeLabel")} error={codeError}>
              <textarea rows={3} value={pasted} disabled={busy} placeholder="leafen-move-1:…" data-server-move-code
                onChange={(event) => setPasted(event.target.value)} />
            </SettingField>
            <div className={dataStyles.actions}>
              <button type="button" className={styles.secondaryButton} disabled={busy || !pasted.trim()} data-server-move-start
                onClick={() => void startMove()}>
                {t("serverMove.start")}
              </button>
            </div>
          </div>
          <p className={styles.emailProviderMeta}>{t("serverMove.outHelp")}</p>
        </div>
      ) : null}

      {!movedAway && !moving && moveIn.state !== "moved" ? (
        <div className={styles.emailProviderBlock} data-server-move-in={moveIn.state}>
          <div className={styles.organizationSubhead}><span>{t("serverMove.inTitle")}</span></div>
          {moveIn.state === "waiting" ? (
            <div className={styles.tunnelFields} data-server-move-in-code>
              <SettingField title={t("serverMove.inCodeLabel")}>
                <textarea readOnly rows={3} value={moveIn.code} {...asSaved(true)} onFocus={(event) => event.currentTarget.select()} />
              </SettingField>
              <div className={dataStyles.actions}>
                <button type="button" className={styles.secondaryButton} onClick={() => void copy(moveIn.code)}>
                  {t("serverMove.copy")}
                </button>
                <button type="button" className={styles.secondaryButton} disabled={busy}
                  onClick={() => void act(() => api.closeServerMoveIn(session), setMoveIn)} data-server-move-in-close>
                  {t("serverMove.cancel")}
                </button>
              </div>
              <p className={styles.emailProviderMeta} {...(moveIn.comes ? { role: "status", "data-server-move-in-comes": true } : {})}>
                {moveIn.comes ? t("serverMove.inComes") : t("serverMove.inCodeHelp", { time: formatTime(moveIn.expiresAt) })}
              </p>
            </div>
          ) : moveIn.state === "receiving" ? (
            <>
              {/* A finish that failed here leaves the place open to the same code and says why; cancelling it, or a
                  place an old server stopped sending to, lets a new code be made without starting again. */}
              {moveIn.errorCode ? (
                <p className={dataStyles.live} data-error="true" role="alert" data-server-move-in-failed={moveIn.errorCode}>
                  {joinSentences([t(stoppedKey(moveIn.errorCode)), t("serverMove.inStoppedNext")])}
                </p>
              ) : (
                <p className={styles.emailProviderMeta} role="status">{t("serverMove.receiving")}</p>
              )}
              <div className={dataStyles.actions}>
                <button type="button" className={styles.secondaryButton} disabled={busy}
                  onClick={() => void act(() => api.closeServerMoveIn(session), setMoveIn)} data-server-move-in-close>
                  {t("serverMove.cancel")}
                </button>
              </div>
            </>
          ) : moveIn.state === "restoring" ? (
            <p className={styles.emailProviderMeta} role="status">
              {t(moveIn.restart === "manual" ? "serverMove.restoringManual" : "serverMove.restoring")}
            </p>
          ) : (
            <>
              {/* A move this server refused to take says why here: the old server's screen says only that it stopped. */}
              {moveIn.errorCode ? (
                <p className={dataStyles.live} data-error="true" role="alert" data-server-move-in-refused={moveIn.errorCode}>
                  {t(moveIn.errorCode === administratorErrorCodes.dataBeforeSchemaBaseline ? "serverMove.inEarlierLeafen" : "serverMove.inRefused")}
                </p>
              ) : null}
              <div className={dataStyles.actions}>
                <button type="button" className={styles.secondaryButton} disabled={busy || moveIn.people > 1 || moveIn.legalHold} data-server-move-in-open
                  onClick={() => void act(() => api.openServerMoveIn(session), setMoveIn)}>
                  {t("serverMove.inOpen")}
                </button>
              </div>
              <p className={styles.emailProviderMeta}>{t(moveIn.people > 1 ? "serverMove.inNotEmpty" : moveIn.legalHold ? "serverMove.inLegalHold" : "serverMove.inHelp")}</p>
            </>
          )}
        </div>
      ) : null}
      {errorLine}
    </section>
  );
}

/**
 * A move that stopped, and whose data kept it from beginning: a service whose file can't be read is never moved uncounted.
 * One that stopped while it waited says why, and what it waited for in vain.
 */
function MoveFailed({ move, t, session }: { move: MoveOut; t: Translate; session: Session }) {
  const unread = move.counts.services?.filter((one) => one.unread) ?? [];
  const serviceName = useServiceDataName(session, unread);
  if (move.errorCode === administratorErrorCodes.serverMoveWaited) return (
    <div className={dataStyles.live} data-error="true" data-server-move-waited>
      <p>{t("serverMove.waited")}</p>
      <WorkspaceMoveWaits waits={move.waits} />
    </div>
  );
  const why = move.errorCode === administratorErrorCodes.serverMoveBusy ? "" : refusedWords(move.errorCode, t);
  if (why) return <p className={dataStyles.live} data-error="true">{joinSentences([why, t("serverMove.failedUnmoved")])}</p>;
  return (
    <p className={dataStyles.live} data-error="true">
      {joinSentences([unread.length ? t("serverMove.failedUnread", { services: together(unread.map((one) => serviceName(one.service))) }) : "", t("serverMove.failed")].filter(Boolean))}
    </p>
  );
}

/** A service's kinds of what people keep, those either server counted; of one either couldn't count, a line of its own alone. */
type ServiceLine = { service: string; kind: string; unread?: boolean; sent?: ServiceCount; here?: ServiceCount };
function serviceLines(expected: Counts, actual: Counts | undefined): ServiceLine[] {
  const lines = new Map<string, ServiceLine>();
  const unread = new Set([expected, actual].flatMap((counts) => counts?.services ?? []).filter((one) => one.unread).map((one) => one.service));
  for (const [side, counts] of [["sent", expected], ["here", actual]] as const) {
    for (const one of counts?.services ?? []) {
      const lost = unread.has(one.service), kind = lost ? "" : one.kind, key = `${one.service} ${kind}`;
      lines.set(key, { service: one.service, kind, unread: lost, ...lines.get(key), [side]: one });
    }
  }
  // One neither side holds any of isn't told of.
  return [...lines.values()].filter(({ unread: lost, sent, here }) => lost || sent?.count || here?.count);
}

/**
 * What the old server counted, against what this one has: of the documents, and of each service by itself. One that couldn't be
 * counted says so, never that it holds none; where an earlier version sent it without counting its services, that is said, and
 * what is here of them is shown alone.
 */
function CountTable({ expected, actual, t, session }: { expected: Counts; actual?: Counts; t: Translate; session: Session }) {
  const lines = serviceLines(expected, actual);
  const serviceName = useServiceDataName(session, lines);
  const uncounted = Boolean(actual) && !expected.servicesCounted;
  const said = (sent: number, here: number | undefined) => here === undefined ? countText(sent) : here === sent
    ? t("serverMove.countSame", { count: here }) : t("serverMove.countDiffers", { actual: countText(here), expected: countText(sent) });
  const serviceSaid = ({ unread, sent, here }: ServiceLine) => {
    if (unread) return t("serverMove.countUnread");
    if (uncounted) return countText(here?.count ?? 0);
    return said(sent?.count ?? 0, actual ? here?.count ?? 0 : undefined);
  };
  return (
    <>
      <div className={dataStyles.summary} data-server-move-counts>
        {COUNTS.map((key) => (
          <div key={key} className={dataStyles.summaryRow} data-server-move-count={key}>
            <span>{t(`serverMove.count.${key}`)}</span>
            <strong>{said(expected[key], actual?.[key])}</strong>
          </div>
        ))}
        {lines.map((line) => (
          <div key={`${line.service} ${line.kind}`} className={dataStyles.summaryRow} data-server-move-service={line.service} data-server-move-kind={line.kind}>
            {/* The installed apps are what their file holds, by its name. */}
            <span>{line.kind && line.kind !== "app"
              ? t("serverMove.serviceCount", { service: serviceName(line.service), kind: t(`serverMove.kind.${line.kind}`, { defaultValue: line.kind }) }) : serviceName(line.service)}</span>
            <strong>{serviceSaid(line)}</strong>
          </div>
        ))}
      </div>
      {uncounted ? <p className={styles.emailProviderMeta} data-server-move-uncounted>{t("serverMove.servicesUncounted")}</p> : null}
    </>
  );
}

function formatTime(value: string) {
  // The screen's own way of writing a moment, as everywhere else (lib/displayDate).
  return displayDateTime(value) || value;
}

// A legal hold in force on the server another would be moved to.
const LEGAL_HOLD = enterpriseLegalHoldErrorCodes.preventsPermanentDelete;

// Why a finish failed on this server, by its code.
function stoppedKey(code: string) {
  if (code === administratorErrorCodes.serverMoveIncomplete) return "serverMove.inStoppedIncomplete";
  if (code === administratorErrorCodes.serverMoveBusy) return "serverMove.inStoppedBusy";
  if (code === LEGAL_HOLD) return "serverMove.inLegalHold";
  return "serverMove.inStoppedFailed";
}

/** Why a move was refused, by its code; "" for a code of another kind. */
function refusedWords(code: string, t: Translate) {
  if (code === administratorErrorCodes.serverMoveCodeInvalid) return t("serverMove.codeInvalid");
  if (code === administratorErrorCodes.serverMoveNotEmpty) return t("serverMove.inNotEmpty");
  if (code === administratorErrorCodes.serverMoveVersionOlder) return t("serverMove.versionOlder");
  if (code === administratorErrorCodes.serverMoveUnreachable) return t("serverMove.unreachable");
  if (code === administratorErrorCodes.serverMoveBusy) return t("serverMove.busy");
  if (code === administratorErrorCodes.serverMoveSameServer) return t("serverMove.sameServer");
  if (code === LEGAL_HOLD) return t("serverMove.inLegalHold");
  return "";
}

function moveMessage(error: unknown, t: Translate) {
  return error instanceof LeafenApiError && refusedWords(error.code ?? "", t) || productErrorMessage(error, "administratorScheduledBackup.save");
}
