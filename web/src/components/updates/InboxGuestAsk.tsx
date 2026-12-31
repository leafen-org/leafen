import { Suspense } from "react";
import { useTranslation } from "react-i18next";
import { openServicePlace } from "@/components/auth/commonSignIn";
import { displayDateTime } from "@/lib/displayDate";
import { lazyScreen } from "@/lib/lazyScreen";
import { koreanActorSubject } from "@/lib/koreanParticles";
import { listed } from "@/lib/sentenceGap";
import { ReadFailed } from "../ReadFailed";
import type { useGuestAsks } from "./useGuestAsks";
import styles from "../UpdatesPanelFeed.module.css";

// An administrator's alone, with every word an install's review has: it comes with the first such request.
const PlatformAskOpens = lazyScreen(() => import("@/components/admin/PlatformAskOpens").then((module) => ({ default: module.PlatformAskOpens })), { entry: true, standIn: () => null });

/** How many of those who asked to use an app are named; the rest are counted. */
const NAMED = 5;

/**
 * A member's request to let an app take guests by link, use another app, or be used by them, under its line in an
 * administrator's inbox: "허용" and "거부" while it waits, then who answered
 * it and when, in the words an access request's row says it. While the
 * server blocks every app's invite links it can't be allowed, and says why;
 * one for another app that isn't there, isn't open to them or is stopped is
 * settled in Server admin › Apps, which its button opens. One to use an app
 * names everyone who asked, whom "허용" gives it to and no one else; one for
 * a part of the app that is off says what it opens, as its install does, and
 * what the app could then send out of the server. One that asks people who use
 * the app again says how many.
 */
export function InboxGuestAsk({ askId, asks, readerId, unread, onMarkRead }: {
  askId: string;
  asks: ReturnType<typeof useGuestAsks>;
  readerId?: string;
  unread: boolean;
  onMarkRead: () => void;
}) {
  const { t } = useTranslation("updatesPanel");
  const ask = asks.asks[askId];
  // Its app is gone, and it with that.
  if (ask === null) return <div className={styles.requestState} role="status" data-guest-ask-gone>{t("rows.guestAskGone")}</div>;
  if (!ask) {
    return asks.loadFailed ? (
      <div className={styles.requestState}><ReadFailed message={t("rows.requestsLoadFailed")} onRetry={asks.retry} /></div>
    ) : null;
  }
  if (ask.answer) {
    const self = Boolean(ask.answeredBy) && ask.answeredBy === readerId;
    return (
      <div className={styles.requestDecision} role="status" data-guest-ask-answer={ask.answer}>
        {t(ask.answer === "allowed" ? "rows.guestAskAllowedBy" : "rows.requestDeclinedBy", {
          name: self ? t("rows.requestDecidedBySelf") : ask.answeredByName || t("inbox.someone"),
          subject: koreanActorSubject(self ? "reader" : ask.answeredByName ? "person" : "unnamed"),
          time: ask.answeredAt ? displayDateTime(ask.answeredAt) : "", context: self ? "self" : undefined,
        })}
      </div>
    );
  }
  const answer = async (allow: boolean) => {
    if (await asks.answer(askId, allow) && unread) onMarkRead();
  };
  const failed = asks.failed[askId];
  const blocked = ask.blocked || failed === "blocked";
  const busy = Boolean(asks.busy);
  // The app's mail waits for the server's mail settings.
  const forMail = ask.at === "/server/email";
  const people = (ask.people ?? []).map((person) => person.name || person.email);
  return (
    <div className={styles.requestBlock} data-guest-ask={askId}>
      {people.length ? (
        <span className={styles.requestActionNote} data-guest-ask-people={people.length}>
          {t(people.length > NAMED ? "rows.useAskPeopleMore" : "rows.useAskPeople", { names: listed(people.slice(0, NAMED)), number: people.length - NAMED })}
        </span>
      ) : null}
      {ask.opens?.length ? <div className={styles.requestOpens} data-guest-ask-opens><Suspense><PlatformAskOpens lines={ask.opens} /></Suspense></div> : null}
      {ask.sends ? <div className={styles.requestOpens} data-guest-ask-sends><strong>{ask.sends}</strong></div> : null}
      {ask.asksAgain && !blocked ? <div className={styles.requestOpens} data-platform-asks-again={ask.asksAgain}>{t("rows.guestAskAgain", { count: ask.asksAgain })}</div> : null}
      <div className={styles.accessActions} aria-busy={asks.busy === askId || undefined}>
        {ask.manage ? (
          <button type="button" className={styles.accessAction} data-tone="outlined" data-guest-ask-manage
            onClick={() => openServicePlace(ask.at || "/server/apps?part=installed", false)}>{t(forMail ? "rows.mailManageOpen" : "rows.otherAppManageOpen")}</button>
        ) : (
          <button type="button" className={styles.accessAction} data-tone="outlined" disabled={busy || blocked} data-guest-ask-allow
            onClick={() => void answer(true)}>{t("rows.guestAskAllow")}</button>
        )}
        <button type="button" className={styles.accessAction} data-tone="outlined" disabled={busy} data-guest-ask-decline
          onClick={() => void answer(false)}>{t("rows.decline")}</button>
        {blocked ? <span className={styles.requestActionNote} role="status" data-guest-ask-blocked>{t("rows.guestAskBlocked")}</span>
          : ask.manage ? <span className={styles.requestActionNote} role="status">{t(forMail ? "rows.mailManage" : "rows.otherAppManage")}</span>
          : failed ? <span className={styles.requestActionNote} role="alert" data-error>{t(failed === "gone" ? "rows.guestAskGone" : "rows.request_failed")}</span> : null}
      </div>
    </div>
  );
}
