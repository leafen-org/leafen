import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Copy } from "@/icons/leafen";
import { type AgentSignInNumberAnswer, type AgentSignInStart, type AgentSignInWait, agentSignInApi, isAgentSignInWait } from "@/lib/agentSignInApi";
import { authErrorLine, sayAuthLine, type AuthText } from "@/lib/authErrorPresentation";
import { copyText } from "@/lib/copyText";
import { thisWindowKey } from "@/lib/thisWindowWords";
import type { Session } from "@/types";
import styles from "../AuthGate.module.css";
import agent from "./AgentSignInStep.module.css";
import { AgentSignInNumber } from "./AgentSignInNumber";
import { isSessionCapacity } from "./authGateRounds";
import { errorField } from "@/lib/errorField";
import { unitsLeft } from "@/lib/serverClock";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";

// "number": approved, waiting for the number the agent got; "ended": a wrong number the fifth time;
// "refused": the account's organization keeps agents from approving its logins.
type Phase = "asking" | "waiting" | "number" | "declined" | "refused" | "expired" | "ended" | "capacity" | "failed";

// How long "복사했습니다" stays on the button.
const COPIED_FOR = 2_000;
// A poll the server didn't answer is tried again, more slowly.
const LONGEST_WAIT = 15_000;
// What an ended request says, by why it ended.
const OVER_LINE = {
  declined: "authGate:agentSignInDeclined",
  refused: "authGate:agentSignInOrganizationRefused",
  expired: "authGate:agentSignInExpired",
  ended: "authGate:agentSignInNumberEnded",
} as const;

/**
 * "AI로 로그인", once "에이전트로 로그인": a short code for the person
 * to give an agent already connected to Leafen, in the sentence to send it;
 * the agent shows them this browser — or Leafen's own app — and approves it.
 * The approval alone signs nothing in: it gives the agent a six-digit
 * number, and the one that asked signs in once that number is entered here
 * (AgentSignInNumber) — by the agent where it opened this screen itself,
 * else by the person it shows the number to. The code lasts five minutes and
 * is used once, and so does the number from the approval; five wrong numbers
 * end the request: run out, declined or ended, a new code is a press away;
 * leaving the step gives the request up. The person usually waits in the
 * agent's window, so a hidden tab goes on asking, and asks at once as it
 * comes back.
 *
 * The step says it plainly (a "아래 문장을 복사" naming a sentence the screen
 * didn't show had left people lost): "AI로 로그인", one line, the
 * sentence itself large with one copy button beside it — the code in it, kept
 * whole — and how long and how often it works in a small line under it.
 */
