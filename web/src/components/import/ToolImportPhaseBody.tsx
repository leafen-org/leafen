import { useTranslation } from "react-i18next";

import type { Session } from "../../types";
import { FailureDetails } from "../FailureDetails";
import { ToolMigrationView } from "./ToolMigrationView";
import { UploadProgressBar } from "./UploadProgressBar";
import type { ToolImportPhase } from "./useToolImport";
import importStyles from "./ImportDialog.module.css";

/**
 * A bundle's way in once Leafen has it (useToolImport): the place it goes
 * into made and filled, then the migration's draft, run and report, or what
 * stopped it — the same in a tool's window and in a Leafen file's.
 */
export function ToolImportPhaseBody({ phase, session, workspaceId, onDone }: {
  phase: Exclude<ToolImportPhase, { kind: "app" }>;
  session: Session;
  workspaceId: string;
  onDone(): void;
}) {
  const { t } = useTranslation("importDialog");
  if (phase.kind === "staging") {
    return (
      <div className={importStyles.jobPanel} role="status" data-tool-import-staging={phase.step}>
        <strong>{t(`importDialog:tools.staging.${phase.step}`)}</strong>
        <UploadProgressBar className={importStyles.progressTrack} label={t(`importDialog:tools.staging.${phase.step}`)}
          progress={{ phase: phase.step === "place" ? "preparing" : "uploading", percent: phase.percent }} />
        <p>{t(phase.again ? "importDialog:tools.stagingLeadAgain" : "importDialog:tools.stagingLead")}</p>
      </div>
    );
  }
  if (phase.kind === "migrate") {
    return <ToolMigrationView source={phase.source} earlier={phase.earlier} session={session} workspaceId={workspaceId} onDone={onDone} />;
  }
  // What a refused bundle got wrong, in the format's own English, is folded
  // under the person's words: for whoever makes it, or an agent asked about it.
  return <>
    <div className={importStyles.serverStatus} role="alert" data-error data-tool-import-failed>{phase.message}</div>
    {phase.finding ? <FailureDetails failure={phase.finding} label={t("importDialog:tools.refusalDetails")} data-tool-import-finding="" /> : null}
  </>;
}
