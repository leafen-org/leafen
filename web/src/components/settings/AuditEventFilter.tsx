import { useContext, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { MenuSelect } from "@/components/database/MenuSelect";
import selectStyles from "@/components/database/MenuSelect.module.css";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { organizationAuditBounds } from "@/organizationAuditWire.generated";
import { auditKindsAsked, auditKindsFilter } from "./organizationAuditReads";
import { SettingsChevron } from "./SettingsChevron";
import { InSettingsContext } from "./settingsSurface";
import { SettingsChoiceSheet } from "./SettingsTouchChoice";

/**
 * The audit log's filter by kind of event: any number of them, each ticked in
 * a searched list that stays open, and once some are, whether the log shows
 * only those or everything but them.
 */
export function AuditEventFilter({ kinds, value, onChange }: {
  /** Every kind the log names, by what the server's filter calls it. */
  kinds: ReadonlyMap<string, string>;
  value: string;
  onChange(value: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [open, setOpen] = useState(false);
  const inSettings = useContext(InSettingsContext), touch = useSidebarLayout(true).touch && inSettings;
  const { kinds: chosen, left } = auditKindsAsked(value);
  const full = chosen.length >= organizationAuditBounds.filterKinds;
  const options = useMemo(() => [...kinds].sort(([, a], [, b]) => a.localeCompare(b))
    .map(([kind, label]) => ({ value: kind, label, disabled: full && !chosen.includes(kind) })), [kinds, full, value]);
  const choose = (next: string[]) => onChange(auditKindsFilter(next, left));
  const shown = chosen.length === 0 ? t("auditAllEvents") : chosen.length === 1 ? kinds.get(chosen[0]) ?? chosen[0]
    : t("auditSomeEvents", { count: chosen.length });
  const search = { ariaLabel: t("auditFindEvents"), placeholder: t("auditFindEvents"), noResultsLabel: t("noSearchResults") };
  const words = <span className={selectStyles.menuSelectLabel}>{shown}</span>;
  return (
    <>
      <span data-app-select data-audit-action data-value={value}>
        {touch ? (
          <span className={selectStyles.menuSelect}>
            <button type="button" className={selectStyles.menuSelectButton} data-notion-select-button="" aria-label={t("ariaFilterAudit")} aria-haspopup="dialog"
              aria-expanded={open} onClick={() => setOpen(true)}>{words}<SettingsChevron /></button>
            {open ? <SettingsChoiceSheet title={t("ariaFilterAudit")} value="" options={options} search={search}
              several={{ values: chosen, onChange: choose }} onPick={() => undefined} onClose={() => setOpen(false)} /> : null}
          </span>
        ) : <MenuSelect ariaLabel={t("ariaFilterAudit")} value="" options={options} search={search} menuFitsWords buttonContent={words}
          multiple={{ values: chosen, onChange: choose }} onChange={() => undefined} />}
      </span>
      {chosen.length ? (
        <AppSelect value={left ? "left" : "only"} aria-label={t("auditEventsShown")} data-audit-events-shown menuFitsWords
          onChange={(event) => onChange(event.target.value === "all" ? "" : auditKindsFilter(chosen, event.target.value === "left"))}>
          <option value="only">{t("auditEventsOnly")}</option>
          <option value="left">{t("auditEventsLeft")}</option>
          <option value="all">{t("auditEventsAll")}</option>
        </AppSelect>
      ) : null}
    </>
  );
}
