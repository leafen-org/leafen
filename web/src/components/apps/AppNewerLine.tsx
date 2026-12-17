import { newVersionWords } from "../../../../shared-web/src/newVersionWords";
import styles from "./AppNewerLine.module.css";

/**
 * The line over an app's frame saying a new version of the app was installed
 * while it stood open, in the words every screen of Leafen's says it in
 * (shared-web newVersionWords.ts), with Refresh, which opens the new version
 * (`onRefresh`). The frame is never opened anew by itself, as the person may
 * be writing in it.
 */
export function AppNewerLine({ language, onRefresh }: { language: string; onRefresh: () => void }) {
  const words = newVersionWords(language);
  return (
    <p className={styles.line} role="status" data-app-newer>
      {words.ready}{" "}
      <button type="button" className={styles.reload} onClick={onRefresh}>{words.reload}</button>
    </p>
  );
}
