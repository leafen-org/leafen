// The original's sidebar beside a Word file's version read (VersionHistory.tsx):
// its fold button, its heading and the document's tabs — the one a Word file
// has, chosen; the original lists no outline there —, or folded, the round
// button that unfolds it. It has the look of the outline beside a document
// read (OutlinePane.tsx), stands down the left of the version and goes
// sideways with it (--outline-x); the page stands clear of it (pagePlace.ts).
import { ArrowLeftIcon, BulletListIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import "./outline-pane.css";
import "./version-tabs.css";

export function VersionTabs({ shown, onToggle }: { shown: boolean; onToggle: () => void }) {
  if (!shown) {
    return (
      <button type="button" className="doc-outline-open" title={t("versions.showTabs")} aria-label={t("versions.showTabs")} onClick={onToggle}>
        <BulletListIcon size={20} />
      </button>
    );
  }
  return (
    <aside className="doc-outline version-tabs" aria-label={t("versions.tabs")}>
      <button type="button" className="round doc-outline-close" title={t("versions.hideTabs")} aria-label={t("versions.hideTabs")} onClick={onToggle}>
        <ArrowLeftIcon size={24} />
      </button>
      <h2>{t("versions.tabs")}</h2>
      <div className="version-tab" aria-current="true">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
          <path d="M5 4h14v16H5zM8.5 9h7M8.5 12.5h7M8.5 16h4" />
        </svg>
        {t("versions.tab")}
      </div>
    </aside>
  );
}
