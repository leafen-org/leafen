import { useState } from "react";
import { createPortal } from "react-dom";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { LeafenApiError, request } from "@/apiTransport";
import { ConfirmCard } from "@/components/ConfirmActionDialog";
import { joinSentences } from "@/lib/sentenceGap";
import { useAgentMessengerLine } from "@/lib/agentMessengerLine";
import { type AgentReach, reachPageIds, reachUndecided } from "@/lib/agentReach";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { AgentKeyLifetime } from "@/lib/heldKeyDays";
import type { Session } from "@/types";
import { AgentReachChoice, AgentReachPages } from "./AgentReachChoice";
import { styles } from "./workspaceSettingsOverviewStyles";
import { fromTo } from "../../../../shared-web/src/fromTo";

// The request as the server finds it: which agent, as which account, from
// where and when, and whether the account is only a guest where it would
// reach; the confirm is worded here, in the screen's language.
type Waiting = { code: string; name: string; account: string; from: string; fromCountry?: string; fromHidden?: boolean; askedAt: number;
  guestOnly?: boolean };

// Why the server refused a code or an answer, by the cause it named beside
// its code (mcp_device_connection_refusal.go), in the reader's words — never
// its English (2026-11-23: every refusal read "Couldn't check the code.").
const REFUSED: Record<string, string> = {
  codeUnknown: "agents.allowCodeWrong",
  tooManyWrongCodes: "agents.allowCodeRefused.tooManyWrongCodes",
  noWorkspace: "agents.allowCodeRefused.noWorkspace",
  guest: "authGate:mcpConsent.agentRefusedGuest",
  decidedMeanwhile: "agents.allowCodeRefused.decidedMeanwhile",
  organizationKeysOff: "agents.allowCodeRefused.organizationKeysOff",
  organizationKeyDays: "agents.allowCodeRefused.organizationKeyDays",
  agentNotApproved: "agents.allowCodeRefused.agentNotApproved",
  connectionsFull: "settingsErrors:backend.mcpConnectionsFull",
  httpsRequired: "settingsErrors:backend.mcpConnectionHttpsRequired",
  workspaceUnreachable: "agents.allowCodeRefused.workspaceUnreachable",
};

const MINUTE = 60_000;

/**
 * The confirm for a request, in the reader's words: which agent and account
 * as its title, then where and when it asked, what allowing it gives — for
 * an account that is only a guest where it would reach, the pages shared
 * with it, as the server judges it — and
 * until when — the day its key ends, the key life chosen above, or sooner
 * where they disconnect it; with no expiry, until they do —, then, where the messenger answers,
 * what it does there unasked (agentMessengerLine.ts; one kept to chosen pages has no way there), and to allow only a connection they started
 * themselves — the server's own sentences are Korean or English only
 * (2026-11-29: a Vietnamese screen's confirm read in English below its own
 * buttons).
 */
function askWords(asked: Waiting, reach: AgentReach, keyEnds: string, messengerLine: string, t: TFunction, now = Date.now()) {
  const address = asked.from;
  const place = !address ? t("agents.allowCodeAsk.placeUnknown")
    : asked.fromHidden ? t("agents.allowCodeAsk.placeHidden", { address })
      : asked.fromCountry ? t("agents.allowCodeAsk.placeCountry", { address, country: asked.fromCountry }) : address;
  const minutes = Math.floor(Math.max(0, now - asked.askedAt) / MINUTE);
  const screen = fromTo(t("sidebar:settings"), t("navAiConnections"), t("agents.connectedTitle"));
  const lasts = keyEnds ? t("agents.allowCodeAsk.lasts", { screen, date: keyEnds }) : t("agents.allowCodeAsk.lastsNoExpiry", { screen });
  return {
    title: t("agents.allowCodeAsk.title", { name: asked.name, account: asked.account }),
    body: joinSentences([
      minutes < 1 ? t("agents.allowCodeAsk.fromJustNow", { place }) : t("agents.allowCodeAsk.fromMinutes", { place, count: minutes }),
      ...(reach.chosen ? [t("agents.allowCodeAsk.effectKept"), lasts]
        : [keyEnds ? t(asked.guestOnly ? "agents.allowCodeAsk.effectGuest" : "agents.allowCodeAsk.effect", { screen, date: keyEnds })
          : t(asked.guestOnly ? "agents.allowCodeAsk.effectGuestNoExpiry" : "agents.allowCodeAsk.effectNoExpiry", { screen }), messengerLine]),
      t("agents.allowCodeAsk.own"),
    ]),
  };
}

/** A refusal in the reader's words by its cause, else the fallback (a connection code being made says the same). */
export function agentRefusalText(failure: unknown, t: TFunction, fallback = "agents.allowCodeFailed") {
  const cause = failure instanceof LeafenApiError ? failure.causeKey : undefined;
  const key = cause ? REFUSED[cause] : undefined;
  return key ? t(key) : settingsErrorMessage(failure, t(fallback));
}

