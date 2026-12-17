import { useTranslation } from "react-i18next";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { X } from "@/icons/leafen";
import { closeLandingBand, useDisplayPreferences } from "@/lib/displayPreferences";
import type { Session } from "@/types";
import styles from "./PublishedSiteBanner.module.css";

/**
 * The bar over the workspace's custom landing page: a line saying the people
 * invited see this page first, "페이지 변경하기", which opens 설정 › 일반 with
 * that row lit, and an "×". It shows to those who can change the page — the
 * workspace's owners — as only they reach that row, once someone else is in
 * the workspace. Its "×" puts it away for the person alone, on every device of
 * theirs, until another page is the landing page (closeLandingBand).
 */
export function LandingPageBanner({ session, workspaceId, pageId }: { session: Session; workspaceId: string; pageId: string }) {
  const { t } = useTranslation(["topBar", "workspaceSettingsDialog", "common"]);
  const { landingBandsClosed } = useDisplayPreferences();
  if (landingBandsClosed.some((band) => band.workspaceId === workspaceId && band.pageId === pageId)) return null;
  return (
    <div className={styles.banner} role="status" data-landing-page-banner data-closes="true">
      <span className={styles.message}>{t("landingBanner.text")}</span>
      <button type="button" className={styles.button} data-landing-page-banner-change
        onClick={() => requestSettingsWindow({ section: "general", lit: [t("workspaceSettingsDialog:landingPageField")] })}>
        {t("landingBanner.change")}
      </button>
      <button type="button" className={styles.close} aria-label={t("common:actions.close")} data-landing-page-banner-close
        onClick={() => closeLandingBand(session, { workspaceId, pageId })}>
        <X size="small" aria-hidden="true" />
      </button>
    </div>
  );
}
