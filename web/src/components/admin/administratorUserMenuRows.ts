import type { TFunction } from "i18next";
import type { AdministratorManagedAccount } from "../../administratorWire.generated";
import type { SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";

type AccountAction = (account: AdministratorManagedAccount) => unknown;

/**
 * An account's row menu in Settings › Server › Users: what an administrator
 * does to another account. Each action closes the menu first. "Turn off
 * 2-step verification" shows for an account with an authenticator, beside
 * the password's reset: its person lost the authenticator and its recovery
 * codes (internal/app/administrator_account_two_step.go). Making or removing
 * an administrator and handing the server's ownership to one are the
 * server owner's alone (internal/app/administrator_account_role.go), so only
 * the owner's menus have them; the owner's own row has no menu.
 */
export function administratorUserMenuRows(account: AdministratorManagedAccount, { t, tc, close, toggleDevices, actions, owner }: {
  t: TFunction; tc: TFunction; close(): void; toggleDevices(account: AdministratorManagedAccount): void;
  actions: Record<"setAdministrator" | "handOnOwnership" | "revokeSessions" | "resetPassword" | "turnOffTwoStep" | "makeDeviceCode" | "setAccountDisabled" | "startCleanup", AccountAction>;
  /** The one reading is the server's owner. */
  owner: boolean;
}): SidebarMenuRow[] {
  const mutable = account.status === "active" || account.status === "disabled";
  const act = (run: AccountAction) => () => { close(); void run(account); };
  return [
    ...(owner ? [{ key: "admin", label: account.administrator ? t("removeAdmin") : t("makeAdmin"), disabled: account.administrator ? !mutable : account.status !== "active",
      data: { "data-administrator-user-action": "admin" }, run: act(actions.setAdministrator) }] : []),
    ...(owner && account.administrator ? [{ key: "owner", label: tc("users.handOnOwnership"), disabled: account.status !== "active",
      data: { "data-administrator-user-action": "owner" }, run: act(actions.handOnOwnership) }] : []),
    { key: "devices", label: tc("users.devices"), disabled: account.status === "deleted", data: { "data-administrator-user-action": "devices" },
      run: () => { close(); toggleDevices(account); } },
    { key: "sessions", label: tc("users.revokeSessions"), disabled: !mutable, data: { "data-administrator-user-action": "sessions" }, run: act(actions.revokeSessions) },
    // A password signs in with an email only, so one with none gets a device code instead (2026-10-26:
    // its reset gave a password it couldn't use and signed it out).
    ...(account.email ? [{ key: "password", label: tc("users.resetPassword"), disabled: !mutable, data: { "data-administrator-user-action": "password" }, run: act(actions.resetPassword) }] : []),
    ...(account.twoStep ? [{ key: "twoStep", label: tc("users.turnOffTwoStep"), disabled: !mutable, data: { "data-administrator-user-action": "two-step" }, run: act(actions.turnOffTwoStep) }] : []),
    { key: "code", label: tc("users.deviceCode"), disabled: account.status !== "active", data: { "data-administrator-user-action": "code" }, run: act(actions.makeDeviceCode) },
    { key: "disable", label: account.status === "disabled" ? tc("users.restore") : tc("users.disable"), disabled: !mutable, separatorBefore: true,
      data: { "data-administrator-user-action": "disable" }, run: act(actions.setAccountDisabled) },
    { key: "delete", label: account.status === "deleting" ? tc("users.continueDeletion") : tc("users.delete"),
      data: { "data-administrator-user-action": "delete" }, run: act(actions.startCleanup) },
  ];
}
