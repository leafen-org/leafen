import { useTranslation } from "react-i18next";

import type { SSODirectoryProblem, SSODirectoryProblemCode } from "@/enterpriseSCIMWire.generated";
import { displayDateTime } from "@/lib/displayDate";
import css from "./ssoDirectory.module.css";

/** What each problem says, by its code: ssoDirectory's words, given the claim or request (operation) and what it was of (detail). */
export const problemWords: Record<SSODirectoryProblemCode, string> = {
  request_refused: "ssoDirectory.problemRequestRefused",
  token_revoked: "ssoDirectory.problemTokenRevoked",
  token_expired: "ssoDirectory.problemTokenExpired",
  scim_off: "ssoDirectory.problemScimOff",
  claim_missing: "ssoDirectory.problemClaimMissing",
  claim_overage: "ssoDirectory.problemClaimOverage",
  claim_unreadable: "ssoDirectory.problemClaimUnreadable",
  claim_name_taken: "ssoDirectory.problemClaimNameTaken",
  userinfo_unanswered: "ssoDirectory.problemUserinfoUnanswered",
  userinfo_unreadable: "ssoDirectory.problemUserinfoUnreadable",
  userinfo_other_person: "ssoDirectory.problemUserinfoOther",
};

/**
 * What a connection's directory or its sign-ins' claim said in the last week
 * that couldn't be taken, newest first, each with why: a refused request in
 * the words it was answered with, which the identity provider seldom shows.
 */
export function DirectoryProblems({ problems }: { problems: SSODirectoryProblem[] }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  if (!problems.length) return null;
  return (
    <div className={css.problemsRow} data-sso-directory-problems>
      <p>{t("ssoDirectory.problemsLead")}</p>
      <ul className={css.problems}>
        {problems.map((problem) => (
          <li key={`${problem.code}:${problem.operation}:${problem.detail}`} data-sso-directory-problem={problem.code}>
            <span>{t(problemWords[problem.code], { operation: problem.operation, detail: problem.detail })}</span>
            <small>{problem.times > 1
              ? t("ssoDirectory.problemTimes", { time: displayDateTime(problem.lastAt), count: problem.times })
              : displayDateTime(problem.lastAt)}</small>
          </li>
        ))}
      </ul>
    </div>
  );
}
