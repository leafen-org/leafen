// What a preview shows while it reads what it draws.
import { t } from "../i18n";

/** The original's blue spinner, in the middle of the window whatever the kind, after a moment; its words are for a screen reader. */
export function Waiting() {
  return (
    <div className="pv-wait" role="status" aria-label={t("app.loading")}>
      <span className="dialog-wait" />
    </div>
  );
}
