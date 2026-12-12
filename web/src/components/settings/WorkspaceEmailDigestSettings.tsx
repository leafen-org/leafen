import { SwitchMark } from "@/components/Switch";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { useShownChanges } from "@/lib/shownChanges";
import { updateWorkspaceEmailDigests, useWorkspaceEmailDigests, type WorkspaceEmailDigests } from "@/lib/workspaceEmailDigests";
import type { Session, Workspace } from "@/types";
import { styles as settingsStyles } from "./workspaceSettingsOverviewStyles";

const SWITCHES = [
  { key: "workspaceDigest", label: "workspaceDigestAllowedField", description: "workspaceDigestAllowedDescription" },
  { key: "pageUpdates", label: "pageUpdatesDigestAllowedField", description: "pageUpdatesDigestAllowedDescription" },
] as const;

/**
 * "이메일" under 일반:
 * the owner's switches allowing the workspace digest and the page update
 * digests, each on at first. Off, its members' own switches show off (lib/
 * workspaceEmailDigests.ts). A switch turns as it is pressed and is put back
 * with why if the server refuses (lib/shownChanges.ts).
 */
export function WorkspaceEmailDigestSettings({ session, workspace }: { session: Session; workspace: Workspace }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { digests, set } = useWorkspaceEmailDigests(session, workspace.id);
  const pending = useShownChanges<WorkspaceEmailDigests>();
  const [error, setError] = useState("");
  // The switches wait for the workspace's read, their words in place (a read that failed showed them all on).
  const shown = digests ? { ...digests, ...pending.shown } : null;

  function change(key: keyof WorkspaceEmailDigests) {
    if (!shown) return;
    const next = { [key]: !shown[key] };
    setError("");
    void pending.change(next, async () => set(await updateWorkspaceEmailDigests(session, workspace.id, next)))
      .catch((failure: unknown) => setError(settingsErrorMessage(failure, t("errUpdateEmailDigests"))));
  }

  return (
    <div data-workspace-email-digests>
      {SWITCHES.map(({ key, label, description }) => (
        <div key={key} className={settingsStyles.securityRow} data-workspace-email-digest={key}>
          <div className={settingsStyles.securityInstruction}>
            <strong>{t(label)}</strong>
            <span>{t(description)}</span>
          </div>
          {shown ? <button type="button" role="switch" aria-checked={shown[key]} aria-label={t(label)}
            data-waiting-note={pending.note(key)} onClick={() => change(key)}>
            <SwitchMark on={shown[key]} />
          </button> : null}
        </div>
      ))}
      {error ? <div className={settingsStyles.errorText} role="alert">{error}</div> : null}
    </div>
  );
}