export function AgentSignInStep({ busy, onSession, back }: {
  busy: boolean;
  onSession(session: Session): void;
  back(): void;
}) {
  const { t } = useTranslation(["authGate", "common"]);
  const [start, setStart] = useState<AgentSignInStart | null>(null);
  const [phase, setPhase] = useState<Phase>("asking");
  const [error, setError] = useState<AuthText>("");
  const [copied, setCopied] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const pending = useRef<string>("");
  const [numberUntil, setNumberUntil] = useState(0);
  const [wrongTries, setWrongTries] = useState(0);
  const [sending, setSending] = useState(false);
  // The number sent when the account was at its sign-in limit, sent again to replace its oldest sign-in.
  const numberHeld = useRef("");
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const round = useRef(0);
  // The page's way in, read as the answer comes: the step asks once as it opens.
  const signIn = useRef(onSession);
  signIn.current = onSession;

  // A wait the server answered: still waiting, approved (the number goes in
  // next, and the asking goes on in case the request ends meanwhile), or over.
  const settle = useCallback((answer: AgentSignInWait | AgentSignInNumberAnswer) => {
    if (answer.status === "approved") {
      if (answer.expiresAt) setNumberUntil(answer.expiresAt);
      setPhase((was) => (was === "capacity" ? was : "number"));
      return true;
    }
    if (answer.status === "pending" || answer.status === "wrong") return true;
    pending.current = "";
    setPhase(answer.status === "declined" && "reason" in answer && answer.reason === "organization" ? "refused" : answer.status);
    return false;
  }, []);

  const poll = useCallback(async (token: string, at: number, wait = 0) => {
    clearTimeout(timer.current);
    const again = (after: number) => {
      timer.current = setTimeout(() => void poll(token, at, after), after);
    };
    try {
      const answer = await agentSignInApi.poll(token);
      if (round.current !== at) return;
      setNow(Date.now());
      if (settle(answer)) again(2_000);
    } catch (caught) {
      if (round.current !== at) return;
      if (errorField(caught, "status")) {
        // Used or unknown: the code can't be taken any more.
        pending.current = "";
        setPhase("expired");
        return;
      }
      again(Math.min(LONGEST_WAIT, (wait || 2_000) * 2));
    }
  }, [settle]);

  // The number, sent from this screen alone: the right one signs it in.
  const confirm = useCallback(async (typed: string, replaceOldestSession = false) => {
    const token = pending.current;
    if (!token) return;
    const at = round.current;
    setSending(true);
    try {
      const answer = await agentSignInApi.confirm(token, typed, replaceOldestSession);
      if (round.current !== at) return;
      setNow(Date.now());
      if (!isAgentSignInWait(answer)) {
        clearTimeout(timer.current);
        pending.current = "";
        signIn.current(answer);
        return;
      }
      setWrongTries(answer.status === "wrong" ? answer.triesLeft ?? 0 : 0);
      if (!settle(answer)) clearTimeout(timer.current);
    } catch (caught) {
      if (round.current !== at) return;
      if (isSessionCapacity(caught)) {
        numberHeld.current = typed;
        setPhase("capacity");
        return;
      }
      if (errorField(caught, "status")) {
        clearTimeout(timer.current);
        pending.current = "";
        setPhase("expired");
        return;
      }
      setPhase("failed");
      setError(authErrorLine(caught, "auth.deviceCode"));
    } finally {
      if (round.current === at) setSending(false);
    }
  }, [settle]);

  const ask = useCallback(async () => {
    const at = ++round.current;
    clearTimeout(timer.current);
    if (pending.current) void agentSignInApi.cancel(pending.current).catch(() => undefined);
    pending.current = "";
    setPhase("asking");
    setError("");
    setCopied(false);
    setWrongTries(0);
    setNumberUntil(0);
    numberHeld.current = "";
    try {
      const started = await agentSignInApi.ask();
      if (round.current !== at) return;
      pending.current = started.token;
      setStart(started);
      setNow(Date.now());
      setPhase("waiting");
      timer.current = setTimeout(() => void poll(started.token, at), started.interval * 1000);
    } catch (caught) {
      if (round.current !== at) return;
      setStart(null);
      setPhase("failed");
      setError(authErrorLine(caught, "auth.deviceCode"));
    }
  }, [poll]);

  useEffect(() => {
    void ask();
    const comeBack = () => {
      if (document.visibilityState === "visible" && pending.current) void poll(pending.current, round.current);
    };
    document.addEventListener("visibilitychange", comeBack);
    return () => {
      document.removeEventListener("visibilitychange", comeBack);
      round.current += 1;
      clearTimeout(timer.current);
      if (pending.current) void agentSignInApi.cancel(pending.current).catch(() => undefined);
      pending.current = "";
    };
  }, [ask, poll]);

  useEffect(() => {
    if (!copied) return undefined;
    const done = setTimeout(() => setCopied(false), COPIED_FOR);
    return () => clearTimeout(done);
  }, [copied]);

  const sentence = start ? t("authGate:agentSignInSentence", { code: start.code, copied: true }) : "";
  // What is left on the server's clock: the five-minute code reads 5, never 6 (lib/serverClock.ts).
  const minutes = start ? Math.max(1, unitsLeft(start.expiresAt, 60_000, now)) : 0;
  const over = phase === "declined" || phase === "refused" || phase === "expired" || phase === "ended" || phase === "failed";
  const numberMinutes = numberUntil ? Math.max(1, unitsLeft(numberUntil, 60_000, now)) : minutes;
  const shown = start && !over ? start.code : "";
  // The code to send, while it is the step's: not once its number goes in, nor at the account's limit after it.
  const sentenceBox = phase === "number" || phase === "capacity" ? null : (
    <>
      <div className={styles.notice}>
        <strong>{t("authGate:agentSignInTitle")}</strong>
        {/* "이 브라우저가" or, in Leafen's own app window, "이 앱이" (thisWindowWords.ts). */}
        <p>{t(thisWindowKey("authGate:agentSignInBody", "authGate:agentSignInBodyApp"))}</p>
      </div>
      <div className={agent.sentence} data-agent-sign-in-code={shown || "none"}>
        {/* The sentence as it is sent, its code drawn whole. */}
        <p className={agent.words}>{sentencePlaces({ code: <span className={agent.code}>{shown || "···-···-···"}</span> }, (at) => t("authGate:agentSignInSentence", at))}</p>
        {/* Drawn with its code, it takes the focus then: Enter copies. */}
        {shown ? (
          <button className={`${styles.secondary} ${styles.withIcon} ${agent.copy}`} type="button" disabled={busy} autoFocus
            onClick={() => void copyText(sentence).then((done) => setCopied(done))} data-agent-sign-in-copy>
            <Copy size="small" aria-hidden="true" />
            {/* Both words hold the button's width, so "copied" doesn't move the sentence. */}
            <span className={agent.labels}>
              <span data-shown={!copied}>{t("authGate:agentSignInCopy")}</span>
              <span data-shown={copied}>{t("authGate:agentSignInCopied")}</span>
            </span>
          </button>
        ) : null}
      </div>
    </>
  );
  return (
    <div className={styles.form} data-auth-agent-sign-in-step={phase}>
      {phase === "number" ? (
        // A wrong number starts the field over, empty and focused.
        <AgentSignInNumber key={wrongTries} busy={busy || sending} minutes={numberMinutes} wrongTries={wrongTries}
          submit={(typed) => void confirm(typed)} />
      ) : sentenceBox}
      {phase === "capacity" ? (
        <div className={styles.notice} data-auth-agent-capacity>
          <strong>{t("authGate:sessionCapacityTitle")}</strong>
          <p>{t("authGate:sessionCapacityBody")}</p>
          <button className={styles.primary} type="button" disabled={busy}
            onClick={() => void confirm(numberHeld.current, true)}>
            {t("authGate:replaceOldestSession")}
          </button>
        </div>
      ) : over ? (
        <>
          <p className={`${styles.error} ${styles.centered}`} role="alert">
            {phase === "failed" ? sayAuthLine(error) : t(OVER_LINE[phase as keyof typeof OVER_LINE])}
          </p>
          {/* A new code is refused as this one was: the way on is another way in. */}
          {phase === "refused" ? (
            <button className={styles.primary} type="button" disabled={busy} onClick={back} autoFocus data-agent-sign-in-other-ways>
              {t("authGate:agentSignInOtherWays")}
            </button>
          ) : (
            <button className={styles.primary} type="button" disabled={busy} onClick={() => void ask()} autoFocus data-agent-sign-in-again>
              {t("authGate:agentSignInNewCode")}
            </button>
          )}
        </>
      ) : phase === "number" ? null : (
        <p className={`${styles.fieldHelp} ${styles.centered}`} role="status" aria-live="polite">
          {start ? t("authGate:agentSignInWaiting", { count: minutes }) : t("authGate:agentSignInAsking")}
        </p>
      )}
      <button className={styles.linkButton} type="button" onClick={back} disabled={busy}>{t("authGate:back")}</button>
    </div>
  );
}
