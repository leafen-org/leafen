import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { AppSchedule } from "@/appPlatformWire.generated";
import { appText } from "./administratorAppsApi";
import { describeAppCron } from "./appPermissionWords";
import styles from "./AdministratorApps.module.css";
import rowStyles from "./AppScheduleRow.module.css";
import { AppSelect } from "@/components/AppSelect";
import { SwitchMark } from "@/components/Switch";
import { deviceTimeZone } from "@/lib/dateReminders";
import { gmtOffsetText, timeZoneLabel, timeZoneSearchRank } from "@/lib/timeZones";
import { useTimeZoneChoices } from "@/lib/useTimeZoneChoices";
import { ownWords } from "@/lib/textDirection";

// The server's "UTC+09:00" as the time zone choices write offsets
// ("(GMT+9:00) 서울", "GMT+05:30"; 2026-10-19: the two forms stood side by side).
function gmtOffset(zone: string) {
  const match = /^UTC([+-])(\d{2}):(\d{2})$/u.exec(zone);
  return match ? gmtOffsetText(match[1], match[2], match[3]) : zone;
}

/**
 * One of an app's schedules for the administrator (docs/app-platform.md
 * 11): on or off, and the time zone its cron runs in — the app's own
 * choice (its declared zone, else each person's for a per-person schedule,
 * else the server's), the server's, or another — from the zone list the
 * person's own time zone setting offers, each zone by its place over its
 * offset, a few letters typed finding one ("Seoul", "서울", "gmt+9"): the zone
 * chosen first, else the person's own, then every other.
 */
export function AppScheduleRow({ schedule, serverZone, busy, when, onChange }: {
  schedule: AppSchedule;
  serverZone: string;
  busy: boolean;
  when: (at: number) => string;
  onChange: (change: { enabled?: boolean; timeZone?: string }) => void;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "workspaceSettingsDialog"]);
  const server = t("apps.jobs.zone.server", { offset: gmtOffset(serverZone) });
  // A zone reads as its list writes it, "(GMT+9:00) 서울", on the row as on its choice.
  const appDefault = schedule.declaredTimeZone ? timeZoneLabel(schedule.declaredTimeZone) : schedule.perPerson ? t("apps.jobs.zone.eachPerson") : server;
  const zone = schedule.timeZone === "server" ? server : schedule.timeZone ? timeZoneLabel(schedule.timeZone) : appDefault;
  const name = appText(schedule.name ?? {}, i18n.language) || schedule.key;
  const chosenZone = schedule.timeZone && schedule.timeZone !== "server" ? schedule.timeZone : "";
  const zoneChoices = useTimeZoneChoices(chosenZone || deviceTimeZone(), true);
  const zoneOptions = useMemo(() => zoneChoices.map(({ zone, place, offset, label }) => (
    <option key={zone} value={zone} data-description={offset} data-trigger-label={label}>{place}</option>
  )), [zoneChoices]);
  return (
    <div className={styles.jobRow} data-app-schedule={schedule.key}>
      <span className={styles.secretName}>
        <strong {...ownWords()}>{name}</strong>
        <span title={schedule.cron}>{[t("apps.jobs.cronZone", { cron: describeAppCron(schedule.cron, t, i18n.language), zone }), ...(schedule.perPerson && (schedule.timeZone || schedule.declaredTimeZone) ? [t("apps.jobs.perPerson")] : []),
          ...(schedule.optedOut ? [t("apps.jobs.optedOut", { count: schedule.optedOut })] : []),
          schedule.lastQueuedAt ? t("apps.jobs.lastQueued", { date: when(schedule.lastQueuedAt) }) : t("apps.jobs.never")].join(" · ")}</span>
        <label className={rowStyles.zone}>
          <span>{t("apps.jobs.zone.label")}</span>
          <AppSelect aria-label={t("apps.jobs.zone.label")} value={schedule.timeZone} disabled={busy} data-app-schedule-zone={schedule.key}
            onChange={(event) => onChange({ timeZone: event.target.value })}
            search={{ ariaLabel: t("workspaceSettingsDialog:timeZoneSearch"), placeholder: t("workspaceSettingsDialog:timeZoneSearch"),
              noResultsLabel: t("workspaceSettingsDialog:timeZoneNone"),
              rank: (option, query) => timeZoneSearchRank({ offset: option.description ?? "", place: option.label, zone: option.value }, query) }}>
            <option value="">{t("apps.jobs.zone.default", { zone: appDefault })}</option>
            <option value="server">{server}</option>
            {zoneOptions}
          </AppSelect>
        </label>
      </span>
      {/* On or off as it turns, at the row's end as 설정's switches. */}
      <button type="button" role="switch" aria-checked={schedule.enabled} aria-label={name} disabled={busy} className={rowStyles.toggle}
        onClick={() => onChange({ enabled: !schedule.enabled })}>
        <SwitchMark on={schedule.enabled} />
      </button>
    </div>
  );
}
