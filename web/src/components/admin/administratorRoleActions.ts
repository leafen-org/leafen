import type { TFunction } from "i18next";
import { api } from "../../api";
import type { AdministratorManagedAccount } from "../../administratorWire.generated";
import { newId } from "../../lib/ids";
import { LocalizedError } from "@/lib/settingsErrors";
import type { Session } from "../../types";
import { confirmAction } from "../ConfirmActionDialog";
import { accountChangedMeanwhile, serverOwnerRefusal } from "./administratorAccountFailures";

/**
 * The server owner's changes on Server admin › Users: making or removing an
 * administrator, and handing the server's ownership to one, asked first as
 * the owner can't take it back (only the new owner hands it on again); the
 * list is read again after, as two rows changed.
 */
export function administratorRoleActions({ session, t, tc, runAction, applyAccount, refresh, said }: {
  session: Session; t: TFunction; tc: TFunction;
  runAction(accountId: string, operation: (signal: AbortSignal) => Promise<void>): Promise<void>;
  applyAccount(account: AdministratorManagedAccount): void;
  refresh(): Promise<void>;
  said(text: string): void;
}) {
  return {
    async setAdministrator(account: AdministratorManagedAccount) {
      await runAction(account.id, async (signal) => {
        try {
          const result = await api.setAdministratorAccountRole(session, account.id, {
            requestId: newId(), expectedRevision: account.revision, administrator: !account.administrator,
          }, signal);
          applyAccount(result.account);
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
        said(tc("users.ownershipHandedOn", { name }));
      });
    },
  };
}
