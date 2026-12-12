import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import { useProductToast } from "./productToast";

/** How long a deletion for good goes before it says it is under way. */
const SAID_AFTER_MS = 2_000;

/**
 * A deletion for good that says, past the moment one expects it, that it is
 * under way, until it ends: a big page takes minutes, and one whose answer
 * the connection lost waits for the server (sendUntilAnswered) — from the
 * trash and from the page's banner alike.
 */
export function useDeletionUnderWay() {
  const { t } = useTranslation(["syncStatusBadge", "moveToDialog"]);
  const { dismissMessage, notify } = useProductToast();
  return useCallback(async <Result>(run: () => Promise<Result>) => {
    const progress = t("syncStatusBadge:pageBusy.deleting");
    const slow = window.setTimeout(() => notify(progress, "default",
      { label: t("moveToDialog:copy.dismiss"), onClick: () => {}, autoDismissMs: null, dismissible: false }, "progress"), SAID_AFTER_MS);
    try {
      return await run();
    } finally {
      window.clearTimeout(slow);
      dismissMessage(progress);
    }
  }, [dismissMessage, notify, t]);
}
