import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { CheckCircleFillIcon } from "@/icons/leafen";
import { notionConnectionName } from "@/lib/notionImportFailure";
import { touchScreen } from "@/lib/screenKind";
import type { Session } from "@/types";
import { BackupLine, useBackupLine } from "../admin/BackupLine";
import NotionTokenGuide from "../NotionTokenGuide";
import styles from "./ImportDialog.module.css";
import { NotionAgentHandoff } from "./NotionAgentHandoffButton";
import { NotionFailureLine } from "./NotionFailureLine";
import own from "./NotionImportAgentFirst.module.css";
import { keepNotionTokenStepOnTheWayBack } from "./notionTokenStepReturn";
import type { NotionImportArrival, NotionImportController } from "./useNotionImportController";

/**
 * Where the Notion window's connection step stands, each with one thing to
 * do:
 * - "start": no way chosen — the agent's card (NotionAgentHandoff), and
 *   "직접 가져오기" small at the window's foot; drawn once what it holds is
 *   read (onStartShown);
 * - "token": come by the agent's link (`import_screen`, `&via=agent`) or
 *   by hand, or Notion refused the saved token — Notion's steps and the
 *   token's field, saved at the foot;
 * - "saved": the connection is in — one card that says so, and the next
 *   thing: the agent goes on by itself (it waits for the connection, the
 *   migration guide's part 1), or by hand "옮길 항목 고르기" at the foot.
 * What moves and how it ends are the window's later steps (NotionImportPanel).
 */
export type NotionEntryPhase = "start" | "token" | "saved";

// How long the start waits for what it holds before it shows as it is.
const START_WAITS_AT_MOST_MS = 3000;

