import { useTranslation } from "react-i18next";
import { newVersionWords } from "../../../../shared-web/src/newVersionWords";
import styles from "./AppNewerLine.module.css";

/**
 * The line over a page plugin's frame saying a new version of it was
 * installed while it stood open — or an earlier one put back —, with Refresh,
 * as every screen of Leafen's names it (shared-web newVersionWords.ts), which
 * opens that version (`onRefresh`). The frame is never opened anew by itself,
 * as the person may be writing in it; what they wrote there goes with it, and
 * the line says so while there is any (`loses`).
 */
export function AppNewerLine({ version, loses, language, onRefresh }: {
  version: "newer" | "earlier"; loses: boolean; language: string; onRefresh: () => void;
}) {
  const { t } = useTranslation("common");
  const words = newVersionWords(language);
  return (
    <p className={styles.line} role="status" data-app-newer>
      {t(version === "earlier" ? "appPlace.versionChanged" : "appPlace.versionReady")}{" "}
      {loses ? <span data-app-newer-loses>{t("appPlace.versionLoses")}{" "}</span> : null}
      <button type="button" className={styles.reload} onClick={onRefresh}>{words.reload}</button>
    </p>
  );
}
