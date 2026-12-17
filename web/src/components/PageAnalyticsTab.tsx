import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { MenuSelect } from "@/components/database/MenuSelect";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { CalendarIcon, SparkleMagnifyingGlassIcon } from "@/icons/leafen";
import { activeDateLocale, countText } from "@/lib/i18n";
import {
  keptAnalyticsRanges,
  pageAnalyticsFailureMessage,
  type PageAnalyticsPanelService,
  type PageAnalyticsPreferences,
  type PageAnalyticsReadResult,
} from "@/lib/pageAnalyticsView";
import { PageAnalyticsChart } from "./PageAnalyticsChart";
import styles from "./PageAnalyticsPanel.module.css";
import { displayDateTime } from "@/lib/displayDate";
import { GuideInlineLink, GuidePanelFoot } from "@/components/GuideHelp";

// The analytics tab: "조회수 (총 N회)" with the
// period, the views by day, who viewed with the page's (or database item's,
// or inline database's opened alone) "내 조회 기록 표시",
// and the editors — who made the page and who edited it lately. With no
// views in the period it is only "페이지 애널리틱스 없음" in the middle of the
// tab; a period chosen here keeps its head so
// another can be chosen. The workspace's analytics switches are in Settings ›
// General; the account's own view history in My settings.

const RANGES = [7, 28, 90, 365] as const;

/** "8초 전", "3일 전": how long ago, in the reader's language. */
function ago(value: string, locale: string) {
  const at = new Date(value).getTime();
  if (Number.isNaN(at)) return "";
  const seconds = Math.max(0, Math.round((Date.now() - at) / 1000));
  const format = new Intl.RelativeTimeFormat(locale, { numeric: "always" });
  for (const [unit, size, below] of [["second", 1, 60], ["minute", 60, 60 * 60], ["hour", 3600, 86400], ["day", 86400, 30 * 86400],
    ["month", 30 * 86400, 365 * 86400]] as const) {
    if (seconds < below) return format.format(-Math.floor(seconds / size), unit);
  }
  return format.format(-Math.floor(seconds / (365 * 86400)), "year");
}

