import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { AccountLanguageSection } from "./AccountLanguageRow";
import { AccountSettingsContent } from "./AccountSettingsPage";
import { PersonAppPasswords } from "@/components/apps/PersonAppPasswords";
import { useAppPlatformKnown } from "@/lib/appPlatformAvailability";
import { useSomeServiceAnswers } from "@/lib/serverServices";
import { clearSessionIfCurrent, loadSession } from "@/lib/authSessionStore";
import { forgetAccountOnDevice } from "@/lib/accountDeviceCopies";
import { coverDocumentChrome } from "@/lib/documentChrome";
import { createBrowserLocalLockSettings, type LocalLockMutationOutbox } from "@/lib/localLockBrowserSettings";
import { pageMarkSource } from "@/lib/pageMark";
import { pushRoute, replaceRoute } from "@/lib/router";
import type { Session } from "@/types";
import settings from "@/components/settings/SettingsWindow.module.css";
import { ACCOUNT_LANGUAGE_PLACE } from "../../../../shared-web/src/commonSignIn";
import { holdOpenOnServer } from "../../../../shared-web/src/openOnServer";
import css from "./AccountPage.module.css";

/**
 * The account's own page (/account, components/auth/commonSignIn.ts): the
 * same account content the settings window's account section shows — the
 * profile, email, passkeys, 2-step verification, password, this device's
 * lock, deletion, devices and sign-in history — on a page of its own that
 * every app on the server leads to, with the language they all speak and the
 * passwords programs outside Leafen sign in to the person's apps with. Each
 * app's settings keep their own account section; both draw the one content,
 * so a change shows in each.
 */
export function AccountPage({ session, onSession, outbox }: {
  session: Session;
  onSession(session: Session | null): void;
  outbox: LocalLockMutationOutbox;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [emailManagementOpen, setEmailManagementOpen] = useState(false);
  const appPlatform = useAppPlatformKnown();
  // A service may take app passwords too, in a build without apps as well (PersonAppPasswords).
  const services = useSomeServiceAnswers();
  const title = t("navAccountGroup");
  const [asksLanguage] = useState(() => window.location.pathname + window.location.hash === ACCOUNT_LANGUAGE_PLACE);
  useLayoutEffect(() => coverDocumentChrome(title), [title]);
  // The person has the server open here, as on every app's screens (openOnServer.ts).
  useEffect(() => holdOpenOnServer(), []);
  const localLockSettings = useMemo(() => createBrowserLocalLockSettings({
    mutationOutbox: outbox,
    userId: session.user.id,
  }), [outbox, session.user.id]);
  // A deleted account's server sessions are already gone; this device
  // forgets it as signing out does, and the sign-in screen shows.
  const accountDeleted = useCallback(async () => {
    forgetAccountOnDevice(session.user.id);
    if (!await clearSessionIfCurrent(session)) return;
    onSession(loadSession());
    replaceRoute("/");
  }, [onSession, session]);

  return (
    <main className={`${settings.panel} ${css.page}`} data-account-page>
      <header className={css.head}>
        <a className={css.home} href="/" onClick={(event) => {
          if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
          event.preventDefault();
          pushRoute("/");
        }}>
          <img className={css.mark} src={pageMarkSource()} alt="" aria-hidden="true" />
          <span>Leafen</span>
        </a>
      </header>
      <div className={`${settings.content} ${emailManagementOpen ? settings.emailContent : ""}`} data-settings-content="account">
        {emailManagementOpen ? (
          <div className={settings.breadcrumb}>
            <button type="button" onClick={() => setEmailManagementOpen(false)}>{title}</button>
            <span aria-hidden="true">/</span><span>{t("emailManagementTitle")}</span>
          </div>
        ) : <>
          <h1 className={settings.title}>{title}</h1>
          <p className={settings.subtitle}>{t("accountSubtitle")}</p>
        </>}
        <AccountSettingsContent
          section="account"
          session={session}
          workspaceId={null}
          onSession={onSession}
          onAccountDeleted={accountDeleted}
          localLockSettings={localLockSettings}
          emailManagementOpen={emailManagementOpen}
          onEmailManagementChange={setEmailManagementOpen}
          afterProfile={<AccountLanguageSection session={session} asked={asksLanguage} />}
        />
        {/* The passwords a mail program or a file manager signs in to the person's apps with, where the server has apps. */}
        {(appPlatform || services) && !emailManagementOpen ? <div className={css.appPasswords}><PersonAppPasswords session={session} /></div> : null}
      </div>
    </main>
  );
}