export function NotionImportAgentFirst({ controller, phase, byAgent, tokenArrival, session, workspaceId, tokenPageUrl, onStartShown }: {
  controller: NotionImportController;
  phase: NotionEntryPhase;
  /** The agent's way, not the person's by hand. */
  byAgent: boolean;
  /** How the token's step was come to, which its way back from Notion's token page opens it by again. */
  tokenArrival: Exclude<NotionImportArrival, "">;
  session: Session;
  workspaceId: string;
  /** Notion's page for making a connection's token, as the guide's first scene opens it. */
  tokenPageUrl: string;
  /** Whether the start shows, for the foot's "직접 가져오기" to show with it. */
  onStartShown?(shown: boolean): void;
}) {
  const { t } = useTranslation("importDialog");
  const { busy, connection, connectionsRead, forgetSavedConnection, notionError, savedConnection, savedConnectionRejected, setTokenValue, token } = controller;
  const saved = connection ?? savedConnection;
  // Why "토큰 저장" failed — refused, Notion not answering, not saved — shows
  // under the token's field, the two brought into view together, and the
  // field takes the focus back to put the token right.
  const failure = phase === "token" ? notionError : "";
  const failureId = useId();
  const field = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    if (failure && !busy) input.current?.focus({ preventScroll: true });
  }, [busy, failure]);
  // A saved connection whose token Notion no longer takes asks for a new one
  // in its place. Why is read first, so its words take the focus the field
  // has otherwise: the field stands under Notion's steps, and with the focus
  // there a phone, or a tablet on its side, opened scrolled past them.
  const rejected = phase === "token" && connectionsRead && Boolean(saved) && !connection && savedConnectionRejected;
  const why = useRef<HTMLParagraphElement>(null);
  useLayoutEffect(() => {
    if (rejected) why.current?.focus();
  }, [rejected]);
  // The start holds the line that backups are off or fail and, in the agent's card,
  // the agents connected or the steps to connect one, each read from the
  // server: drawn as they come, they pushed the card and "직접 가져오기"
  // down under the pointer a moment after the window opened (about a second
  // in the desktop app). It shows once both are read — or, when one can't
  // be read, after a few seconds as it is — with the foot's link together.
  const start = phase === "start";
  const backups = useBackupLine(session, start);
  const [agentsRead, setAgentsRead] = useState(false);
  const [late, setLate] = useState(false);
  const startShown = start && ((agentsRead && backups !== undefined) || late);
  useEffect(() => {
    if (!start || startShown) return undefined;
    const timer = window.setTimeout(() => setLate(true), START_WAITS_AT_MOST_MS);
    return () => window.clearTimeout(timer);
  }, [start, startShown]);
  useLayoutEffect(() => {
    onStartShown?.(startShown);
  }, [onStartShown, startShown]);
  // Until the saved connections are read, neither the token's step nor the saved one shows.
  if (phase !== "start" && !connectionsRead) return <div className={own.agentFirst} data-notion-entry="reading" />;
  if (phase === "start") {
    return (
      <div className={own.agentFirst} data-notion-agent-first data-notion-entry="start" hidden={!startShown}>
        <BackupLine session={session} place="import" says={backups ?? null} />
        <NotionAgentHandoff session={session} workspaceId={workspaceId} step="start" body={t("handoff.body")}
          move={(origin) => t("handoff.start", { origin, id: workspaceId, firstWords: t("handoff.firstWords"), copied: true, interpolation: { escapeValue: false } })}
          copiedMove={t("handoff.copiedStart")} onAgentsRead={() => setAgentsRead(true)} />
      </div>
    );
  }
  if (phase === "saved" && saved) {
    return (
      <div className={own.agentFirst} data-notion-entry="saved">
        <div className={own.saved} data-notion-import-selected-connection>
          <strong><CheckCircleFillIcon size="small" aria-hidden="true" />{t("savedTo", { name: notionConnectionName(t, saved.label) })}</strong>
          {byAgent ? <p data-notion-agent-goes-on>{t("handoff.agentGoesOn")}</p> : null}
          <button type="button" className={own.directLink} data-notion-import-new-token disabled={busy} onClick={forgetSavedConnection}>
            {t("useAnotherToken")}
          </button>
        </div>
      </div>
    );
  }
  return (
    <div className={own.agentFirst} data-notion-entry="token" data-notion-import-reconnect={rejected || undefined}>
      {rejected ? (
        <p ref={why} className={`${own.head} ${own.why}`} tabIndex={-1} data-notion-reconnect-why>
          <strong>{t("reconnectTo", { name: notionConnectionName(t, saved?.label) })}</strong>
          {t("savedTokenRejected")}
        </p>
      ) : byAgent ? <p className={own.head} data-notion-token-stays>{t("handoff.tokenStays")}</p> : null}
      <div className={own.notionForm} data-notion-steps>
        <div className={styles.tokenIntro}>
          <strong>{t("notionSteps.title")}</strong>
          {/* Opened in this same tab by a browser that gives no new one, the way back opens this step again. */}
          <a className={styles.tokenPageLink} href={tokenPageUrl} target="_blank" rel="noopener noreferrer" data-notion-token-page
            onClick={() => keepNotionTokenStepOnTheWayBack(tokenArrival)}>
            {t("openTokenPage")}
          </a>
        </div>
        <ol className={own.steps}>
          {(t("notionSteps.items", { returnObjects: true }) as string[]).map((item) => <li key={item}>{item}</li>)}
        </ol>
        <p>{t("notionSteps.token")}</p>
        <div ref={field} className={own.tokenField}>
          <label className={styles.field}>
            <span>{t("tokenLabel")}</span>
            {/* The step's one field takes the focus as it comes, by a press or by the agent's link — but not on a screen
                a finger works, where the focus brings the keyboard up and scrolls past the steps to make the token by. */}
            <input ref={input} className={styles.maskedTokenInput} type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} autoFocus={!rejected && !touchScreen()}
              placeholder={t("tokenPlaceholder")} value={token} disabled={busy} aria-invalid={failure ? true : undefined}
              aria-describedby={failure ? failureId : undefined} onChange={(event) => setTokenValue(event.target.value)} />
          </label>
          <NotionFailureLine text={failure} id={failureId} className={own.fieldFailure} around={field} />
        </div>
      </div>
      <NotionTokenGuide />
    </div>
  );
}
