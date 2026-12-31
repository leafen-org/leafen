"use client";

import { type FormEvent, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { AppSelect } from "@/components/AppSelect";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { RetentionPeriod } from "@/components/settings/RetentionPeriod";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import local from "@/components/settings/SettingsRows.module.css";
import { organizationDiscoveryExtents, type OrganizationDiscoveryExtent } from "@/organizationDiscoveryWire.generated";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import {
  type EnterpriseActionRunner,
  type EnterpriseSettingsService,
  type EnterpriseSettingsSnapshot,
} from "@/lib/enterpriseSettingsAdapter";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";
import { EvidenceUnread } from "./EvidenceUnread";
import type { EvidenceExport } from "./evidenceExport";
import { EnterpriseScopePicker, type EnterpriseScopeChoice } from "./EnterpriseScopePicker";
import { joinSentences } from "@/lib/sentenceGap";

type Shared = {
  busy: string;
  result: EnterpriseActionResult;
  runAction: EnterpriseActionRunner;
  service: EnterpriseSettingsService;
  snapshot: EnterpriseSettingsSnapshot;
};

/**
 * "감사 로그": how long its records stay, and where to take them out — the
 * organization's audit log, filtered as it is read (one place to export).
 */
export function EnterpriseAuditExports({ busy, result, runAction, service, snapshot, onOpenAuditLog }: Shared & {
  onOpenAuditLog?(): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const retention = snapshot.auditRetention.retentionDays;
  return (
    <section className={styles.section} role="region" aria-label={t("enterpriseAuditTitle")} data-enterprise-audit>
      <div className={styles.sectionTitle}>{t("enterpriseAuditTitle")}</div>
      <RetentionPeriod kind="auditLog" days={retention} usual={0} title={t("enterpriseRetention")} help={t("enterpriseRetentionDescription")} disabled={busy === "audit"}
        save={async (retentionDays) => Boolean(await runAction("audit", (context) => service.updateAuditRetention(context, { retentionDays })))} />
      {onOpenAuditLog ? (
        <div className={styles.securityRow}>
          <div className={styles.securityInstruction}>
            <strong>{t("enterpriseExportAudit")}</strong>
            <span>{t("enterpriseExportAuditWhere")}</span>
          </div>
          <button type="button" className={local.rowButton} data-audit-export-open onClick={onOpenAuditLog}>
            {t("enterpriseOpenAuditLog")}
          </button>
        </div>
      ) : null}
      <EnterpriseActionFeedback result={result} actions={["audit"]} />
    </section>
  );
}

/** "증거 자료": a search over the organization's content, its answer as a file. */
export function EnterpriseDiscovery({ organizationId, busy, result, snapshot, evidence }: Pick<Shared, "busy" | "result" | "snapshot"> & {
  organizationId: string;
  evidence: EvidenceExport;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [extent, setExtent] = useState<OrganizationDiscoveryExtent>(organizationDiscoveryExtents.page);
  const [custodians, setCustodians] = useState<EnterpriseScopeChoice[]>([]);
  const queryRef = useRef<HTMLInputElement>(null);
  const working = busy === "discovery";
  // What the file holds, said by the row and again as it is made.
  const what = joinSentences([t("enterpriseDiscoveryDescription"), t("enterpriseDiscoveryVersions"), t("enterpriseDiscoveryHeldComments")]);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const input = { query: query || undefined, extent: query.trim() ? extent : undefined, userIds: custodians.map((choice) => choice.id) };
    if (!await evidence.make("discovery", input)) return;
    setQuery("");
    setExtent(organizationDiscoveryExtents.page);
    setCustodians([]);
    setOpen(false);
  };
  return (
    <section className={styles.section} role="region" aria-label={t("enterpriseDiscoveryTitle")} data-enterprise-discovery>
      <div className={styles.sectionTitle}>{t("enterpriseDiscoveryTitle")}</div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("enterpriseExportDiscovery")}</strong>
          <span>{what}</span>
          <span>{t("enterpriseDiscoveryCount", { count: evidence.count })}</span>
        </div>
        <button type="button" className={local.rowButton} data-discovery-open onClick={() => setOpen(true)}>
          {t("enterpriseExportDiscovery")}
        </button>
      </div>
      <EnterpriseActionFeedback result={open ? { ...result, action: "" } : result} actions={["discovery"]} />
      <EvidenceUnread evidence={evidence} from="discovery" busy={working} />
      {open ? (
        <SettingsFormDialog title={t("enterpriseExportDiscovery")} busy={working} wide initialFocus={queryRef} onClose={() => setOpen(false)}>
          <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-discovery-dialog>
            <p className={dialogs.dialogNote}>{what}</p>
            <label className={local.dialogField}>
              {t("enterpriseSearchTerms")}
              <input ref={queryRef} value={query} onChange={(event) => setQuery(event.target.value)} />
            </label>
            {/* How much of what the words are found on comes: the file says it too, in these words (organization/organization_discovery_extent.go). */}
            {query.trim() ? (
              <>
                <div className={local.switchRow}>
                  {t("enterpriseDiscoveryExtent")}
                  <AppSelect aria-label={t("enterpriseDiscoveryExtent")} look="setting" value={extent} menuWidth={220} data-discovery-extent
                    onChange={(event) => setExtent(event.target.value as OrganizationDiscoveryExtent)}>
                    <option value={organizationDiscoveryExtents.page}>{t("enterpriseDiscoveryExtentPage")}</option>
                    <option value={organizationDiscoveryExtents.match}>{t("enterpriseDiscoveryExtentMatch")}</option>
                  </AppSelect>
                </div>
                <p className={dialogs.dialogNote} data-discovery-extent-help={extent}>
                  {t(extent === organizationDiscoveryExtents.page ? "enterpriseDiscoveryExtentPageHelp" : "enterpriseDiscoveryExtentMatchHelp")}
                </p>
              </>
            ) : null}
            <EnterpriseScopePicker kind="custodian" organizationId={organizationId} workspaces={snapshot.workspaces}
              label={t("enterpriseCustodianIds")} selected={custodians} onChange={setCustodians} />
            <EnterpriseActionFeedback result={result} actions={["discovery"]} />
            <div className={dialogs.dialogActions}>
              <button type="button" className={dialogs.cancel} disabled={working} onClick={() => setOpen(false)}>{t("common:actions.cancel")}</button>
              <button type="submit" className={dialogs.primary} disabled={working}>{t("enterpriseExportDiscoveryRun")}</button>
            </div>
          </form>
        </SettingsFormDialog>
      ) : null}
    </section>
  );
}
