import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  listManagedUsers,
  listMoreManagedUsers,
  logOutManagedUsers,
  resetManagedUserPasswords,
  type ManagedUser,
  type ManagedUserFilter,
  type ManagedUserList,
} from "./organizationManagedUsers";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import table from "@/components/settings/DeveloperSettings.module.css";
import { ManagedUserProfile } from "./ManagedUserProfile";
import { ManagedUsersWorkspaceFilter } from "./ManagedUsersWorkspaceFilter";
import styles from "@/components/settings/SettingsItemRows.module.css";
import { styles as settingsStyles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { activeDateLocale } from "@/lib/i18n";
import { AppSelect } from "@/components/AppSelect";
import { GuideSettingsRow } from "@/components/GuideHelp";
import type { OrganizationManagedUsersProps } from "@/lib/organizationModule";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { useServerSignInReach } from "./IdentityServerSignIn";
import { listed as inList, noted } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { useRuntimeConfig } from "@/lib/useRuntimeConfig";

/**
 * The Identity item's "사용자 관리", for the managed users: it applies to
 * everyone on the organization's verified
 * domains; the dashboard lists them with their workspaces — other
 * organizations' marked external — last activity, 2-step verification and
 * suspension, searched by name, email or ID and filtered by workspace and
 * 2-step method (the workspaces searched and read on, ManagedUsersWorkspaceFilter),
 * a window of people at a time read on with "더 보기" under the same search and
 * filters, and opens one person's profile with the actions on them;
 * the policies follow (ManagedUserPolicies), then "관리 대상 사용자 모두
 * 로그아웃" and "모든 관리 대상 사용자의 비밀번호 재설정", for all but the admin.
 * The actions on the accounts are the server management page's, where the
 * dashboard opens at once (`place` "server", at `account`'s profile when
 * asked), the two for all among them; in "신원" the dashboard stays, its
 * profile's suspension leading there (ManagedUserProfile), with the policies.
 */
export function IdentityManagedUsers({ session, organizationId, place = "identity", account, openOnServer }: OrganizationManagedUsersProps) {
  const { t } = useTranslation("workspaceSettingsDialog");
  // Only where the server sends mail does it say that a password reset is told of by mail.
  const mailed = { context: useRuntimeConfig()?.emailRecoveryAvailable === false ? "noMail" : undefined };
  const onServer = place === "server";
  // The managed people are the server's: in "신원", one who keeps none of
  // its SSO connections reads that its administrators keep them.
  const reached = useServerSignInReach(session);
  const keptOnServer = !onServer && reached === false;
  const [open, setOpen] = useState(onServer);
  // The account the page was opened at, opened once the first window is read:
  // from it when it holds them, else read by the account's ID — a person
  // past the first window by name opens all the same; one not among the
  // managed people is said so, over the list (askedMissing).
  const asked = useRef(account);
  const [askedMissing, setAskedMissing] = useState(false);
  const [filter, setFilter] = useState<ManagedUserFilter>({ query: "", workspaceId: "", twoStep: "" });
  const [users, setUsers] = useState<ManagedUserList | null>(null);
  const [selected, setSelected] = useState<ManagedUser | null>(null);
  const [confirmingAll, setConfirmingAll] = useState<"" | "logout" | "password">("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  // A failed read of the people (the next window's: more), said where they
  // show with a way to read again; an action that failed is `error`.
  const [readFailed, setReadFailed] = useState<{ text: string; more: boolean } | null>(null);
  const [readTurn, setReadTurn] = useState(0);
  // The filter the people shown were read with, and a read of the next window.
  const listed = useRef(filter);
  const more = useRef<AbortController | null>(null);
  const [readingMore, setReadingMore] = useState(false);

  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      listManagedUsers(session, organizationId, filter, controller.signal)
        .then((list) => {
          // A new list ends a read on from the one before.
          more.current?.abort();
          more.current = null;
          setReadingMore(false);
          listed.current = filter;
          setUsers(list);
          setReadFailed(null);
          const id = asked.current;
          asked.current = undefined;
          const wanted = id ? list.items.find((user) => user.id === id) : undefined;
          if (wanted) setSelected(wanted);
          if (!id || wanted) return;
          listManagedUsers(session, organizationId, { query: id, workspaceId: "", twoStep: "" }, controller.signal)
            .then((found) => {
              const person = found.items.find((user) => user.id === id);
              if (person) setSelected(person); else setAskedMissing(true);
            }, (failure: unknown) => {
              if (controller.signal.aborted) return;
              // Read again, it looks for them again.
              asked.current = id;
              setReadFailed({ text: settingsErrorMessage(failure, t("managedUsersLoadFailed")), more: false });
            });
        })
        .catch((failure) => {
          if (controller.signal.aborted) return;
          setReadFailed({ text: settingsErrorMessage(failure, t("managedUsersLoadFailed")), more: false });
          // Nothing of the people another search or filter found stays.
          setUsers(null);
        });
    }, filter.query ? 250 : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [open, organizationId, filter, readTurn, session, t]);

  // The next window, under the search and filters the people shown were read with.
  async function readMore() {
    const cursor = users?.nextCursor;
    if (!cursor || more.current) return;
    const controller = new AbortController();
    more.current = controller;
    setReadingMore(true);
    setReadFailed(null);
    try {
      const next = await listMoreManagedUsers(session, organizationId, listed.current, cursor, controller.signal);
      if (controller.signal.aborted) return;
      setUsers((current) => current && current.nextCursor === cursor
        ? { ...current, items: [...current.items, ...next.items], hasMore: next.hasMore, nextCursor: next.nextCursor }
        : current);
    } catch (failure) {
      if (!controller.signal.aborted) setReadFailed({ text: settingsErrorMessage(failure, t("managedUsersLoadFailed")), more: true });
    } finally {
      if (more.current === controller) {
        more.current = null;
        setReadingMore(false);
      }
    }
  }

  function changed(user: ManagedUser) {
    setSelected(user);
    setUsers((current) => current && { ...current, items: current.items.map((item) => (item.id === user.id ? user : item)) });
  }

  // "모두 로그아웃" and "모든 관리 대상 사용자의 비밀번호 재설정", each confirmed first.
  async function actOnAll(kind: "logout" | "password") {
    setBusy("all");
    setError("");
    try {
      if (kind === "logout") {
        const result = await logOutManagedUsers(session, organizationId);
        setNotice(t("managedUsersLoggedOutAll", { count: result.users }));
      } else {
        const result = await resetManagedUserPasswords(session, organizationId);
        setNotice(t("managedUsersPasswordResetAllDone", { count: result.users }));
      }
      setConfirmingAll("");
    } catch (failure) {
      setError(settingsErrorMessage(failure, t(kind === "logout" ? "managedUsersLogoutFailed" : "managedUserActionFailed")));
    } finally {
      setBusy("");
    }
  }

  const date = (value: number) => value > 0
    ? new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(new Date(value))
    : t("managedUsersNever");
  return (
    <section className={settingsStyles.section} role="region" aria-label={t("managedUsersTitle")} data-managed-users={place}>
      {onServer ? null : <>
        <div className={settingsStyles.sectionTitle}>{t("managedUsersTitle")}</div>
        <p className={settingsStyles.organizationMeta}>{t("managedUsersDescription")}</p>
        <GuideSettingsRow place="identity" words="managedUsers" spacing="lead" />
      </>}
      <div className={styles.rowStack}>
        {keptOnServer ? (
          <div className={settingsStyles.securityRow} data-managed-users-kept-on-server>
            <div className={settingsStyles.securityInstruction}>
              <strong>{t("identityServerSignIn.managed")}</strong>
              <span>{t("identityServerSignIn.keptBy")}</span>
            </div>
          </div>
        ) : onServer ? null : <div className={settingsStyles.securityRow}>
          <div className={settingsStyles.securityInstruction}>
            <strong>{t("managedUsersDashboard")}</strong>
            <span>{t("managedUsersDashboardDescription")}</span>
          </div>
          <button type="button" className={settingsStyles.secondaryButton} aria-expanded={open} onClick={() => { setOpen((value) => !value); setSelected(null); }}
            data-managed-users-dashboard>
            {t(open ? "managedUsersClose" : "managedUsersOpen")}
          </button>
        </div>}
        {open && selected ? (
          <ManagedUserProfile key={selected.id} session={session} organizationId={organizationId} user={selected}
            onChange={changed} onBack={() => setSelected(null)} place={place} openOnServer={openOnServer} />
        ) : open ? (
          <div data-managed-users-list>
            <div className={styles.filters}>
              <input type="search" value={filter.query} placeholder={t("managedUsersSearch")} aria-label={t("managedUsersSearch")}
                onChange={(event) => { setAskedMissing(false); setFilter((current) => ({ ...current, query: event.target.value })); }} />
              <ManagedUsersWorkspaceFilter session={session} organizationId={organizationId} value={filter.workspaceId}
                first={users ? { items: users.workspaceChoices, nextCursor: users.workspaceChoicesNextCursor } : null}
                onChange={(workspaceId) => setFilter((current) => ({ ...current, workspaceId }))} />
              <AppSelect value={filter.twoStep} aria-label={t("managedUsersFilterTwoStep")} data-managed-users-two-step
                onChange={(event) => setFilter((current) => ({ ...current, twoStep: event.target.value as ManagedUserFilter["twoStep"] }))}>
                <option value="">{t("managedUsersFilterTwoStep")}</option>
                <option value="totp">{t("managedUsersTwoStepTotp")}</option>
                <option value="none">{t("managedUsersTwoStepNone")}</option>
              </AppSelect>
            </div>
            {/* Narrowed to no one, it says the search found nobody — not that no one
                is on the verified domains (2026-11-05). */}
            {askedMissing ? (
              <div className={styles.empty} role="status" data-managed-users-asked-missing>{t("managedUsersAskedMissing")}</div>
            ) : null}
            {readFailed ? (
              <ListNotice role="alert" data-managed-users-read-failed onRetry={() => {
                if (readFailed.more) void readMore(); else { setReadFailed(null); setReadTurn((turn) => turn + 1); }
              }}>{readFailed.text}</ListNotice>
            ) : null}
            {!users ? null : users.items.length === 0 ? (
              <div className={styles.empty}>
                {t(filter.query.trim() || filter.workspaceId || filter.twoStep ? "noSearchResults" : "managedUsersEmpty")}
              </div>
            ) : (
              <table className={table.tokens}>
                <thead>
                  <tr>
                    <th scope="col">{t("managedUsersColumnName")}</th>
                    <th scope="col">{t("managedUsersColumnWorkspaces")}</th>
                    <th scope="col">{t("managedUsersColumnLastActive")}</th>
                    <th scope="col">{t("managedUsersColumnTwoStep")}</th>
                    <th scope="col"><span className={table.hidden}>{t("managedUsersManage")}</span></th>
                  </tr>
                </thead>
                <tbody>
                  {users.items.map((user) => (
                    <tr key={user.id} data-managed-user={user.id}>
                      <td className={table.name}>
                        {user.name || user.email}
                        {user.suspended ? (
                          <span className={styles.badge}> · {t(user.deletionDueAt > 0 ? "managedUserDeletionScheduled" : "managedUsersSuspended")}</span>
                        ) : null}
                        <br /><small {...ownWords("ltr")}>{user.email}</small>
                      </td>
                      <td className={table.wraps}>
                        {inList(user.workspaces.map((workspace) => (workspace.external
                          ? noted(workspace.name, t("managedUsersExternal")) : workspace.name))) || "—"}
                      </td>
                      <td>{date(user.lastActiveAt)}</td>
                      <td>{t(user.twoStep ? "managedUsersTwoStepOn" : "managedUsersTwoStepOff")}</td>
                      <td className={table.actions}>
                        <button type="button" className={table.secondary} data-managed-user-open
                          aria-label={t("managedUsersManageNamed", { name: user.name || user.email })}
                          onClick={() => { setNotice(""); setAskedMissing(false); setSelected(user); }}>
                          {t("managedUsersManage")}
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            {users?.nextCursor ? (
              <button type="button" className={settingsStyles.secondaryButton} disabled={readingMore} data-managed-users-more
                onClick={() => void readMore()}>
                {t("loadMore")}
              </button>
            ) : null}
          </div>
        ) : null}
        {/* The two for all: done on the server management page; here, their places lead there. */}
        {!onServer && !openOnServer ? null : ([
          ["logout", "managedUsersLogoutAll", "managedUsersLogoutAllDescription", "managedUsersLogoutAllButton", "managedUsersLogoutAllConfirm", "logout-all"],
          ["password", "managedUsersPasswordResetAll", "managedUsersPasswordResetAllDescription", "managedUsersPasswordResetAllButton",
            "managedUsersPasswordResetAllConfirm", "password-reset-all"],
        ] as const).map(([kind, title, description, button, confirm, data]) => (
          <div key={kind} className={settingsStyles.securityRow}>
            <div className={settingsStyles.securityInstruction}>
              <strong>{t(title)}</strong>
              <span>{t(description, mailed)}</span>
            </div>
            {confirmingAll === kind ? (
              <span className={table.actions}>
                <button type="button" className={table.danger} disabled={busy === "all"} onClick={() => void actOnAll(kind)}
                  {...{ [`data-managed-users-${data}-confirm`]: true }}>
                  {t(confirm)}
                </button>
                <button type="button" className={table.secondary} onClick={() => setConfirmingAll("")}>{t("managedUsersCancel")}</button>
              </span>
            ) : (
              <button type="button" className={settingsStyles.secondaryButton}
                onClick={() => { if (!onServer) { openOnServer?.(); return; } setNotice(""); setConfirmingAll(kind); }}
                {...{ [`data-managed-users-${data}`]: true }}>
                {t(button)}
                {onServer ? null : <ArrowUpRightIcon size="small" aria-hidden="true" />}
              </button>
            )}
          </div>
        ))}
        {notice ? <div className={styles.empty} role="status">{notice}</div> : null}
        {error ? <div className={settingsStyles.errorText} role="alert">{error}</div> : null}
      </div>
    </section>
  );
}
