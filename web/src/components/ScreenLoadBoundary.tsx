import { Component, type ReactNode } from "react";
import { i18next } from "@/i18n";
import { createErrorReference } from "@/lib/errorReport";
import { reloadWhenAtRest } from "@/lib/reloadAtRest";
import { logProductError } from "@/lib/safeErrorLog";
import { isScreenLoadFailure, LATE_CODE_GRACE_MS, screenCodeStillComing, withLoadDeadline } from "@/lib/screenLoad";
import { loadScreenCodeAgain } from "@/lib/appFileAgain";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { buildAssetGone, failedBuildAsset } from "@/lib/staleBuild";
import { ConfirmCard } from "./ConfirmActionDialog";
import styles from "./ScreenLoadBoundary.module.css";

// A failure that may pass at once (a browser that dropped a module's request
// while many tabs loaded) is tried again this soon, when the server has the file.
const FIRST_ASK_MS = 2_000;
const ASK_WAIT_MS = 10_000;

type ScreenLoadBoundaryProps = {
  children: ReactNode;
  /** Draws the screen again, its code loaded anew; `serverHadIt` when the server said it has the file. */
  retry: (serverHadIt: boolean) => void;
  /** The screen is a window: its card is one too, and closes it. */
  onClose?: () => void;
  /** What shows in place of the card, for a small part (null: nothing). */
  standIn?: ReactNode;
  /** This drawing follows a try made because the server had the file. */
  serverHadIt: boolean;
};

type ScreenLoadBoundaryState = {
  failure: Error | null;
  reference: string;
  /** The file belongs to a build the server replaced: the boundary above moves the app to the new one. */
  handOver: boolean;
  /** "다시 시도" was pressed: the page loads again, unless the server says it is away. */
  pressed: boolean;
};

/**
 * Keeps a screen's code that didn't come to the place the screen draws — its
 * window, panel or view — and draws that place again once the code can come:
 * when the server answers again and still has the file, or the late code
 * arrives; code that neither comes nor fails, or failed without naming its
 * file, comes by a new load of the page. The rest of the app goes on
 * meanwhile. A file the server no longer has (a new build went up) goes to
 * the boundary above, which moves the app to the new build (ErrorBoundary);
 * any other failure of the screen too.
 */
export class ScreenLoadBoundary extends Component<ScreenLoadBoundaryProps, ScreenLoadBoundaryState> {
  state: ScreenLoadBoundaryState = { failure: null, reference: "", handOver: false, pressed: false };

  // Gone, or handed its place to a new drawing: it waits for nothing more.
  private over = false;
  private stopWaiting = () => {};

  static getDerivedStateFromError(error: Error): Partial<ScreenLoadBoundaryState> {
    return { failure: error, reference: createErrorReference(), handOver: false, pressed: false };
  }

  componentDidCatch(error: Error) {
    if (!isScreenLoadFailure(error) && !failedBuildAsset(error)) return;
    // Reported as the app's boundary reports a screen that couldn't draw, under the card's reference.
    logProductError("error", "error-boundary.render", error, {
      diagnosticReference: this.state.reference,
      errorCode: "LEAFEN_RENDER_FAILED",
      causeCode: "LEAFEN_UNKNOWN",
      causeStage: "render",
    });
    const coming = screenCodeStillComing(error);
    if (coming) {
      // Late code is drawn the moment it comes; code that fails at last is asked after as any.
      void coming.then(() => this.retry(false), (cause: unknown) => this.waitForServer(cause));
      // A load that neither comes nor fails may be stuck in this page: asked
      // for again here, it waits on the same request (a browser fetches a
      // module once a page), and only a new load of the page asks anew —
      // made once that takes nothing from the person and lands on the app
      // (reloadAtRest.ts), and withdrawn if the code comes meanwhile. At once
      // where the page's own requests hear nothing at all while a new load
      // is answered; where the page hears the server the code may still be
      // on its way over a slow link, and is waited for as late code is
      // (LATE_CODE_GRACE_MS) before the page loads again for it.
      const stuckReload = reloadWhenAtRest({ shown: true, why: "screen-code-stuck", stuckOnly: true });
      let lateReload = () => {};
      const grace = window.setTimeout(() => {
        if (!this.over) lateReload = reloadWhenAtRest({ shown: true, why: "screen-code-stuck" });
      }, LATE_CODE_GRACE_MS);
      this.stopWaiting = () => {
        window.clearTimeout(grace);
        stuckReload();
        lateReload();
      };
      return;
    }
    this.waitForServer(error);
  }

