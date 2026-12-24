import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import type { CompanyGroup, CompanyGroupSource, SSOConnection } from "@/enterpriseSAMLWire.generated";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import local from "@/components/settings/SettingsRows.module.css";
import { SettingsRowMenu } from "@/components/settings/SettingsRowMenu";
import { Plus } from "@/icons/leafen";
import { displayDateTime } from "@/lib/displayDate";
import { useOptionalProductToast } from "@/lib/productToast";
import { onServerSettingsChanged, ownServerSettingsChangeJustMade } from "@/lib/serverSettingsEvents";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { CompanyGroupChangesDialog } from "./CompanyGroupChangesDialog";
import { ServerSSOEmailsDialog, ServerSSONameDialog } from "./ServerSSODialogs";
import css from "./enterprise/ssoDirectory.module.css";
import { ServerSSOGroupsClaim } from "./ServerSSOGroupsClaim";
import { ssoConnectionsApi } from "./ssoConnectionsApi";
import { EmailListRefused } from "./ssoEmailListRefusal";

const sourceWords: Record<CompanyGroupSource, string> = {
  scim: "ssoDirectory.byScim",
  claim: "ssoDirectory.byClaim",
  admin: "ssoDirectory.byAdministrator",
};

/**
 * A connection's company groups: lists of people, not permissions — the
 * ones its directory sends or its logins' groups claim fills, whose people
 * are the identity provider's, and the ones its administrators make here of
 * the connection's people. The documents use them as the groups of the
 * organization taking the connection's people. Each says what fills it, when
 * that last matched it, and what changed it.
 * A read that fails says so with a way to read again — never as no groups,
 * nor as a group with no one on it to save over its people.
 */
