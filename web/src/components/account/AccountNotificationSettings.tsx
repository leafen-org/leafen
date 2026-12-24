import { SwitchMark } from "@/components/Switch";
import { type ReactNode, useEffect, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { api } from "@/api";
import { iosBrowserWithoutPush, pushSettingKeys, readDesktopPushState, turnDesktopPushOff, turnDesktopPushOn, type DesktopPushState, type PushWait } from "@/lib/desktopPush";
import { desktopNoticesHere, phoneNoticesHere } from "@/lib/desktopNotices";
import { safariShareInMenu } from "@/lib/openInApp";
import type { NotificationSettings, NotificationSettingsChange, SlackNotificationState } from "@/notificationSettingsApi";
import type { Session } from "@/types";
import { styles } from "./accountSettingsStyles";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import { useShownChanges } from "@/lib/shownChanges";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { useWorkspaceEmailDigests } from "@/lib/workspaceEmailDigests";
import { GuideSettingsRow, GuideWordsLink } from "@/components/GuideHelp";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { errorStatus } from "@/lib/errorReport";

/**
 * Settings → Notifications: desktop push in this browser (a phone's app
 * gets push through Leafen's push relay, and an iPhone's browser points to
 * Leafen added to the home screen, where web push comes), activity emails
 * and whether they wait until the person has been away, and the page update
 * and workspace digests. Email choices stay off while the server cannot send,
 * and a digest the open workspace's owner stopped shows off and says so.
 * The Slack and email switches turn as they are pressed and are put back with
 * why if the server refuses (lib/shownChanges.ts); turning push on or off
 * waits for this browser's permission and subscription, as a device's sign-in.
 * A phone lists the emails before Slack, its groups' headings left out (AccountSettingsPhone.module.css).
 */
export function AccountNotificationSettings({ session, workspaceId = null }: { session: Session; workspaceId?: string | null }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  // The open workspace's owner may stop its digests: that switch shows off and says so, the choice kept.
  const { digests: allowed } = useWorkspaceEmailDigests(session, workspaceId);
  const { phone: phoneScreen, touch } = useSidebarLayout(true);
  const [settings, setSettings] = useState<NotificationSettings | null>(null);
  const [error, setError] = useState<string | null>(null);
  // A failed read of the choices, said in the emails' place with a way to read again; a change that failed is `error`.
  const [readFailed, setReadFailed] = useState("");
  const [readTurn, setReadTurn] = useState(0);
  // Push alone waits for its answer: the browser asks for permission and subscribes.
  const [pushBusy, setPushBusy] = useState(false);
  // What it waits on meanwhile: the switch says the server isn't answering only for the server (lib/switchTurns.ts).
  const [pushWait, setPushWait] = useState<PushWait | null>(null);
  const pending = useShownChanges<NotificationSettingsChange & { slack: boolean }>();
  // "unread" is a read the browser or the app didn't answer, which isn't off: said in the row's place, with a way to read again.
  const [push, setPush] = useState<DesktopPushState | "unread" | null>(null);
  const [slack, setSlack] = useState<SlackNotificationState | null>(null);
  // A read of it that failed, said in the row's place as the emails' is.
  const [slackReadFailed, setSlackReadFailed] = useState("");
  // Only the server's administrator can give it a public address: they hear
  // where, everyone else what is so (2026-11-07: members read an environment
  // variable's name).
  const administrator = useServerAdministrator(session, Boolean(settings && !settings.emailLinks));

  useEffect(() => {
    const controller = new AbortController();
    setSlackReadFailed("");
    void api.readSlackNotificationState(session, controller.signal).then((state) => {
      if (!controller.signal.aborted) setSlack(state);
    }).catch((caught) => {
      if (controller.signal.aborted) return;
      // A server without these notifications has no app for them; one that didn't answer, or couldn't read it, doesn't say so.
      if (errorStatus(caught) === 404) setSlack({ available: false, enabled: false });
      else setSlackReadFailed(productErrorMessage(caught, "accountNotifications.read"));
    });
    return () => controller.abort();
  }, [readTurn, session.sessionId, session.token, session.user.id]);

  const slackOn = pending.shown.slack ?? slack?.enabled === true;

  function changeSlack() {
    if (!slack?.available) return;
    const next = !slackOn;
    setError(null);
    void pending.change({ slack: next }, async () => setSlack(await api.saveSlackNotificationState(session, next)), "slack")
      .catch((error: unknown) => setError(heldRefusalReason(error) || t("notificationsSlackFailed")));
  }

  useEffect(() => {
    let current = true;
    void readDesktopPushState(session).then((state) => {
      if (current) setPush(state);
    }).catch(() => {
      if (current) setPush("unread");
    });
    return () => { current = false; };
  }, [readTurn, session.sessionId, session.token, session.user.id]);

  const phone = phoneNoticesHere();
  const app = phone || desktopNoticesHere();
  const keys = pushSettingKeys();
  const pushTitle = t(keys.title);
  const pushDescription = push === "unsupported" ? t(!iosBrowserWithoutPush() ? "notificationsPushUnsupported"
    : safariShareInMenu() ? "notificationsPushHomeScreen" : "notificationsPushHomeScreenShareButton")
    : push === "denied" ? t(app ? "notificationsAppDenied" : "notificationsPushDenied")
    : t(keys.description);

  const pushLocked = pushBusy || !push || push === "unread" || push === "unsupported" || push === "denied";
  async function changePush() {
    if (pushLocked) return;
    setPushBusy(true);
    setError(null);
    try {
      setPush(await (push === "on" ? turnDesktopPushOff(session, setPushWait) : turnDesktopPushOn(session, setPushWait)));
    } catch (failure) {
      setError(t(failure instanceof DOMException && failure.name === "TimeoutError" ? "notificationsPushNoAnswer" : "notificationsPushFailed"));
    } finally {
      setPushBusy(false);
      setPushWait(null);
    }
  }

  useEffect(() => {
    const controller = new AbortController();
    setReadFailed("");
    void api.readNotificationSettings(session, controller.signal).then((next) => {
      if (!controller.signal.aborted) setSettings(next);
    }).catch((caught) => {
      if (!controller.signal.aborted) setReadFailed(productErrorMessage(caught, "accountNotifications.read"));
    });
    return () => controller.abort();
  }, [readTurn, session.sessionId, session.token, session.user.id, t]);

  function change(next: NotificationSettingsChange) {
    setError(null);
    void pending.change(next, async () => setSettings(await api.updateNotificationSettings(session, next)), "email")
      .catch((caught: unknown) => setError(productErrorMessage(caught, "accountNotifications.update")));
  }

  const shown = settings ? { ...settings, ...pending.shown } : null;
  // Emails go nowhere from a server that can't send, or to an account with
  // no address: the choices stay as they were, off to presses, and the
  // section says why and what to do (2026-12-09: an account without an
  // address read "we'll email you" with its switches on).
  const noAddress = settings?.emailAddress === false;
  const emailOff = !settings?.emailAvailable || noAddress;
  const rows: Array<{
    key: keyof NotificationSettingsChange;
    title: string;
    description: ReactNode;
    on: boolean;
    disabled: boolean;
  }> = shown ? [
    {
      key: "emailActivity",
      title: t("notificationsEmailActivity"),
      description: t("notificationsEmailActivityDesc"),
      on: shown.emailActivity,
      disabled: emailOff,
    },
    {
      key: "emailAlways",
      title: t("notificationsEmailAlways"),
      description: t("notificationsEmailAlwaysDesc"),
      on: shown.emailAlways,
      disabled: emailOff || !shown.emailActivity,
    },
    {
      key: "emailPageUpdates",
      title: t("notificationsEmailPageUpdates"),
      // "알림을 켜 둔" opens the guide's notification settings.
      description: allowed?.pageUpdates === false ? t("notificationsEmailOwnerOff")
        : <Trans t={t} i18nKey="notificationsEmailPageUpdatesDesc" components={{ guide: <GuideWordsLink place="notifications" /> }} />,
      on: shown.emailPageUpdates && allowed?.pageUpdates !== false,
      disabled: emailOff || allowed?.pageUpdates === false,
    },
    {
      key: "emailDigest",
      title: t("notificationsEmailDigest"),
      description: t(allowed?.workspaceDigest === false ? "notificationsEmailOwnerOff" : "notificationsEmailDigestDesc"),
      on: shown.emailDigest && allowed?.workspaceDigest !== false,
      disabled: emailOff || allowed?.workspaceDigest === false,
    },
  ] : [];

  const slackSection = (
    <section className={styles.section} role="region" aria-label={t("notificationsConnectedAppsGroup")}>
      <div className={styles.sectionTitle}>{t("notificationsConnectedAppsGroup")}</div>
      {slackReadFailed && !slack ? (
        <ListNotice role="alert" onRetry={() => setReadTurn((turn) => turn + 1)} data-notification-slack-unread>{slackReadFailed}</ListNotice>
      ) : <div className={styles.securityRow} data-notification-setting="slack" data-slack-state={slack ? (slackOn ? "on" : slack.available ? "off" : "unavailable") : undefined}>
        <div className={styles.securityInstruction}>
          <strong>{t("notificationsSlack")}</strong>
          <span>{slack && !slack.available ? t("notificationsSlackUnavailable") : t("notificationsSlackDesc")}</span>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={slackOn}
          aria-label={t("notificationsSlack")}
          disabled={!slack?.available}
          data-waiting-note={pending.note("slack")}
          onClick={changeSlack}
        >
          <SwitchMark on={slackOn} />
        </button>
      </div>}
    </section>
  );
  const emailSection = (
    <section className={styles.section} role="region" aria-label={t("notificationsEmailGroup")}>
      <div className={styles.sectionTitle}>{t("notificationsEmailGroup")}</div>
      {readFailed && !settings ? (
        <ListNotice role="alert" onRetry={() => setReadTurn((turn) => turn + 1)} data-notifications-read-failed>{readFailed}</ListNotice>
      ) : null}
      {settings && !settings.emailAvailable ? (
        <div className={styles.notice} data-tone="neutral">{t("notificationsEmailUnavailable")}</div>
      ) : null}
      {settings && noAddress ? (
        <div className={styles.notice} data-tone="neutral" data-notification-email-address="missing">{t("notificationsEmailNoAddress")}</div>
      ) : null}
      {settings && !emailOff && !settings.emailLinks ? (
        <div className={styles.notice} data-tone="neutral">
          {t(administrator ? "notificationsEmailNoLinksAdministrator" : "notificationsEmailNoLinks")}
        </div>
      ) : null}
      {rows.map((row) => (
        <div key={row.key} className={styles.securityRow} data-notification-setting={row.key}>
          <div className={styles.securityInstruction}>
            <strong>{row.title}</strong><span>{row.description}</span>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={row.on}
            aria-label={row.title}
            disabled={row.disabled}
            data-waiting-note={pending.note(row.key)}
            onClick={() => change({ [row.key]: !row.on })}
          >
            <SwitchMark on={row.on} />
          </button>
        </div>
      ))}
    </section>
  );

  return (
    // In three groups: the computer's own notifications (the push row, named for
    // the desktop it rings on) · 연결된 앱 · 이메일 알림; on a touch screen the
    // first is "푸시 알림".
    <div data-account-notifications aria-busy={pushBusy || !settings}>
      {error ? <div className={styles.notice} role="alert">{error}</div> : null}
      <section className={styles.section} role="region" aria-label={t(touch ? "notificationsPushGroup" : "notificationsDesktopGroup")}>
        <div className={styles.sectionTitle}>{t(touch ? "notificationsPushGroup" : "notificationsDesktopGroup")}</div>
        {push === "unread" ? (
          <ListNotice role="alert" onRetry={() => setReadTurn((turn) => turn + 1)} data-notification-push-unread>{t("notificationsPushUnread")}</ListNotice>
        ) : (
          <div className={styles.securityRow} data-notification-setting="desktopPush" data-push-state={push ?? undefined}>
            <div className={styles.securityInstruction}>
              <strong>{pushTitle}</strong>
              <span>{pushDescription}</span>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={push === "on"}
              aria-label={pushTitle}
              disabled={pushLocked}
              // A refusal or a browser without push holds it off, waiting on nothing.
              data-lock={pushBusy ? (pushWait === "server" ? undefined : pushWait ?? undefined) : pushLocked ? "held" : undefined}
              onClick={() => void changePush()}
            >
              <SwitchMark on={push === "on"} />
            </button>
          </div>
        )}
      </section>
      {phoneScreen ? null : slackSection}
      {emailSection}
      {phoneScreen ? slackSection : null}
      <GuideSettingsRow place="notifications" words="notifications" spacing="end" />
    </div>
  );
}
