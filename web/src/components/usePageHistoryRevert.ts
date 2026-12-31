import { useState } from "react";
import { useTranslation } from "react-i18next";
import { notePageHistoryRevert } from "@/lib/pageHistoryRevertSteps";
import { useOptionalProductToast } from "@/lib/productToast";
import type { ProductStatusSink } from "@/lib/productStatus";
import { userErrorText } from "@/lib/settingsErrors";
import type { PageHistoryRevertResponse } from "@/pageHistoryWire.generated";
import type { Page, Session } from "@/types";
import { pageHistoryRevertKept, pageHistoryRevertStatus } from "./PageHistoryRevertButtons";
import type { PageHistoryRevertAsk } from "./PageHistoryRevertPanel";

/**
 * The revert a page's history asks about, and what follows it: the page as it
 * reads then, a notice of what was undone with "실행 취소", and the step ⌘Z
 * and ⌘⇧Z go over (notePageHistoryRevert), which outlast the history's window.
 */
export function usePageHistoryRevert({ session, onPageChange, say, onClose }: {
  session: Session;
  onPageChange?: (page: Page) => void;
  /** Where there are no notices. */
  say?: ProductStatusSink;
  onClose: () => void;
}) {
  const { t } = useTranslation(["updatesPanel", "common"]);
  const toast = useOptionalProductToast();
  const [ask, setAsk] = useState<PageHistoryRevertAsk | null>(null);
  const tell: ProductStatusSink | undefined = toast ? (message, tone) => toast.notify(message, tone) : say;
  function reverted({ pageId, versionId, connection }: PageHistoryRevertAsk, result: PageHistoryRevertResponse) {
    onPageChange?.(result.page);
    const message = pageHistoryRevertStatus(t, result, connection);
    if (result.reverted > 0) {
      const undo = notePageHistoryRevert(session, pageId, versionId, result, {
        told: (flipped) => {
          onPageChange?.(flipped.page);
          const stayed = pageHistoryRevertKept(t, flipped);
          if (stayed) tell?.(stayed, "default");
        },
        failed: (caught) => tell?.(userErrorText(caught, t("updatesPanel:versions.changeFailed"), true), "error"),
      });
      if (toast) toast.notify(message, "default", { label: t("updatesPanel:versions.undoRevert"), icon: "undo", onClick: () => { void undo(); } });
      else say?.(message, "default");
    } else tell?.(message, "default");
    setAsk(null);
    onClose();
  }
  return { ask, setAsk, reverted };
}
