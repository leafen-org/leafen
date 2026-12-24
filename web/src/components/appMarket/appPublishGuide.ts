import { useTranslation } from "react-i18next";
import { useCopyNotice } from "@/lib/copyNotice";
import { leafenDocsUrl } from "@/lib/legalLinks";
import type { MarketApp } from "./appMarketModel";

/** Where the app platform's guide says how an app joins Leafen's list of apps. */
export const LISTING_GUIDE = leafenDocsUrl("platform-apps.md#listing-your-app");

/**
 * "다른 리펜에서도 쓰게 공개하기", on the page of an app made here — one on
 * the app platform no catalog lists, installed from its package's file, as
 * an app an agent made for this server is (MarketApp.madeHere): an app made
 * for one server stays its own, and this is the way on for one its people
 * want others to use too. The page (AppMarketDetail) says what Leafen's list
 * of apps takes and links the guide; this copies the words that have an AI
 * agent get the app ready for the list as the guide says, made at the press
 * from words already here, so the copy starts within it.
 */
export function usePublishCopy(app: MarketApp) {
  const { t } = useTranslation("agentPrompt");
  const copyNotice = useCopyNotice();
  return () => void copyNotice(t("publishApp", {
    name: app.name, slug: app.entry.slug, version: app.version ?? "", guide: LISTING_GUIDE, copied: true, interpolation: { escapeValue: false },
  }));
}
