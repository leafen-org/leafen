// What the keyboard meets first on a page: a bar out of sight until it has
// the keyboard, that skips the head and the places to the page's own part,
// or shows the keyboard's shortcuts.
import { t } from "../i18n";
import { focusIn, sendList } from "./keys";
import "./skip-links.css";

export function SkipLinks({ onShortcuts }: { onShortcuts: () => void }) {
  const toMain = () => {
    const main = document.querySelector<HTMLElement>(".main");
    if (main?.querySelector("[data-id]")) sendList("items");
    else focusIn(main);
  };
  return (
    <nav className="skip-links" aria-label={t("skip.label")}>
      <button className="text-button" onClick={toMain}>
        {t("skip.main")}
      </button>
      <button className="text-button" onClick={onShortcuts}>
        {t("gear.shortcuts")}
      </button>
    </nav>
  );
}
