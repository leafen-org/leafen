import { useTranslation } from "react-i18next";
import { PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import band from "../product/OpenInAppBand.module.css";

const reopenedKey = "leafen:home-screen-sheet-reopened";

/**
 * The first step of "홈 화면에 추가" in a Safari tab that came to an app's
 * screen from a page of Leafen's: Safari keeps the manifest a document named
 * first, Leafen's, so the tab would add Leafen. It opens the app's address
 * anew, where the app's manifest is the document's first, and the sheet
 * comes back with the steps that follow (homeScreenSheetReopened).
 */
export function AppHomeScreenReopen({ name }: { name: string }) {
  const { t } = useTranslation("app");
  return (
    <>
      <p className={band.steps} data-app-home-screen-reopen>{t("openInApp.homeScreenAppReopen", { name })}</p>
      <PhoneSheetGroup>
        <PhoneSheetRow label={t("openInApp.reopenApp")} more={false} data={{ "data-app-home-screen-reopen-press": "" }} onPress={() => {
          try {
            window.sessionStorage.setItem(reopenedKey, "1");
          } catch {
            // The sheet stays closed after it opens anew; its band opens it again.
          }
          window.location.reload();
        }} />
      </PhoneSheetGroup>
    </>
  );
}

// Read once as the page loads: the band may be drawn more than once while
// the page starts (its shell, then the app's), and each drawing in those
// first moments opens the sheet again.
const reopenedAt = (() => {
  try {
    const reopened = window.sessionStorage.getItem(reopenedKey) === "1";
    window.sessionStorage.removeItem(reopenedKey);
    return reopened ? Date.now() : 0;
  } catch {
    return 0;
  }
})();

/** Whether the sheet opens by itself: its tab was just opened anew at the app's address from it. */
export function homeScreenSheetReopened(): boolean {
  return reopenedAt > 0 && Date.now() - reopenedAt < 30_000;
}