export function PageAnalyticsTab({ pageId, rowId, containerId, workspaceId, service }: {
  pageId: string;
  rowId?: string;
  /** An inline database opened alone, whose own analytics these are. */
  containerId?: string;
  workspaceId: string;
  service: PageAnalyticsPanelService;
}) {
  const { t } = useTranslation(["pageAnalytics", "updatesPanel"]);
  const [range, setRange] = useState(28);
  const [rangeChosen, setRangeChosen] = useState(false);
  const [analytics, setAnalytics] = useState<PageAnalyticsReadResult | null>(null);
  const [preferences, setPreferences] = useState<PageAnalyticsPreferences | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const locale = activeDateLocale();

  useEffect(() => {
    let cancelled = false;
    setError(null);
    service.getAnalytics(pageId, range, { rowId, containerId }).then((next) => {
      if (!cancelled) setAnalytics(next);
    }).catch((caught) => {
      if (!cancelled) setError(pageAnalyticsFailureMessage(caught, "analytics.read"));
    });
    return () => { cancelled = true; };
  }, [containerId, pageId, range, rowId, service]);

  // A range longer than the organization keeps isn't offered.
  const ranges = keptAnalyticsRanges(RANGES, analytics?.retentionDays ?? 0);
  useEffect(() => {
    if (!(ranges as readonly number[]).includes(range)) setRange(ranges[ranges.length - 1]);
  }, [range, ranges]);

  useEffect(() => {
    let cancelled = false;
    service.getPreferences(workspaceId, pageId, { rowId, containerId }).then((next) => {
      if (!cancelled) setPreferences(next);
    }).catch((caught) => {
      if (!cancelled) setError(pageAnalyticsFailureMessage(caught, "preferences.read"));
    });
    return () => { cancelled = true; };
  }, [containerId, pageId, rowId, service, workspaceId]);

  // "허용하기" / "허용하지 않음" for this page, which stays as chosen with the
  // account's own setting off.
  const allowOnPage = async (allowed: boolean) => {
    if (!preferences || saving) return;
    const previous = preferences;
    setPreferences({ ...preferences, pageIdentifiedHistoryEnabled: allowed });
    setSaving(true);
    setError(null);
    try {
      await service.updatePreferences({ workspaceId, pageId, ...(rowId ? { rowId } : containerId ? { containerId } : {}),
        identifiedHistoryEnabled: previous.identifiedHistoryEnabled, pageIdentifiedHistoryEnabled: allowed });
    } catch (caught) {
      setPreferences(previous);
      setError(pageAnalyticsFailureMessage(caught, "preferences.update"));
    } finally {
      setSaving(false);
    }
  };

  const name = (displayName: string | null) => displayName || t("memberFallback");
  // An app's own account among the editors reads "〈앱〉 (앱)" with an app's face, as in the page's history.
  const person = (key: string, userId: string, displayName: string | null, at: string, app = false) => (
    <li key={key}>
      <span className={styles.face}><PersonAvatar userId={userId} name={name(displayName)} size={18} bot={app || undefined} /></span>
      <span className={styles.personName}>{app && displayName ? t("updatesPanel:versions.byApp", { name: displayName }) : name(displayName)}</span>
      <time className={styles.personAgo} dateTime={at} title={displayDateTime(at, locale)}>{ago(at, locale)}</time>
    </li>
  );

  const empty = analytics !== null && analytics.totalViews === 0;
  const emptyNote = (
    <div className={styles.empty}>
      <div className={styles.emptyHead}>
        <SparkleMagnifyingGlassIcon size="card" />
        <p className={styles.emptyHeading}>{t("empty.heading")}</p>
      </div>
      <p className={styles.emptyDescription}>{t("empty.description")}</p>
    </div>
  );
  if (empty && !rangeChosen) {
    return <><div className={styles.content} role="tabpanel" data-empty="alone">{emptyNote}</div><GuidePanelFoot place="analytics" /></>;
  }

  const historyWords = preferences?.viewDisplay === "shown" ? t("organizationShowsEveryone") : t("pageIdentifiedHistoryDescription");
  return (<>
    <div className={styles.content} role="tabpanel" data-empty={empty ? "period" : undefined}>
      <div className={styles.viewsHead}>
        <h3>{t("views")} <span>{t("viewsTotal", { count: analytics?.totalViews ?? 0, total: countText(analytics?.totalViews ?? 0) })}</span></h3>
        <MenuSelect ariaLabel={t("period")} value={String(range)} className={styles.selectFit} buttonClassName={styles.rangeButton}
          options={ranges.map((days) => ({ value: String(days), label: t(`ranges.${days}`), icon: <CalendarIcon size="small" /> }))}
          onChange={(value) => { setRangeChosen(true); setRange(Number(value)); }} />
      </div>
      {error && <p className={styles.error} role="alert">{error}</p>}
      {!analytics && !error && <p className={styles.muted}>{t("loading")}</p>}
      {empty ? emptyNote : <>
        {/* A new period starts with no day pointed at. */}
        {analytics && <PageAnalyticsChart key={analytics.rangeDays} days={analytics.days} range={analytics.rangeDays} today={analytics.today} made={analytics.creator?.at} />}

        <section className={styles.section}>
          <h3>{t("viewers")}</h3>
          {/* A database item has its own; where the organization names no one, there is none to choose. */}
          {preferences && preferences.viewDisplay !== "hidden" ? (
            <div className={styles.historyCard}>
              <span>
                <strong>{t("pageIdentifiedHistory")}</strong>
                <small>{historyWords}<GuideInlineLink place="analytics" after={historyWords} /></small>
              </span>
              <MenuSelect ariaLabel={t("pageIdentifiedHistory")} className={styles.selectFit} buttonClassName={styles.historyButton}
                value={preferences.pageIdentifiedHistoryEnabled ? "allow" : "deny"}
                disabled={saving || preferences.viewDisplay !== "person"}
                options={[{ value: "allow", label: t("allow") }, { value: "deny", label: t("deny") }]}
                onChange={(value) => void allowOnPage(value === "allow")} />
            </div>
          ) : null}
          {analytics && (analytics.viewersHidden ? <p className={styles.muted} data-viewers-hidden>{t("viewersHidden")}</p>
            : analytics.recentViewers.length === 0 ? <p className={styles.muted}>{t("noRecentViewers")}</p> : (
            <ul className={styles.people}>
              {analytics.recentViewers.map((viewer) => person(viewer.userId, viewer.userId, viewer.displayName, viewer.lastViewedAt))}
            </ul>
          ))}
          {analytics && analytics.uniqueAnonymousViews > 0 && (
            <p className={styles.anonymousNote}>{t("anonymousSummary", { count: analytics.uniqueAnonymousViews })}</p>
          )}
        </section>

        {analytics && (analytics.creator || analytics.recentEditors.length > 0) ? (
          <section className={styles.section}>
            <h3>{t("editors")}</h3>
            {analytics.creator ? <>
              <h4>{t("createdBy")}</h4>
              <ul className={styles.people}>{person("creator", analytics.creator.userId, analytics.creator.displayName, analytics.creator.at, analytics.creator.app)}</ul>
            </> : null}
            {analytics.recentEditors.length ? <>
              <h4>{t("recentEditors")}</h4>
              <ul className={styles.people}>
                {analytics.recentEditors.map((editor) => person(editor.userId, editor.userId, editor.displayName, editor.at, editor.app))}
              </ul>
            </> : null}
          </section>
        ) : null}
      </>}
    </div>
    {/* Under the views, at the panel's foot whatever is scrolled. */}
    <GuidePanelFoot place="analytics" />
  </>);
}
