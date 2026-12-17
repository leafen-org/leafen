import { useTranslation } from "react-i18next";
import "../../../../shared-web/src/earlyAccess.css";

/**
 * The small grey "샘플" beside a sample app's name — one its catalog's entry
 * marks as made to show how an app is built (`example`) — in the market's
 * list, on its page and in Server admin › Apps. It is the start screen's
 * early-access mark's quiet look, one look for a word beside a name; the
 * server treats a sample as any other app.
 */
export function AppSampleMark() {
  const { t } = useTranslation("serverConsole");
  // A word of its own beside the name rather than a span, which the rows' rules for their lines' spans would restyle.
  return <small className="leafen-early-access-mark" data-app-sample-mark>{t("apps.market.sample")}</small>;
}
