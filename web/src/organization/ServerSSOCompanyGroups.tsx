import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import type { CompanyGroup, SSOConnection } from "@/enterpriseSAMLWire.generated";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import local from "@/components/settings/SettingsRows.module.css";
import { SettingsRowMenu } from "@/components/settings/SettingsRowMenu";
import { Plus } from "@/icons/leafen";
import { useOptionalProductToast } from "@/lib/productToast";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { ServerSSOEmailsDialog, ServerSSONameDialog } from "./ServerSSODialogs";
import { ssoConnectionsApi } from "./ssoConnectionsApi";
import { EmailListRefused } from "./ssoEmailListRefusal";

/**
 * A connection's company groups: lists of people, not permissions — the
 * ones its directory sends, kept in the identity provider, and the ones its
 * administrators make here of the connection's people. The documents use
 * them as the groups of the organization taking the connection's people.
 * A read that fails says so with a way to read again — never as no groups,
 * nor as a group with no one on it to save over its people.
 */
export function ServerSSOCompanyGroups({ session, connection }: { session: Session; connection: SSOConnection }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  const [groups, setGroups] = useState<CompanyGroup[] | null>(null);
  const [failed, setFailed] = useState("");
  const [reads, setReads] = useState(0);
  const [busy, setBusy] = useState("");
  const [making, setMaking] = useState(false);
  const [renaming, setRenaming] = useState<CompanyGroup | null>(null);
  const [choosing, setChoosing] = useState<CompanyGroup | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    ssoConnectionsApi.listGroups(session, connection.id, controller.signal).then((list) => {
      setGroups(list.groups);
      setFailed("");
    }, (error: unknown) => {
      if (!controller.signal.aborted) setFailed(settingsErrorMessage(error, t("serverSSO.groupsReadFailed")));
    });
    return () => controller.abort();
  }, [session, connection.id, connection.companyGroups, reads, t]);
  const readAgain = useCallback(() => setReads((value) => value + 1), []);

  const run = useCallback(async (key: string, action: () => Promise<unknown>) => {
    setBusy(key);
    try {
      await action();
      setReads((value) => value + 1);
      return true;
    } catch (error) {
      // A list refused for its lines is the members dialog's to point at.
      if (error instanceof EmailListRefused) throw error;
      toast?.notify(settingsErrorMessage(error, t("serverSSO.changeFailed")));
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
      confirmLabel: t("remove"), danger: true })) return;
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
      {failed ? <ListNotice role="alert" onRetry={readAgain} data-server-sso-groups-read-failed>{failed}</ListNotice> : null}
      {groups || !failed ? <table className={local.table}>
        <thead>
          <tr><th>{t("serverSSO.groupColumn")}</th><th>{t("serverSSO.groupSourceColumn")}</th>
            <th>{t("serverSSO.groupPeopleColumn")}</th><th aria-label={t("domainActionsColumn")} /></tr>
        </thead>
        <tbody>
          {groups?.length ? groups.map((group) => (
            <tr key={group.id} data-server-sso-group={group.id}>
              <td><strong>{group.name}</strong></td>
              <td>{group.source === "scim" ? t("serverSSO.groupFromDirectory") : t("serverSSO.groupByAdministrator")}</td>
              <td>{t("serverSSO.groupPeople", { count: group.memberCount })}</td>
              <td className={local.actions}>
                {group.source === "admin" ? (
                  <SettingsRowMenu label={t("organizationMemberMenu", { name: group.name })} rows={[
                    { key: "members", label: t("serverSSO.groupEditMembers"), run: () => setChoosing(group) },
                    { key: "rename", label: t("serverSSO.rename"), run: () => setRenaming(group) },
                    { key: "remove", label: t("remove"), danger: true, disabled: busy === `remove:${group.id}`, run: () => void remove(group) },
                  ]} />
                ) : null}
              </td>
            </tr>
          )) : <tr><td colSpan={4} className={local.empty}>{groups ? t("serverSSO.noGroups") : t("serverSSO.reading")}</td></tr>}
        </tbody>
      </table> : null}
      {making ? (
        <ServerSSONameDialog title={t("serverSSO.addGroup")} initial="" busy={busy === "make"} onClose={() => setMaking(false)}
          onSave={(name) => run("make", () => ssoConnectionsApi.createGroup(session, connection.id, name))} />
      ) : null}
      {renaming ? (
        <ServerSSONameDialog title={t("serverSSO.rename")} initial={renaming.name} busy={busy === `rename:${renaming.id}`}
          onClose={() => setRenaming(null)}
          onSave={(name) => run(`rename:${renaming.id}`, () => ssoConnectionsApi.renameGroup(session, renaming.id, name))} />
      ) : null}
      {choosing ? (
        <ServerSSOEmailsDialog title={t("serverSSO.groupEditMembers")} note={t("serverSSO.groupMembersNote")} read={readMembers}
          readFailed={t("serverSSO.groupMembersReadFailed")} busy={busy === `members:${choosing.id}`} onClose={() => setChoosing(null)}
          onSave={(emails) => run(`members:${choosing.id}`, () => ssoConnectionsApi.setGroupMembers(session, choosing.id, emails))} />
      ) : null}
    </section>
  );
}
