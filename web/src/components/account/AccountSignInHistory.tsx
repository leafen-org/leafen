import { useEffect, useRef, useState } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import type { AuthAuditAppPassword, AuthAuditEvent, AuthAuditHistory } from "@/authWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { authAuditMethodText, authAuditReasonText, authAuditSignInText } from "@/lib/authAuditText";
import { displayDateTime } from "@/lib/displayDate";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { sessionDevice } from "./AccountDevicesSection";
import { styles } from "./accountSettingsStyles";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { shownAddress } from "@/lib/shownAddress";
import { requestAccountHistory } from "@/lib/accountHistory";

const SHOWN = 10;

// As the devices beside it (2026-10-26: "2026. 10. 26. 오후 10:23" here, "2026년 10월 26일 오후 10:23" there).
function moment(value: string) {
  return displayDateTime(value) || value;
}

/**
 * Where a sign-in with an app password went in — the service or app — and
 * with which password, by the name it has now: taken back since, it says so;
 * a wrong one names none.
 */
function appPasswordPlace(t: TFunction, language: string, password: AuthAuditAppPassword): string[] {
  const place = password.service
    ? t(`common:appPeople.passwords.serviceNames.${password.service}`, { defaultValue: appText(password.appName, language) })
    : appText(password.appName, language);
  const name = password.name ? t("signInHistory.appPasswordName", { name: password.name })
    : password.id ? t("signInHistory.appPasswordRevoked") : "";
  return [place, name];
}

/**
 * The device a sign-in came from; a program that signs in with an app
 * password — a WebDAV client such as Finder or rclone — by its own name, the
 * first word it sends, where no system is named.
 */
function signInDevice(event: AuthAuditEvent): string {
  const device = sessionDevice(event.userAgent ?? "")?.name;
  if (device || !event.appPassword) return device ?? "";
  return (event.userAgent ?? "").trim().split(/\s+/u)[0]?.slice(0, 80) ?? "";
}

/**
 * One's own sign-ins, beside the
 * devices: each attempt's way, whether it went in and why not, the device
 * and when, newest first (the server's auth_audit.go). It reads again when
 * the devices beside it change (2026-10-26: a device that joined showed in
 * the table and not here until the settings opened again) — `devices`, the
 * ones the table shows: undefined while they are asked for, "" where they
 * couldn't be read. Their first list, asked for as this was, tells of no
 * sign-in since, and nothing is read again for it.
 */
export function AccountSignInHistory({ session, devices }: { session: Session; devices: string | undefined }) {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const [events, setEvents] = useState<AuthAuditEvent[]>([]);
  const [cursor, setCursor] = useState("");
  const [loaded, setLoaded] = useState(false);
  // A failed read, with the window it was for, said with a way to read it again.
  const [message, setMessage] = useState<{ text: string; after: string } | null>(null);
  // The sign-in it is read with, whatever name its person goes by since; the
  // devices it was first read beside, and what they have changed to since.
  const signIn = `${session.user.id} ${session.sessionId ?? session.token}`;
  const beside = useRef(devices);
  beside.current ??= devices;
  const changed = devices === undefined || devices === beside.current ? "" : devices;

  const load = (after: string, signal?: AbortSignal) => request<AuthAuditHistory>(
    `/account/auth-audit?${new URLSearchParams({ limit: String(SHOWN), ...(after ? { cursor: after } : {}) })}`, { signal }, session,
  ).then((page) => {
    setEvents((current) => (after ? [...current, ...page.events] : page.events));
    setCursor(page.nextCursor ?? "");
    setLoaded(true);
    setMessage(null);
  }, (caught) => { if (!signal?.aborted) setMessage({ text: userErrorText(caught, t("signInHistory.failed")), after }); });

  useEffect(() => {
    const controller = new AbortController();
    void load("", controller.signal);
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signIn, changed]);

  return (
    <section className={styles.section} role="region" aria-label={t("signInHistory.title")} data-sign-in-history>
      <div className={styles.sectionTitle}>{t("signInHistory.title")}</div>
      <div className={styles.organizationMeta}>{t("signInHistory.description")}</div>
      {message ? (
        <ListNotice role="alert" onRetry={() => { setMessage(null); void load(message.after); }} data-sign-in-read-failed>{message.text}</ListNotice>
      ) : null}
      <div className={styles.securityPanel}>
        {loaded && events.length === 0 ? <div className={styles.organizationMeta}>{t("signInHistory.empty")}</div> : null}
        {events.map((event) => (
          <div key={event.id} className={styles.securityRow} data-sign-in={event.outcome}>
            <div className={styles.securityInstruction}>
              <strong>{authAuditSignInText(t, event.outcome, event.phase, event.reasonCode)}{" · "}{authAuditMethodText(t, event.method)}</strong>
              <span>{[event.reasonCode ? t("accountHistory.reason", { reason: authAuditReasonText(t, event.method, event.reasonCode, event.reasonStatus) }) : "",
                ...(event.appPassword ? appPasswordPlace(t, i18n.language, event.appPassword) : []),
                signInDevice(event), shownAddress(t, event.ip, event.addressHidden)].filter(Boolean).join(" · ")}</span>
            </div>
            <time className={styles.organizationMeta} dateTime={event.occurredAt}>{moment(event.occurredAt)}</time>
          </div>
        ))}
      </div>
      {cursor ? (
        <button type="button" className={styles.secondaryButton} onClick={() => void load(cursor)} data-sign-in-more>{t("signInHistory.more")}</button>
      ) : null}
    </section>
  );
}

/**
 * One's whole activity history in the open workspace's organization, under
 * the sign-ins: what one did and what others did to one's account
 * (AccountHistoryDialog) — the way in for those who keep no audit log, whom
 * the organization's member list doesn't offer it.
 */
export function AccountOwnHistory({ session, organizationId }: { session: Session; organizationId: string }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <section className={styles.section} role="region" aria-label={t("accountHistory.title")} data-own-account-history>
      <div className={styles.sectionTitle}>{t("accountHistory.title")}</div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}><span>{t("accountHistory.scope.self")}</span></div>
        <button type="button" className={styles.secondaryButton}
          onClick={() => requestAccountHistory({ organizationId, userId: session.user.id, name: session.user.name })}>{t("accountHistory.open")}</button>
      </div>
    </section>
  );
}
