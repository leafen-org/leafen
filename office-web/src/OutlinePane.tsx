// The sidebar beside a document, for a document read (ReadingDoc.tsx), one
// edited (menus/useEditorOutline.tsx) and a version read (VersionHistory.tsx)
// alike: its fold button, its heading and the document's tabs — the one a Word
// file has, chosen —, under it the document's headings on a guide line, each
// going to its heading, the one at hand marked; or folded, a round button that
// unfolds it. A version's has no headings. There is no button for another tab:
// a Word file has one.
import type { CSSProperties } from "react";
import { ArrowLeftIcon, BulletListIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import "./outline-pane.css";

/** A heading listed: its level from 0 and its words. */
export type OutlineHeading = { level: number; words: string };

/**
 * The room the sidebar takes beside the page: open, its width; folded, the column its round button
 * stands in. The page is kept clear of either, at any width of the window, and the window scrolls
 * sideways to the rest of a page it cuts.
 */
export const outlineWidth = 280;
export const foldedWidth = 73;

export function OutlinePane({ shown, headings, current = -1, onGo, onRemove, onToggle, editor = false, style }: {
  shown: boolean;
  /** The document's headings; none where they aren't listed, a version's. */
  headings?: OutlineHeading[];
  /** The heading at hand, marked; -1 for none. */
  current?: number;
  onGo?: (index: number) => void;
  /** Takes a heading out of the outline, its words left as they are; none for one who doesn't edit. */
  onRemove?: (index: number) => void;
  onToggle: () => void;
  /** An editor's, over the engine's ground (outline-pane.css). */
  editor?: boolean;
  /** Where it stands beside an editor's rulers: --outline-x and --outline-y. */
  style?: CSSProperties;
}) {
  if (!shown) {
    return (
      <button type="button" className={`doc-outline-open${editor ? " in-editor" : ""}`} style={style} title={t("versions.showTabs")} aria-label={t("versions.showTabs")}
        onClick={onToggle}>
        <BulletListIcon size={20} />
      </button>
    );
  }
  return (
    <aside className={`doc-outline${editor ? " in-editor" : ""}`} style={style} aria-label={t("versions.tabs")}>
      <button type="button" dir="ltr" className="round doc-outline-close" title={t("versions.hideTabs")} aria-label={t("versions.hideTabs")} onClick={onToggle}>
        <ArrowLeftIcon size={24} />
      </button>
      <h2>{t("versions.tabs")}</h2>
      <div className="doc-tab" aria-current="true">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
          <path d="M5 4h14v16H5zM8.5 9h7M8.5 12.5h7M8.5 16h4" />
        </svg>
        {t("versions.tab")}
      </div>
      {headings && (headings.length ? (
        <ol aria-label={t("reading.outline")}>
          {headings.map(({ level, words }, index) => (
            <li key={index} aria-current={index === current ? "true" : undefined}>
              <button type="button" data-own-words style={{ paddingInlineStart: 21 + 12 * Math.min(level, 8) }} title={words} onClick={() => onGo?.(index)}>{words}</button>
              {onRemove && <button type="button" className="doc-outline-remove" title={t("outline.remove")} aria-label={t("outline.remove")} onClick={() => onRemove(index)}><CloseIcon size={16} /></button>}
            </li>
          ))}
        </ol>
      ) : <p className="doc-outline-none">{t("reading.noHeadings")}</p>)}
    </aside>
  );
}
