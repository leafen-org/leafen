import { Fragment, useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { AddServerAccountDialog } from "@/components/sidebar/AddServerAccountDialog";
import { isPackagedClient } from "@/lib/packagedClient";
import { thisWindowKey } from "@/lib/thisWindowWords";
import { listProfiles, LOCAL_PROFILE_ID, reachedAt, setProfileLabel, subscribeProfiles, type ServerProfile } from "@/lib/profileRegistry";
import { serverAccountName } from "@/lib/serverName";
import { accountShownBy, otherAccountsOn } from "@/lib/otherServerAccounts";
import { openAccountOnServer, openProfile } from "@/lib/profileSwitch";
import { removeDeviceAccount, signOutOfDeviceAccount } from "@/lib/deviceAccounts";
import { accountProfileId, beginAddingAccount, listServerAccounts, openOtherAccount, subscribeServerAccounts, type ServerAccount } from "@/lib/serverAccounts";
import { serverIdentity } from "@/lib/serverOrigin";
import { AccountSwitcherKeys } from "./AccountSwitcherKeys";
import { styles } from "./accountSettingsStyles";
import nameStyles from "@/components/settings/ServerNameField.module.css";
import own from "./AccountServerProfiles.module.css";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { openOwnSpaceHere, useOwnSpaceOffer } from "@/lib/ownSpaceHere";
import type { ProfileWorkspace } from "@/lib/profileRegistry";
import { namedWorkspaces } from "@/lib/profileWorkspaceNames";
import { refreshServerLists } from "@/lib/switcherLists";
import { ServerAwayNote } from "./ServerAwayNote";
import { ownWords } from "@/lib/textDirection";

// While the list is open, each other server is asked again this often (refreshServerLists' own spacing).
const CHECK_EVERY_MS = 30_000;

// The host a server account is reached at now, which its row shows: the
// address its server moved to, not the one it was added at (its ID).
function hostOf(profile: Pick<ServerProfile, "id" | "address">): string {
  try {
    return new URL(reachedAt(profile)).host;
  } catch {
    return reachedAt(profile);
  }
}

/**
 * The server accounts this client knows, where settings adds one,
 * signs in on one again and removes one — "제거" signs that account out on
 * its server and takes it off the list, in the app and in a browser, whatever
 * the server's count of accounts — and the person names a server for
 * themselves; the workspace menu switches. Each shows as "server · name",
 * its workspaces' names under it — which tell a server's
 * account apart where its name is a plant's alias, as the workspace menu
 * lists each account's workspaces under it — and its email and the address
 * it is reached at now. The app's own space is a row too, one not started
 * yet offering to open it, beside the other servers' accounts. Each other
 * account signed in on a server follows that server's row — on the active
 * server and, in the app, which keeps them all, on every other.
 */
export function AccountServerProfiles({ userId, onSwitcherKeysSettled }: { userId: string; onSwitcherKeysSettled?: () => void }) {
  const { t } = useTranslation(["workspaceSettingsDialog", "firstInstall"]);
  const [profiles, setProfiles] = useState<ServerProfile[]>([]);
  // The other accounts signed in on this server, each a row beside its server's.
  const [accounts, setAccounts] = useState<ServerAccount[]>([]);
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState("");
  const [opening, setOpening] = useState<"" | "busy" | "failed">("");
  const activeId = serverIdentity();
  // The app lists its own server too; a browser is on one.
  const packaged = isPackagedClient();
  // Where the name given a server shows: this browser, or Leafen's own app (thisWindowWords.ts).
  const labelHint = t(thisWindowKey("serverAccountsLabelHint", "serverAccountsLabelHintApp"));
  const refresh = useCallback(() => {
    setProfiles(listProfiles().filter((profile) => packaged || profile.id !== LOCAL_PROFILE_ID));
    setAccounts(listServerAccounts().filter((account) => account.userId !== userId));
  }, [packaged, userId]);
  // An account on this server or another, beside its server's row; another server's opens and signs out there.
  const accountRow = (server: ServerProfile | undefined, account: ServerAccount, open: () => void, remove: () => void) => {
    const host = hostOf(server ?? { id: activeId, address: "" });
    const serverName = serverAccountName({
      label: server?.label, naming: { name: server?.serverName ?? "", alias: server?.serverAlias ?? "" }, host,
    });
    return (
      <div key={`${server?.id ?? activeId} ${account.userId}`} className={styles.securityRow} data-server-account={account.userId}>
        <div>
          <strong data-server-profile-name {...ownWords()}>{[serverName, account.name || account.email].filter(Boolean).join(" · ")}</strong>
          {workspaceNames(account.workspaces) ? <span data-server-profile-workspaces {...ownWords()}>{workspaceNames(account.workspaces)}</span> : null}
          <span>{[account.email, host].filter(Boolean).join(" · ")}</span>
          {server && server.id !== activeId ? <ServerAwayNote server={server.id} active={false} /> : null}
        </div>
        <div className={styles.sectionActions}>
          <button type="button" className={styles.secondaryButton} onClick={open}>{t("serverAccountsOpen")}</button>
          <button type="button" className={styles.secondaryButton} title={t("serverAccountsRemoveHint")} onClick={remove}>{t("serverAccountsRemove")}</button>
        </div>
      </div>
    );
  };
  useEffect(refresh, [refresh]);
  useEffect(() => subscribeProfiles(refresh), [refresh]);
  useEffect(() => subscribeServerAccounts(refresh), [refresh]);
  // Whether each server answers is asked as the list opens and while it is
  // open, as the workspace menu asks: one that doesn't says so on its row.
  useEffect(() => {
    void refreshServerLists();
    const timer = window.setInterval(() => { void refreshServerLists(); }, CHECK_EVERY_MS);
    return () => window.clearInterval(timer);
  }, []);
  const ownSpaceOffer = useOwnSpaceOffer(profiles.some((profile) => profile.id === LOCAL_PROFILE_ID));
  const workspaceNames = (workspaces: ProfileWorkspace[]) => {
    const { names, more } = namedWorkspaces(workspaces);
    return more > 0 ? t("serverAccountsMoreWorkspaces", { names, count: more }) : names;
  };

  return (
    <section className={styles.section} role="region" aria-label={t("navServerAccounts")}>
      <div className={own.rows}>
        {profiles.map((profile) => {
          const local = profile.id === LOCAL_PROFILE_ID;
          const active = profile.id === activeId;
          // Another server with more than one account signed in: its row is the account it shows.
          const shown = active ? null : accountShownBy(profile);
          const beside = active ? accounts.map((account) => accountRow(profile, account,
            () => void openOtherAccount(account.userId), () => void signOutOfDeviceAccount(accountProfileId(account.userId))))
            : otherAccountsOn(profile).map((account) => accountRow(profile, account,
              () => void openAccountOnServer(profile.id, account.userId),
              () => void removeDeviceAccount(profile.id, account.userId).then(refresh)));
          // The server's own name, which the field for the person's name for it shows while empty.
          const serverName = local ? t("serverAccountsThisDevice")
            : serverAccountName({ naming: { name: profile.serverName, alias: profile.serverAlias }, host: hostOf(profile) });
          const person = local ? "" : profile.name || profile.email;
          const label = [profile.label || serverName, person].filter(Boolean).join(" · ");
          const detail = local ? t("serverAccountsLocal") : [profile.email, hostOf(profile)].filter((part) => part && part !== person).join(" · ");
          return (
            <Fragment key={profile.id}>
            <div className={styles.securityRow} data-server-profile={profile.id}>
              <div>
                <strong data-server-profile-name {...ownWords()}>{label}</strong>
                {workspaceNames(profile.workspaces) ? <span data-server-profile-workspaces {...ownWords()}>{workspaceNames(profile.workspaces)}</span> : null}
                <span>{[active ? t("serverAccountsInUse") : "", detail].filter(Boolean).join(" · ")}</span>
                {local ? null : <ServerAwayNote server={profile.id} active={active} />}
                {renaming === profile.id ? (
                  <input className={`${nameStyles.input} ${nameStyles.stacked}`} defaultValue={profile.label} maxLength={40} placeholder={serverName} autoFocus
                    aria-label={t("serverAccountsLabel")} title={labelHint} data-server-profile-label
                    onKeyDown={(event) => { if (fieldEnter(event) || fieldEscape(event)) event.currentTarget.blur(); }}
                    onBlur={(event) => {
                      setRenaming("");
                      if (event.currentTarget.value.trim() === profile.label) return;
                      setProfileLabel(profile.id, event.currentTarget.value);
                      refresh();
                    }} />
                ) : null}
              </div>
              <div className={styles.sectionActions}>
                <button type="button" className={styles.secondaryButton} title={labelHint} onClick={() => setRenaming(profile.id)} data-server-profile-rename>
                  {t("serverAccountsRename")}
                </button>
                {active ? null : (
                  <>
                    <button type="button" className={styles.secondaryButton}
                      onClick={() => shown ? void openAccountOnServer(profile.id, shown.userId) : openProfile(profile.id)}>
                      {profile.email || profile.name || local ? t("serverAccountsOpen") : t("serverAccountsSignIn")}
                    </button>
                    {local ? null : (
                      <button
                        type="button"
                        className={styles.secondaryButton}
                        title={profile.email || profile.name ? t("serverAccountsRemoveHint") : undefined}
                        onClick={() => void removeDeviceAccount(profile.id, shown?.userId).then(refresh)}
                      >
                        {t("serverAccountsRemove")}
                      </button>
                    )}
                  </>
                )}
              </div>
            </div>
            {beside}
            </Fragment>
          );
        })}
        {/* The active server not listed yet: its other accounts stand alone. */}
        {profiles.some((profile) => profile.id === activeId) ? null : accounts.map((account) => accountRow(undefined, account,
          () => void openOtherAccount(account.userId), () => void signOutOfDeviceAccount(accountProfileId(account.userId))))}
        {ownSpaceOffer ? (
          <div className={styles.securityRow} data-server-profile-own-space>
            <div>
              <strong data-server-profile-name {...ownWords()}>{t("serverAccountsThisDevice")}</strong>
              <span>{t("serverAccountsOwnSpaceBody")}</span>
              {opening === "failed" ? <span className={styles.errorText} role="alert">{t("firstInstall:startFailed")}</span> : null}
            </div>
            <div className={styles.sectionActions}>
              <button type="button" className={styles.secondaryButton} disabled={opening === "busy"} aria-busy={opening === "busy"}
                data-server-profile-open-own-space onClick={() => {
                  setOpening("busy");
                  void openOwnSpaceHere().catch(() => setOpening("failed"));
                }}>
                {t("serverAccountsOwnSpaceOpen")}
              </button>
            </div>
          </div>
        ) : null}
        <div className={styles.securityRow} data-server-account-add>
          <div className={styles.securityInstruction}>
            <strong>{t("serverAccountsAddTitle")}</strong>
            <span>{t("serverAccountsAddBody")}</span>
          </div>
          <button type="button" className={styles.secondaryButton} onClick={() => {
            // This device's own server has no sign-in: only one on another server is added from it.
            if (activeId === LOCAL_PROFILE_ID) setAdding(true);
            else beginAddingAccount();
          }}>
            {t("serverAccountsAdd")}
          </button>
        </div>
      </div>
      <AccountSwitcherKeys onSettled={onSwitcherKeysSettled} />
      {adding ? <AddServerAccountDialog onClose={() => setAdding(false)} /> : null}
    </section>
  );
}
