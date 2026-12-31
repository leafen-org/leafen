import type { TFunction } from "i18next";
import { api } from "../../api";
import type { AdministratorManagedAccount } from "../../administratorWire.generated";
import { newId } from "../../lib/ids";
import { LocalizedError } from "@/lib/settingsErrors";
import type { useProductToast } from "@/lib/productToast";
import type { Session } from "../../types";
import { confirmAction } from "../ConfirmActionDialog";
import { accountChangedMeanwhile, accountError, serverOwnerRefusal } from "./administratorAccountFailures";

/**
 * The server owner's changes on Server admin › Users: making or removing an
 * administrator, and handing the server's ownership to one, asked first as
 * the owner can't take it back (only the new owner hands it on again); the
 * list is read again after, as two rows changed. Making an administrator,
 * the widest leave the server gives, asks first too, by name and with what
 * it lets them do; removing one goes at once. Either is said once done,
 * with the way to take it back.
 */
export function administratorRoleActions({ session, t, tc, runAction, applyAccount, refresh, toast }: {
  session: Session; t: TFunction; tc: TFunction;
  runAction(accountId: string, operation: (signal: AbortSignal) => Promise<void>): Promise<void>;
  applyAccount(account: AdministratorManagedAccount): void;
  refresh(): Promise<void>;
  toast: Pick<ReturnType<typeof useProductToast>, "notify" | "dismissMessage">;
}) {
  const { notify } = toast;
  // What the account is now takes the place of what was said of it before, which is no longer so.
  const sayRole = ({ administrator, name, email }: AdministratorManagedAccount, undo?: () => void) => {
    const said = (made: boolean) => tc(made ? "users.administratorMade" : "users.administratorRemoved", { name: name || email });
    toast.dismissMessage(said(!administrator));
    notify(said(administrator), undefined, undo && { label: t("rowMenu:actions.undo"), onClick: undo });
  };
  const setRole = async (account: AdministratorManagedAccount, administrator: boolean, signal?: AbortSignal) => {
    const { account: changed } = await api.setAdministratorAccountRole(session, account.id, { requestId: newId(), expectedRevision: account.revision, administrator }, signal);
    applyAccount(changed);
    return changed;
  };
  // Pressed on the notice, perhaps with the list closed: it says itself how it went.
  const takeBack = async (changed: AdministratorManagedAccount) => {
    try {
      sayRole(await setRole(changed, !changed.administrator));
    } catch (cause) {
      notify(accountChangedMeanwhile(cause) ? tc("users.changedMeanwhile") : accountError(cause, t("errUpdateInstanceAdmin"), t("common:labels.reference")), "error");
      await refresh();
    }
  };
  return {
    async setAdministrator(account: AdministratorManagedAccount) {
      const making = !account.administrator;
      if (making && !await confirmAction({ message: tc("users.confirmMakeAdministrator", { name: account.name || account.email }),
        detail: tc("users.confirmMakeAdministratorDetail"), confirmLabel: t("makeAdmin"), danger: true })) return;
      await runAction(account.id, async (signal) => {
        try {
          const changed = await setRole(account, making, signal);
          sayRole(changed, () => void takeBack(changed));
        } catch (cause) {
          if (signal.aborted || accountChangedMeanwhile(cause) || serverOwnerRefusal(cause)) throw cause;
          throw new LocalizedError(t("errUpdateInstanceAdmin"));
        }
      });
    },
    async handOnOwnership(account: AdministratorManagedAccount) {
      const name = account.name || account.email;
      if (!await confirmAction({ message: tc("users.confirmHandOnOwnership", { name }), detail: tc("users.confirmHandOnOwnershipDetail"),
        confirmLabel: tc("users.handOnOwnershipAction"), danger: true })) return;
      await runAction(account.id, async (signal) => {
        await api.handOnServerOwnership(session, account.id, { requestId: newId(), expectedRevision: account.revision }, signal);
        await refresh();
        notify(tc("users.ownershipHandedOn", { name }));
      });
    },
  };
}
