import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";

import { authErrorCodes } from "@/authWire.generated";
import type { OIDCTrial } from "@/enterpriseSAMLWire.generated";
import type { Session } from "@/types";
import local from "@/components/settings/SettingsRows.module.css";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { tryConnectionOIDC } from "../connectionOIDCApi";
import { problemWords } from "./DirectoryProblems";
import css from "./ssoDirectory.module.css";
import { listed } from "@/lib/sentenceGap";

// The ways a trial ends with the person logged in.
const WORKS = new Set<OIDCTrial["outcome"]>(["linked", "directory", "email", "choice", "new"]);

/** Whether the login would let the person in: anything else is a failure to fix. */
function trialWorks(trial: OIDCTrial) {
  return trial.status !== "failed" && WORKS.has(trial.outcome);
}

/** Whose login it would be, or why it wouldn't be one, in a sentence. */
function trialSentence(t: TFunction, trial: OIDCTrial): string {
  if (trial.status === "failed") {
    const [code = "", stage = ""] = (trial.errorCode ?? "").split(":");
    if (stage === "token-exchange") return t("ssoOidc.trial.exchangeFailed");
    if (code === "access_denied") return t("ssoOidc.trial.denied");
    return t("ssoOidc.trial.failed", { code: stage || code });
  }
  const account = trial.account ? (trial.account.email || trial.account.name) : "";
  switch (trial.outcome) {
    case "linked": return t("ssoOidc.trial.linked", { account });
    case "directory": return t("ssoOidc.trial.directory", { account });
    case "email": return t("ssoOidc.trial.email", { account });
    case "choice": return t("ssoOidc.trial.choice", { email: trial.email ?? "" });
    case "new": return t("ssoOidc.trial.new");
    default: break;
  }
  if (trial.errorCode === authErrorCodes.providerEmailUnverified) return t(trial.email ? "ssoOidc.trial.unverified" : "ssoOidc.trial.noEmail");
  if (trial.errorCode === authErrorCodes.providerIdentityDenied) return t("ssoOidc.trial.outsideDomains");
  return t("ssoOidc.trial.signupClosed");
}

/** The company groups the login's claim would give, or why it gives none; nothing where the connection takes no claim. */
function trialGroups(t: TFunction, trial: OIDCTrial): string {
  // Why userinfo gave nothing says it for the groups too.
  if (!trial.groupsClaim || (trial.groupsProblem && trial.groupsProblem === trial.userinfoProblem)) return "";
  if (trial.groupsProblem) return t(problemWords[trial.groupsProblem], { operation: trial.groupsClaim, detail: "" });
  return trial.groups?.length ? t("ssoDirectory.trialGroups", { groups: listed(trial.groups) }) : t("ssoDirectory.trialNoGroups", { claim: trial.groupsClaim });
}

/**
 * "시험 로그인": the trip to the provider and back with the saved settings,
 * which logs no one in and keeps nothing of the person. A trial that couldn't
 * start, or whose person wouldn't get in, says so in the error colour, as the
 * mail settings' test message does; one that works reads as the row's words.
 */
export function ConnectionOIDCTrial({ session, connectionId }: { session: Session; connectionId: string }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [running, setRunning] = useState(false);
  const [trial, setTrial] = useState<OIDCTrial | null>(null);
  const [failed, setFailed] = useState("");
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => { gone.current = true; };
  }, []);

  async function run() {
    setRunning(true);
    setTrial(null);
    setFailed("");
    try {
      const went = await tryConnectionOIDC(session, connectionId, () => gone.current);
      if (!gone.current) setTrial(went);
    } catch (error) {
      if (!gone.current) setFailed(settingsErrorMessage(error, t("ssoOidc.trial.notStarted")));
    } finally {
      if (!gone.current) setRunning(false);
    }
  }

  return (
    <div className={styles.securityRow} data-oidc-trial={trial ? trial.outcome ?? trial.status : undefined}>
      <div className={styles.securityInstruction}>
        <strong>{t("ssoOidc.trial.title")}</strong>
        <span>{t(running ? "ssoOidc.trial.running" : "ssoOidc.trial.description")}</span>
        <span role="status" aria-live="polite" data-oidc-trial-result={trial && trialWorks(trial) ? "" : undefined}>
          {trial && trialWorks(trial) ? trialSentence(t, trial) : ""}
        </span>
        {trial && !trialWorks(trial) ? (
          <p className={css.trialFailed} role="alert" data-error data-oidc-trial-result>{trialSentence(t, trial)}</p>
        ) : null}
        {trial?.userinfoProblem ? (
          <span role="status" data-oidc-trial-userinfo>{t(problemWords[trial.userinfoProblem], { detail: trial.userinfoDetail ?? "" })}</span>
        ) : null}
        {trial && trialGroups(t, trial) ? <span role="status" data-oidc-trial-groups>{trialGroups(t, trial)}</span> : null}
        {failed ? <p className={css.trialFailed} role="alert" data-error data-oidc-trial-failed>{failed}</p> : null}
        {trial?.claims ? (
          <details className={local.received} data-oidc-trial-claims>
            <summary>{t("ssoOidc.trial.received")}</summary>
            <pre>{trial.claims}</pre>
          </details>
        ) : null}
      </div>
      <button type="button" className={styles.secondaryButton} disabled={running} data-oidc-trial-run onClick={() => void run()}>
        {t("ssoOidc.trial.run")}
      </button>
    </div>
  );
}