  componentWillUnmount() {
    this.over = true;
    this.stopWaiting();
  }

  // "다시 시도" loads the page again as a reload does (appFileAgain.ts):
  // the screen's code asked for again in this page fails again.
  private press = () => {
    if (this.over || this.state.pressed) return;
    this.setState({ pressed: true });
    void loadScreenCodeAgain().then((reloading) => {
      if (!reloading && !this.over) this.setState({ pressed: false });
    });
  };

  private retry(serverHadIt: boolean) {
    if (this.over) return;
    this.over = true;
    this.stopWaiting();
    this.props.retry(serverHadIt);
  }

  private waitForServer(error: unknown) {
    if (this.over) return;
    this.stopWaiting();
    const asset = failedBuildAsset(error);
    // Without the file's name (Safari's message names none) there is no
    // asking whether the server has it, and drawn again in this page the
    // code fails again at once, the browser keeping the failure (2026-12-09:
    // a home screen web app opened without the server said its code would
    // come, and only changed its error reference every half minute once the
    // server was back). The page loads again instead, once the server
    // answers and that takes nothing from the person (reloadAtRest.ts) —
    // fetching the files that failed first (failedAppFiles.ts).
    if (!asset) {
      this.stopWaiting = reloadWhenAtRest({ shown: true, why: "screen-code-failed" });
      return;
    }
    let asking = false;
    const ask = async () => {
      if (asking || this.over) return;
      asking = true;
      const gone = await withLoadDeadline(buildAssetGone(asset.url.pathname), ASK_WAIT_MS).catch(() => null);
      asking = false;
      if (this.over || gone === null) return;
      if (gone) {
        this.stopWaiting();
        this.setState({ handOver: true });
      } else if (!this.props.serverHadIt) {
        this.retry(true);
      } else {
        // Tried again with the file there and failed again: this page keeps
        // the failure (a browser that remembers a module that failed), and a
        // new load mends it, once that takes nothing from the person.
        this.stopWaiting();
        reloadWhenAtRest({ shown: true, why: "screen-code-failed" });
      }
    };
    const first = window.setTimeout(() => void ask(), FIRST_ASK_MS);
    const stopAsking = retryWhenServerMayAnswer(() => void ask());
    this.stopWaiting = () => {
      window.clearTimeout(first);
      stopAsking();
    };
  }

  render() {
    const { failure, handOver, reference, pressed } = this.state;
    if (!failure) return this.props.children;
    if (handOver || !(isScreenLoadFailure(failure) || failedBuildAsset(failure))) throw failure;
    if (this.props.standIn !== undefined) return this.props.standIn;
    const title = i18next.t("errorBoundary:lateTitle");
    const detail = i18next.t("errorBoundary:lateDetail");
    const retry = i18next.t("errorBoundary:retry");
    const { onClose } = this.props;
    if (onClose) {
      return (
        <ConfirmCard message={title} detail={detail} confirmLabel={retry} cancelLabel={i18next.t("common:actions.close")}
          markers={{ dialog: { "data-screen-load-failed": "window" } }} busy={pressed}
          onAnswer={(answer) => { if (answer === null) onClose(); else this.press(); }} />
      );
    }
    return (
      <div role="alert" className={styles.card} data-screen-load-failed="place" contentEditable={false}>
        <div className={styles.title}>{title}</div>
        <div className={styles.detail}>{detail}</div>
        <div className={styles.reference}>{i18next.t("errorBoundary:reference", { reference })}</div>
        <button type="button" className={styles.retry} disabled={pressed} onClick={this.press}>{retry}</button>
      </div>
    );
  }
}
