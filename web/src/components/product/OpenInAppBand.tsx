import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { X } from "@/icons/leafen";
import { iosSafari, openInAppLink, phoneBrowser, safariShareInMenu } from "@/lib/openInApp";
import type { Session } from "@/types";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { AppHomeScreenReopen, homeScreenSheetReopened } from "@/components/apps/AppHomeScreenReopen";
import { useAppHomeScreenTarget } from "@/components/apps/useAppHomeScreenManifest";
import styles from "../admin/BackupFailureNotice.module.css";
import { BandControls, BandWords } from "../admin/BandWords";
import band from "./OpenInAppBand.module.css";

const dismissedKey = "leafen:open-in-app-dismissed";
// Where a sentence holds the one-time code: the code goes in there as one piece.
const CODE_MARK = "\u0000";

function codeSteps(sentence: string, code: string) {
  const [before, ...after] = sentence.split(CODE_MARK);
  if (after.length === 0) return sentence;
  return <>{before}<span className={band.inlineCode}>{code}</span>{after.join(code)}</>;
}

function dismissed(): boolean {
  try {
    return window.localStorage.getItem(dismissedKey) === "1";
  } catch {
    return false;
  }
}

/**
 * A phone's browser offers the Leafen app: a thin band opening this page in
 * the app,
 * which signs in through this browser where it isn't signed in. An iPhone's
 * Safari adds "add to Home Screen", whose sheet says a home-screen Leafen
 * gets notifications and how to add it, with a one-time code to sign in
 * there, as its storage is its own (the steps under the code point at it rather
 * than repeat it). Closed, it doesn't come back in this
 * browser; a home-screen Leafen and the app never show it.
 */
export function useOpenInAppBand(session: Session) {
  const { t } = useTranslation("app");
  const [shown, setShown] = useState(() => phoneBrowser() && !dismissed());
  const [code, setCode] = useState("");
  const [sheet, setSheet] = useState(homeScreenSheetReopened);
  // On an app's screen the sheet adds that app (useAppHomeScreenManifest).
  const app = useAppHomeScreenTarget();
  if (!shown) return null;
  function dismiss() {
    try {
      window.localStorage.setItem(dismissedKey, "1");
    } catch {
      // Shown again next time.
    }
    setShown(false);
  }
  const homeScreen = iosSafari();
  return (
    <div className={styles.suggestion} role="status" data-open-in-app-band>
      {homeScreen ? null : <BandWords text={t("openInApp.lead")} />}
      <BandControls>
        <a className={styles.suggestionAction} href={openInAppLink(window.location.href, true)} data-open-in-app>{t("openInApp.open")}</a>
        {homeScreen ? (
          <button type="button" className={styles.suggestionAction} onClick={() => setSheet(true)} data-open-in-app-home>
            {t("openInApp.addToHome")}
          </button>
        ) : null}
        <button type="button" className={`${styles.dismiss} ${homeScreen ? band.end : ""}`} onClick={dismiss}
          aria-label={t("openInApp.dismiss")} title={t("openInApp.dismiss")}>
          <X size="regular" aria-hidden="true" />
        </button>
      </BandControls>
      {sheet ? (
        <PhoneSheet title={t("openInApp.addToHome")} onClose={() => setSheet(false)} data={{ "data-open-in-app-sheet": "" }}>
          {app?.reopen ? <AppHomeScreenReopen name={app.name} /> : null}
          <p className={band.steps}>{t(app ? (safariShareInMenu() ? "openInApp.homeScreenApp" : "openInApp.homeScreenAppShareButton")
            : safariShareInMenu() ? "openInApp.homeScreen" : "openInApp.homeScreenShareButton", { name: app?.name })}</p>
          {code ? <p className={band.code} data-open-in-app-code-shown>{code}</p> : null}
          {/* The steps point at the code above; a language that still repeats it gets it whole on one line,
              its own hyphens kept, so it never splits at a line's end and copies as it is typed. */}
          {code ? <p className={band.steps}>{codeSteps(t(app ? "openInApp.homeScreenAppCode" : "openInApp.homeScreenCode", { code: CODE_MARK, name: app?.name }), code)}</p> : (
            <PhoneSheetGroup>
              <PhoneSheetRow label={t("openInApp.showCode")} more={false} data={{ "data-open-in-app-code": "" }}
                onPress={() => void api.createDeviceCode(session).then((made) => setCode(made.code), () => undefined)} />
            </PhoneSheetGroup>
          )}
        </PhoneSheet>
      ) : null}
    </div>
  );
}
