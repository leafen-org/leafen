import { useEffect } from "react";
import { boxFaultSaid, boxFaultsElsewhere, countBoxes, followBoxFault, type BoxFault } from "../../../shared-web/src/boxApart";
import { i18next } from "@/i18n";
import { errorReportUrl } from "@/lib/errorReport";
import { useProductToast } from "@/lib/productToast";
import { logProductError } from "@/lib/safeErrorLog";
import { isScreenLoadFailure } from "@/lib/screenLoad";
import { failedBuildAsset } from "@/lib/staleBuild";
import { fetchAheadInTurn } from "@/lib/startSettled";

// A screen's code that didn't come, or that a new build of the server's took the place of, is mended by a new load of
// the page, which the boundaries round the page make (ErrorBoundary.tsx).
boxFaultsElsewhere((error) => isScreenLoadFailure(error) || failedBuildAsset(error) !== null);

const BOX = '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"], [role="tooltip"], [data-overlay-root] > *';
countBoxes(() => document.querySelectorAll(BOX).length);

// The line's words in every language, no part of a start: here by the time a window is opened.
const words = () => import("../../../shared-web/src/boxFaultWords");
fetchAheadInTurn(words);

/** How long the toast stays: long enough to press what it offers. */
const SAID_FOR_MS = 10_000;

async function wordsOf(fault: BoxFault) {
  try {
    return (await words()).boxFaultWords(fault.closed);
  } catch {
    return i18next.t("errorBoundary:title");
  }
}

/**
 * Says, in the pages' own toast, that a window or menu couldn't be drawn and went alone (lib/boxApart.tsx), and offers
 * to report it; keeps it for the person's own log as the page's error screen does.
 */
export function BoxFaultToast() {
  const { notify } = useProductToast();
  useEffect(() => followBoxFault(() => {
    const fault = boxFaultSaid();
    if (!fault) return;
    const { error, reference } = fault;
    logProductError("error", "error-boundary.render", error, {
      diagnosticReference: reference,
      errorCode: "LEAFEN_RENDER_FAILED",
      causeCode: "LEAFEN_UNKNOWN",
      causeStage: "render",
    });
    const report = () => {
      window.open(errorReportUrl({
        errorClass: "render-crash", pathname: window.location.pathname, reference, userAgent: navigator.userAgent,
      }), "_blank", "noopener,noreferrer");
    };
    void wordsOf(fault).then((said) => notify(said, "error", {
      label: i18next.t("errorBoundary:reportIssue"), autoDismissMs: SAID_FOR_MS, onClick: report,
    }));
  }), [notify]);
  return null;
}
