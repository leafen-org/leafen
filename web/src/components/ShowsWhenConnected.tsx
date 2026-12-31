import { useTranslation } from "react-i18next";
import styles from "./ShowsWhenConnected.module.css";

/**
 * Said in the place a picture, a player or a preview keeps while the server is
 * away and this device holds no copy (useWorkspaceFile's `away`): it shows
 * there by itself once connected. It fills the box it stands in, which is
 * positioned, or stands in a box of its own (`boxed`); `small` takes a card's
 * smaller words, and `opens` says so of what shows nothing of itself, as a
 * sound.
 */
export function ShowsWhenConnected({ small = false, opens = false, boxed = false }: { small?: boolean; opens?: boolean; boxed?: boolean }) {
  const { t } = useTranslation("blockItem");
  return <span className={styles.words} data-small={small || undefined} data-boxed={boxed || undefined} data-shows-when-connected="">{t(opens ? "opensWhenConnected" : "showsWhenConnected")}</span>;
}
