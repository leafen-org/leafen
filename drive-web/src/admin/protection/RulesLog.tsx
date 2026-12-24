// The console's rule log events: which data protection rule found what in
// which file, and what came of it.
import { useEffect, useState } from "react";
import { t, type MessageKey } from "../../i18n";
import { adminApi } from "../adminApi";
import { LogPage, stamp, type LogLine } from "../LogPage";
import type { ScreenProps } from "../useAdmin";
import { protectionApi, type ActionType, type Rule, type Severity } from "./protectionApi";
import { actions, severities, typeName } from "./protectionWords";
import { listed } from "../../i18n/joined";

const events: Record<string, MessageKey> = { content_matched: "dlp.log.matched", content_unmatched: "dlp.log.unmatched", action_complete: "dlp.log.acted" };
const outcomes: Record<string, MessageKey> = { BLOCKED: "dlp.log.blocked", WARNED: "dlp.log.warned", SHARED: "dlp.log.shared" };
const heads: MessageKey[] = ["admin.log.date", "dlp.log.rule", "admin.log.event", "dlp.actionFor", "admin.driveLog.name", "dlp.log.detectors", "dlp.severityName", "admin.log.actor", "admin.driveLog.owner", "dlp.log.whom", "dlp.log.scan"];

/** The detectors an event names, the data types in the console's words. */
const found = (text: string) => listed(text.split(", ").filter(Boolean).map((each) => each.replace(/^[A-Z][A-Z0-9_]+(?= \()/, (name) => typeName(name))));

export function RulesLog({ notify, open }: ScreenProps) {
  // The page is drawn at once, as every log's; the rules fill its filter as they come.
  const [rules, setRules] = useState<Rule[]>([]);
  useEffect(() => void protectionApi.rules().then((answer) => setRules(answer.rules), () => undefined), []);
  // Opened from a rule, the log is of it alone, named once the rules are read.
  const [asked] = useState(() => new URLSearchParams(window.location.search).get("rule") ?? "");
  return (
    <LogPage path="reporting/audit/rules" file="rules-log" wide notify={notify} open={open} first={asked ? { rule: { value: asked, shown: "" } } : undefined}
      filters={[
        { id: "date", label: "admin.log.date", kind: "dates" },
        { id: "rule", label: "dlp.log.rule", kind: "choice", options: rules.map((rule) => ({ value: rule.id, label: rule.displayName })) },
        { id: "event", label: "admin.log.event", kind: "choice", options: Object.entries(events).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "actor", label: "admin.log.actor", kind: "person" },
        { id: "title", label: "admin.driveLog.name", kind: "text" },
        { id: "severity", label: "dlp.severityName", kind: "choice", options: Object.entries(severities).map(([value, label]) => ({ value, label: t(label) })) },
      ]}
      heads={heads.map((label) => ({ label, kind: label === "dlp.log.rule" ? "opens" : label === "admin.log.actor" ? "actor" : undefined }))}
      read={async (on, asked) => {
        const filters = [on.rule && `rule_id==${on.rule.value}`, on.severity && `severity==${on.severity.value}`].filter(Boolean).join(",");
        const answer = await adminApi.log("rules", { ...asked, eventName: on.event?.value ?? "", query: on.title?.value ?? "", filters });
        return {
          next: answer.nextPageToken,
          lines: answer.items.flatMap((activity) => activity.events.map((act, at): LogLine => {
            const of = (name: string) => act.parameters.find((each) => each.name === name)?.value ?? "";
            const action = of("triggered_action") as ActionType;
            const did = [of("rule_type") === "TRUST" ? t("trust.title") : action in actions && t(actions[action]), of("outcome") in outcomes && t(outcomes[of("outcome")])].filter(Boolean).join(" — ");
            const cells = [stamp(activity.id.time), of("rule_name"), act.name in events ? t(events[act.name]) : act.name, did,
              of("doc_title"), found(of("matched_detectors")), t(severities[(of("severity") || "LOW") as Severity]), activity.actor.email || activity.actor.displayName, of("owner"),
              of("recipients") === "anyone" ? t("share.anyone") : of("recipients"), of("scan_type") && t(of("scan_type") === "CONTINUOUS_SCAN" ? "dlp.log.everyFile" : "dlp.log.changedFile")];
            return { id: `${activity.id.uniqueQualifier}-${at}`, cells, facts: [...heads.map((name, index): [string, string] => [t(name), cells[index]]), [t("admin.driveLog.id"), of("doc_id")], [t("dlp.log.ruleId"), of("rule_id")]] };
          })),
        };
      }} />
  );
}
