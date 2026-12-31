import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { FormBlockIcon } from "@/icons/leafen";
import { isPackagedClient } from "@/lib/packagedClient";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { onWindowReturn } from "@/lib/windowReturn";
import styles from "../PublicFormView.module.css";

/**
 * Why a form isn't shown. "closed": a form shown here that stopped taking answers. "moved": one whose workspace is on
 * another server by now. "refused": one someone
 * signed in may not answer, whom it never asks to log in. "held": an operation holds its database's page for a while
 * (the server's form_held.go). "offline": the server didn't answer, which no one can mend here — it opens once the
 * server may answer.
 */
export type FormLoadFailure = "signin" | "unavailable" | "refused" | "closed" | "moved" | "held" | "offline" | "error";

const HELD_CHECK_MS = 5_000;

/**
 * Reads a form again by itself, not after the visitor presses "다시 시도": one the server didn't answer for once it may,
 * as a shared page does, and one held for a while every few seconds in sight, as whatever holds it is over in a moment.
 */
export function useFormReadAgain(failure: FormLoadFailure | null, read: () => void) {
  useEffect(() => {
    if (failure === "offline") return retryWhenServerMayAnswer(read);
    if (failure !== "held") return;
    const look = () => { if (document.visibilityState === "visible") read(); };
    const timer = window.setInterval(look, HELD_CHECK_MS);
    const stopReturn = onWindowReturn(look);
    return () => { window.clearInterval(timer); stopReturn(); };
  }, [failure, read]);
}

/** What stands in a form's place while it isn't shown: why, and what to do. */
export function FormAbsence({ failure, inApp, refusedWorkspace, movedTo, errorMessage, onRetry }: {
  failure: FormLoadFailure | null;
  inApp: boolean;
  /** The workspace whose members the refused form is for, where it may be named. */
  refusedWorkspace: string | null | undefined;
  /** Where one that moved takes answers now, "" where it isn't said. */
  movedTo: string;
  errorMessage: string;
  onRetry: () => void;
}) {
  const { t } = useTranslation(["formView", "common"]);
  // Signed out with nowhere to sign in, a members' form reads as one not
  // open to the public: its picture, the line saying the form isn't public
  // and its words in the middle.
  const centered = inApp || failure === "signin";
  // A form the server didn't answer for is not a form closed to the reader. Someone signed in it refused
  // is told whose members it is for, or to ask its maker, never to log in.
  const unread = failure === "error" || failure === "offline";
  const moved = failure === "moved";
  const title = failure === "closed" ? t("formView:closedFormTitle")
    : moved ? t("formView:movedFormTitle")
    : failure === "held" ? t("formView:heldFormTitle")
    : unread ? t("formView:loadFailedTitle")
      : failure === "refused" && refusedWorkspace ? t("formView:noticeWorkspaceNamed", { workspace: refusedWorkspace }) : t("formView:unavailableTitle");
  const body = failure === "closed" ? t("formView:closedFormBody")
    : moved ? movedTo ? t("formView:movedFormBody", { host: new URL(movedTo).host }) : t("formView:movedFormAsk")
    : failure === "held" ? t("formView:heldFormBody")
    : failure === "offline" ? t("formView:loadOffline")
      : failure === "refused" ? t(refusedWorkspace ? "formView:refusedMemberBody" : "formView:unavailableSignedInBody") : errorMessage || t("formView:unavailableBody");
  return (
    <main className={styles.page} data-place={centered ? "app" : undefined} data-centered={centered || undefined}>
      <div className={styles.state} role="status" data-form-unavailable={failure}>
        {centered ? <FormBlockIcon size="card" className={styles.stateMark} aria-hidden="true" /> : null}
        <h1>{title}</h1>
        <p>{body}</p>
        {/* In another site's frame, and in the apps, whose window is this server's, it opens in a window of its own. */}
        {moved && movedTo ? (
          <div className={styles.confirmationActions}>
            <a className={styles.confirmationAction} href={movedTo} data-form-moved-open
              {...(isPackagedClient() || window.self !== window.top ? { target: "_blank", rel: "noopener noreferrer" } : {})}>
              {t("formView:movedFormOpen")}
            </a>
          </div>
        ) : null}
        {unread && <button type="button" onClick={onRetry}>{t("common:retry")}</button>}
      </div>
    </main>
  );
}