/**
 * An agent on another computer asks to connect with no key and shows its
 * person a code (Leafen is used in the
 * conversation with an agent). The person allows it in their conversation
 * with an agent already connected, or here — in the phone app's settings,
 * with no agent connected yet: the code shows which agent asked, from where,
 * and what it would reach, and the confirm is their yes. The server decides
 * before it shows done, as for any permission; the press shows at once. The
 * key it gets lives as long as the key life chosen above says, as a text's
 * code's key does (2026-12-02: one allowed here for 30 days got a year), and
 * it reaches what is chosen there, which the confirm shows and changes too.
 */
export function AgentAllowByCode({ session, workspaceId, reach, onReach, lifetime, keyEnds, onAllowed }: {
  session: Session;
  /** Null for someone in no workspace, who has no pages to choose. */
  workspaceId: string | null;
  /** What the agent reaches, chosen above. */
  reach: AgentReach;
  onReach(reach: AgentReach): void;
  /** Allowed: its agent connects at its next poll, which the screen showing it waits for. */
  onAllowed?: () => void;
  /** The key life chosen above, within the organization's days. */
  lifetime: AgentKeyLifetime;
  /** The day a key made now with it ends, as the person reads it; "" for one of no end. */
  keyEnds: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [waiting, setWaiting] = useState<Waiting | null>(null);
  const [picking, setPicking] = useState(false);
  const [said, setSaid] = useState("");
  const [error, setError] = useState("");
  const messengerLine = useAgentMessengerLine();

  async function find() {
    const typed = code.trim();
    if (!typed || busy) return;
    setBusy(true);
    setError("");
    setSaid("");
    try {
      const found = await request<Omit<Waiting, "code">>("/mcp/device-connections/find",
        { method: "POST", body: JSON.stringify({ code: typed, expiresIn: lifetime }) }, session);
      setWaiting({ ...found, code: typed });
    } catch (failure) {
      setError(agentRefusalText(failure, t));
    } finally {
      setBusy(false);
    }
  }

  async function answer(asked: Waiting, allow: boolean) {
    // Kept to chosen pages with none chosen, "허용" chooses them first.
    if (allow && reachUndecided(reach)) return setPicking(true);
    setWaiting(null);
    setBusy(true);
    try {
      await request<void>("/mcp/device-connections/decide",
        { method: "POST", body: JSON.stringify({ code: asked.code, allow, expiresIn: lifetime, ...(allow ? { pageIds: reachPageIds(reach) } : {}) }) }, session);
      setCode("");
      setSaid(t(!allow ? "agents.allowCodeDeclined" : "agents.allowCodeAllowed",
        { name: asked.name }));
      if (allow) onAllowed?.();
    } catch (failure) {
      setError(agentRefusalText(failure, t));
    } finally {
      setBusy(false);
    }
  }

  const ask = waiting ? askWords(waiting, reach, keyEnds, messengerLine, t) : null;
  return (
    <div className={styles.securityRow} data-agent-allow-code>
      <div className={styles.securityInstruction}>
        <strong>{t("agents.otherComputer")}</strong>
        <span>{t("agents.otherComputerHint")}</span>
        {/* The code is the agent's, which no browser or password manager holds: not a one-time
            code field, whose Chrome paint showed through the confirm opened over it as a gray bar. */}
        <form className={styles.securityInlineForm} onSubmit={(event) => { event.preventDefault(); void find(); }}>
          <input value={code} inputMode="numeric" autoComplete="off" placeholder="1234-5678"
            aria-label={t("agents.allowCodeLabel")} onChange={(event) => setCode(event.target.value)} data-agent-allow-code-input />
          <button type="submit" className={styles.secondaryButton} aria-busy={busy} data-agent-allow-code-check>
            {busy ? t("agents.allowCodeChecking") : t("agents.allowCodeCheck")}
          </button>
        </form>
        {said ? <span role="status" data-agent-allow-code-said>{said}</span> : null}
        {error ? <div className={styles.errorText} role="alert">{error}</div> : null}
      </div>
      {/* The window that chooses the pages opens over no question: the question goes while it is open, and comes back with what was chosen. */}
      {waiting && picking && reach.chosen ? <AgentReachPages session={session} reach={reach} listed={false} onChange={onReach}
        picking onPicking={setPicking} /> : null}
      {waiting && ask && !picking ? createPortal((
        // Only an answer closes it: "거절" declines, so the waiting agent hears so.
        <ConfirmCard required message={ask.title} detail={ask.body}
          box={workspaceId === null ? undefined : <AgentReachChoice session={session} workspaceId={workspaceId} asked
            reach={reach} onChange={onReach} picking={false} onPicking={setPicking} />}
          confirmLabel={t("agents.allowCodeAllow")} cancelLabel={t("agents.allowCodeDecline")}
          markers={{ dialog: { "data-agent-allow-code-ask": "" }, confirm: { "data-agent-allow-code-allow": "" } }}
          onAnswer={(choice) => void answer(waiting, choice !== null)} />
      ), document.body) : null}
    </div>
  );
}
