import { createContext, type MutableRefObject, type ReactNode, useContext, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Session } from "@/types";
import { AccountDeletionSection } from "./AccountDeletionSection";
import { AccountPasskeysSection } from "./AccountPasskeysSection";
import { AccountPasswordSection } from "./AccountPasswordSection";
import { styles } from "./accountSettingsStyles";
import { useAccountSecurity } from "./useAccountSecurity";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { useSidebarLayout } from "@/components/shell/AppShell";

/** Where the security's notices show: by the rows last pressed. */
export type AccountSecurityNoticesAt = "security" | "devices" | "sign-in";

/**
 * The account's security, read once for every row that shows it. A
 * desktop's account section holds all of them; a phone's long settings
 * screen (SettingsPhoneScreen.tsx) lays the password and the passkeys at the
 * top of its preferences and the account's deletion under "위험 구역" at its
 * end, so the sections
 * there share one.
 */
export type AccountSecurityShare = {
  security: ReturnType<typeof useAccountSecurity>;
  /** The passkey row's add, for the profile's suggestion and the password card's link. */
  passkeyAdd: MutableRefObject<(() => void) | null>;
  passkeyCount: number | undefined;
  setPasskeyCount(count: number): void;
  /** A security card is open: its own error shows in it, not in the notices. */
  actionOpen: boolean;
  setActionOpen(open: boolean): void;
  noticesAt: AccountSecurityNoticesAt;
  setNoticesAt(at: AccountSecurityNoticesAt): void;
  /** A touch screen's places: the password and passkeys in the preferences (and a phone's deletion at the end). */
  phonePlaces: boolean;
};

const AccountSecurityContext = createContext<AccountSecurityShare | null>(null);

export function AccountSecurityShareProvider({ session, onSession, phonePlaces = false, children }: {
  session: Session;
  onSession(session: Session): void;
  phonePlaces?: boolean;
  children: ReactNode;
}) {
  const security = useAccountSecurity(session, onSession);
  const passkeyAdd = useRef<(() => void) | null>(null);
  const [passkeyCount, setPasskeyCount] = useState<number>();
  const [actionOpen, setActionOpen] = useState(false);
  const [noticesAt, setNoticesAt] = useState<AccountSecurityNoticesAt>(phonePlaces ? "sign-in" : "security");
  const share: AccountSecurityShare = {
    security, passkeyAdd, passkeyCount, setPasskeyCount, actionOpen, setActionOpen, noticesAt, setNoticesAt, phonePlaces,
  };
  return <AccountSecurityContext.Provider value={share}>{children}</AccountSecurityContext.Provider>;
}

export function useAccountSecurityShare(): AccountSecurityShare | null {
  return useContext(AccountSecurityContext);
}

/** The security's error and its last word, where the last press was, once it is done. */
export function AccountSecurityNotices({ share, at }: { share: AccountSecurityShare; at: AccountSecurityNoticesAt }) {
  const { security } = share;
  if (share.noticesAt !== at) return null;
  return (
    <>
      {/* The account's security not read: what failed, with a way to read it again. */}
      {security.error && !security.snapshot ? <ListNotice role="alert" onRetry={() => void security.refresh()} data-security-read-failed>{security.error}</ListNotice>
        : security.error && !share.actionOpen ? <div className={styles.notice} role="alert">{security.error}</div> : null}
      {security.notice ? <div className={styles.notice} data-tone="neutral" role="status">{security.notice}</div> : null}
    </>
  );
}

/**
 * A wider touch screen's 기본 설정 shares the account's security for its own
 * password and passkey rows under its theme's head, which keeps them under
 * 계정 too; a phone's long screen shares its one already.
 */
export function AccountTouchSignInShare({ session, onSession, children }: {
  session: Session;
  onSession(session: Session): void;
  children: ReactNode;
}) {
  const { phone, touch } = useSidebarLayout(true);
  const shared = useAccountSecurityShare();
  if (shared || !touch || phone) return <>{children}</>;
  return <AccountSecurityShareProvider session={session} onSession={onSession} phonePlaces>{children}</AccountSecurityShareProvider>;
}

/** A touch screen's password and passkey rows, at the top of its preferences. */
export function AccountPhoneSignInRows({ session }: { session: Session }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const share = useAccountSecurityShare();
  if (!share?.phonePlaces) return null;
  return (
    <section className={styles.section} role="region" aria-label={t("backupSignInTitle")} data-account-sign-in
      onClickCapture={() => share.setNoticesAt("sign-in")}>
      <div className={styles.sectionTitle}>{t("backupSignInTitle")}</div>
      <AccountSecurityNotices share={share} at="sign-in" />
      <AccountPasswordSection security={share.security} email={session.user.email} onOpenChange={share.setActionOpen} addPasskey={share.passkeyAdd}
        emailBelow />
      <AccountPasskeysSection session={session} addRef={share.passkeyAdd} onKeys={share.setPasskeyCount} />
    </section>
  );
}

/** A phone's "위험 구역" at the end of the person's own settings: deleting the account. */
export function AccountPhoneDangerZone({ session, onDeleted, before }: {
  session: Session;
  onDeleted: () => void;
  /** The workspace's own row over the account's, as a phone has it ("워크스페이스 삭제하기"). */
  before?: ReactNode;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <div className={styles.adminConsole} data-account-console="true" data-account-danger-zone>
      <section className={styles.section} role="region" aria-label={t("dangerZoneTitle")}>
        {before}
        <AccountDeletionSection session={session} onDeleted={onDeleted} />
      </section>
    </div>
  );
}
