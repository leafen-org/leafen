import { useTranslation } from "react-i18next";
import type { AppAgentChange } from "@/appPlatformWire.generated";
import styles from "./AdministratorApps.module.css";
import reviewStyles from "./AppPackageReviewDialog.module.css";
import { listed } from "@/lib/sentenceGap";
import { rangeArrow } from "@/components/database/dateShapes";
import { ownWords } from "@/lib/textDirection";

// Texts that read as a sentence or more stand on lines of their own; a
// name's before and after stay on one line.
const longFields = new Set(["description", "template"]);

/**
 * What another version changes in the words agents are given as the app's
 * own (the server's appAgentWordChanges): the actions they may call — new,
 * dropped, or with another name, description or input — the agent's
 * summary and instructions, and its resources and prompts. What it said
 * before is struck through beside what it says now, so the administrator
 * sees what approving the update again is for. Each line has the review's
 * one grey dot, as the data changes beside it do.
 */
export function AppAgentChanges({ changes }: { changes: readonly AppAgentChange[] }) {
  const { t } = useTranslation("serverConsole");
  if (!changes.length) return null;
  const label = (change: AppAgentChange) => {
    const values = { name: change.name };
    if (change.part === "summary" || change.part === "instructions") return t(`apps.agentWords.${change.part}`);
    return t(`apps.agentWords.${change.part}.${change.change === "change" ? change.field ?? "name" : change.change}`, values);
  };
  const input = (change: AppAgentChange) => [
    change.inputAdded?.length ? t("apps.agentWords.input.added", { names: listed(change.inputAdded) }) : "",
    change.inputChanged?.length ? t("apps.agentWords.input.changed", { names: listed(change.inputChanged) }) : "",
    change.inputRemoved?.length ? t("apps.agentWords.input.removed", { names: listed(change.inputRemoved) }) : "",
  ].filter(Boolean).join(" · ") || t("apps.agentWords.input.form");
  const long = (change: AppAgentChange) => change.part === "summary" || change.part === "instructions" || longFields.has(change.field ?? "") ||
    change.change === "add";
  return (
    <>
      <div className={styles.permissionsTitle}>{t("apps.agentWords.title")}</div>
      <ul className={styles.permissions} data-app-agent-changes>
        {changes.map((change, index) => (
          <li key={`${index}:${change.part}:${change.key}:${change.field ?? change.change}`}
            data-app-agent-change={`${change.part}:${change.change}${change.field ? `:${change.field}` : ""}`}>
            <span className={change.change === "remove" && change.part !== "summary" && change.part !== "instructions" ? reviewStyles.dropped : undefined}>
              {label(change)}
            </span>
            {change.change === "add" && (change.part === "summary" || change.part === "instructions")
              ? <span className={reviewStyles.added}>{t("apps.review.permissionAdded")}</span> : null}
            {change.field === "input" ? <span>{": "}{input(change)}</span> : long(change) ? (
              <>
                {change.before ? <span className={`${reviewStyles.agentText} ${reviewStyles.dropped}`} data-app-agent-before>{change.before}</span> : null}
                {change.after ? <span className={reviewStyles.agentText} data-app-agent-after>{change.after}</span> : null}
              </>
            ) : change.before || change.after ? (
              <span>
                {": "}
                {change.before ? <span className={reviewStyles.dropped} {...ownWords()} data-app-agent-before>{change.before}</span> : null}
                {change.before && change.after ? ` ${rangeArrow()} ` : null}
                {change.after ? <span {...ownWords()} data-app-agent-after>{change.after}</span> : null}
              </span>
            ) : null}
          </li>
        ))}
      </ul>
    </>
  );
}
