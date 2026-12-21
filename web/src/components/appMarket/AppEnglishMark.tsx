import { useTranslation } from "react-i18next";
import "../../../../shared-web/src/earlyAccess.css";
import { drawnInEnglish, type LanguageFacts } from "./appMarketLanguages";
import languages from "./AppMarketLanguages.module.css";

/**
 * The small grey "영어로 표시" of an app drawn in English — one that doesn't
 * speak the screen's language and does English (appMarketLanguages.ts) — in
 * the quiet look of a sample's mark (AppSampleMark): leading the line under
 * its name in the market's list, after a sample's mark (`beforeLine`), beside
 * its name on its page; nothing for any other app.
 */
export function AppEnglishMark({ app, beforeLine = false }: { app: LanguageFacts; beforeLine?: boolean }) {
  const { t, i18n } = useTranslation("serverConsole");
  if (!drawnInEnglish(app, i18n.language)) return null;
  return (
    <small className={`leafen-early-access-mark ${beforeLine ? languages.lineMark : ""}`} data-app-english-mark>
      {t("apps.market.inEnglish")}
    </small>
  );
}