export function ServerSSOCompanyGroups({ session, connection, reread }: {
  session: Session;
  connection: SSOConnection;
  /** Reads the connection again, as its claim's settings were saved. */
  reread: () => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  const [groups, setGroups] = useState<CompanyGroup[] | null>(null);
  const [failed, setFailed] = useState("");
  const [reads, setReads] = useState(0);
  const [busy, setBusy] = useState("");
  const [making, setMaking] = useState(false);
  const [renaming, setRenaming] = useState<CompanyGroup | null>(null);
  const [choosing, setChoosing] = useState<CompanyGroup | null>(null);
  const [changesOf, setChangesOf] = useState<CompanyGroup | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    ssoConnectionsApi.listGroups(session, connection.id, controller.signal).then((list) => {
      setGroups(list.groups);
      setFailed("");
    }, (error: unknown) => {
      if (!controller.signal.aborted) setFailed(settingsErrorMessage(error, t("serverSSO.groupsReadFailed")));
    });
    return () => controller.abort();
  }, [session, connection.id, connection.companyGroups, connection.scim.check.lastReceivedAt, connection.groupsClaim.lastReceivedAt, reads, t]);
  const readAgain = useCallback(() => setReads((value) => value + 1), []);
  // The groups are read again once the server's settings changed elsewhere —
  // another administrator saved a group's people, an agent made one — and
  // an open members dialog not yet edited reads its people again with them.
  // A change made here a moment ago is read already.
  useEffect(() => onServerSettingsChanged((missed) => {
    if (missed || !ownServerSettingsChangeJustMade()) readAgain();
  }), [readAgain]);

  // Why it failed is said over the page, or by the open dialog that asked (say).
  const run = useCallback(async (key: string, action: () => Promise<unknown>, say?: (failure: string) => void) => {
    setBusy(key);
    try {
      await action();
      setReads((value) => value + 1);
      return true;
    } catch (error) {
      // A list refused for its lines is the members dialog's to point at.
      if (error instanceof EmailListRefused) throw error;
      (say ?? toast?.notify)?.(settingsErrorMessage(error, t("serverSSO.changeFailed")));
      return false;
    } finally {
      setBusy("");
    }
  }, [t, toast]);

  // The dialog opens at once and reads every one of the group's people itself.
  const readMembers = useCallback((signal: AbortSignal) => ssoConnectionsApi.readGroupMembers(session, choosing?.id ?? "", signal)
    .then((people) => people.map((person) => person.email)), [session, choosing?.id]);
  const remove = async (group: CompanyGroup) => {
    if (!await confirmAction({ message: t("serverSSO.groupRemoveConfirm", { name: group.name }),
      detail: group.source === "claim" ? t("ssoDirectory.claimGroupRemoveDetail") : undefined, confirmLabel: t("remove"), danger: true })) return;
    await run(`remove:${group.id}`, () => ssoConnectionsApi.removeGroup(session, group.id));
  };

  return (
    <section className={styles.section} role="region" aria-label={t("serverSSO.groupsTitle")} data-server-sso-groups={connection.id}>
      <div className={styles.sectionTitle}>{t("serverSSO.groupsTitle")}</div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("serverSSO.groupsLead")}</strong>
          <span>{t("serverSSO.groupsDescription")}</span>
        </div>
        <button type="button" className={local.addLink} data-server-sso-group-add onClick={() => setMaking(true)}>
          <Plus size="small" aria-hidden="true" />{t("serverSSO.addGroup")}
        </button>
      </div>
      <ServerSSOGroupsClaim claim={connection.groupsClaim} scimOn={connection.scim.enabled} busy={busy === "claim"}
        onSave={(input, say) => run("claim", () => ssoConnectionsApi.setGroupsClaim(session, connection.id, input).then(reread), say)} />
      {failed ? <ListNotice role="alert" onRetry={readAgain} data-server-sso-groups-read-failed>{failed}</ListNotice> : null}
      {groups || !failed ? <table className={local.table}>
        <thead>
          <tr><th>{t("serverSSO.groupColumn")}</th><th>{t("ssoDirectory.filledBy")}</th>
            <th>{t("serverSSO.groupPeopleColumn")}</th><th aria-label={t("domainActionsColumn")} /></tr>
        </thead>
        <tbody>
          {groups?.length ? groups.map((group) => (
            <tr key={group.id} data-server-sso-group={group.id}>
              {/* A claimed group called something else here shows the name or ID its claim gives. The time goes under the
                  name, not in a column of its own, which left the name a letter a line in a narrow window. */}
              <td><strong>{group.name}</strong>
                {group.source === "claim" && group.externalId !== group.name ? <span className={css.groupValue}>{group.externalId}</span> : null}
                {group.syncedAt > 0 ? <span className={css.groupValue}>{t("ssoDirectory.lastMatched", { time: displayDateTime(group.syncedAt) })}</span> : null}</td>
              <td data-server-sso-group-source={group.source}>{t(sourceWords[group.source])}</td>
              <td>{t("serverSSO.groupPeople", { count: group.memberCount })}</td>
              <td className={local.actions}>
                <SettingsRowMenu label={t("organizationMemberMenu", { name: group.name })} data={{ "data-server-sso-group-menu": group.id }} rows={[
                  ...(group.source === "admin" ? [{ key: "members", label: t("serverSSO.groupEditMembers"), run: () => setChoosing(group) }] : []),
                  { key: "changes", label: t("ssoDirectory.changesRow"), run: () => setChangesOf(group) },
                  ...(group.source === "scim" ? [] : [
                    { key: "rename", label: t("serverSSO.rename"), run: () => setRenaming(group) },
                    { key: "remove", label: t("remove"), danger: true, disabled: busy === `remove:${group.id}`, run: () => void remove(group) },
                  ]),
                ]} />
              </td>
            </tr>
          )) : <tr><td colSpan={4} className={local.empty}>{groups ? t("serverSSO.noGroups") : t("serverSSO.reading")}</td></tr>}
        </tbody>
      </table> : null}
      {making ? (
        <ServerSSONameDialog title={t("serverSSO.addGroup")} initial="" busy={busy === "make"} onClose={() => setMaking(false)}
          onSave={(name, say) => run("make", () => ssoConnectionsApi.createGroup(session, connection.id, name), say)} />
      ) : null}
      {renaming ? (
        <ServerSSONameDialog title={t("serverSSO.rename")} initial={renaming.name} busy={busy === `rename:${renaming.id}`}
          onClose={() => setRenaming(null)}
          onSave={(name, say) => run(`rename:${renaming.id}`, () => ssoConnectionsApi.renameGroup(session, renaming.id, name), say)} />
      ) : null}
      {changesOf ? <CompanyGroupChangesDialog session={session} group={changesOf} onClose={() => setChangesOf(null)} /> : null}
      {choosing ? (
        <ServerSSOEmailsDialog title={t("serverSSO.groupEditMembers")} note={t("serverSSO.groupMembersNote")} read={readMembers}
          version={groups?.find((group) => group.id === choosing.id)?.syncedAt}
          readFailed={t("serverSSO.groupMembersReadFailed")} busy={busy === `members:${choosing.id}`} onClose={() => setChoosing(null)}
          onSave={(change, say) => run(`members:${choosing.id}`, () => ssoConnectionsApi.setGroupMembers(session, choosing.id, change), say)} />
      ) : null}
    </section>
  );
}
