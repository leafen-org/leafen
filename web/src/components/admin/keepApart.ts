import { confirmAction } from "@/components/ConfirmActionDialog";

/**
 * Asks whether a server whose data went to another is to take changes on its own
 * again, saying what follows: two servers with the same people, each with what
 * changes on it from then on, and each sending its mail and running its
 * automations (internal/app/server_work_held.go). Nothing joins them again, so
 * both places it is offered at ask first.
 */
export const sureToKeepApart = (t: (key: string) => string): Promise<boolean> => confirmAction({
  message: t("replication.keepApartQuestion"), detail: t("replication.keepApartWarning"), confirmLabel: t("replication.keepApartConfirm"), danger: true,
});
