// A document's outline beside it, as the original's sidebar, for a document
// read (ReadingDoc.tsx) and one edited (menus/useEditorOutline.tsx) alike:
// its fold button, its heading and its headings on a guide line — each
// going to its heading, the one at hand marked —, or folded, a round button
// that unfolds it. Word files have no document tabs (the original's 'Tab 1'),
// so it is the original's outline without them.
import type { CSSProperties } from "react";
import { ArrowLeftIcon, BulletListIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import "./outline-pane.css";

/** A heading listed: its level from 0 and its words. */
export type OutlineHeading = { level: number; words: string };

/**
 * The room the outline takes beside the page, as the original's: open, its
 * width; folded, the column its round button stands in. The original keeps
 * the page clear of either, at any width of the window, and lets the window
 * scroll sideways to the rest of a page it cuts.
 */
export const outlineWidth = 280;
export const foldedWidth = 73;

export function OutlinePane({ shown, headings, current, onGo, onToggle, editor = false, style }: {
  shown: boolean;
  headings: OutlineHeading[];
  /** The heading at hand, marked; -1 for none. */
  current: number;
  onGo: (index: number) => void;
  onToggle: () => void;
  /** An editor's, over the engine's ground (outline-pane.css). */
  editor?: boolean;
  /** Where it stands beside an editor's rulers: --outline-x and --outline-y. */
  style?: CSSProperties;
}) {
  if (!shown) {
    return (
      <button type="button" className={`doc-outline-open${editor ? " in-editor" : ""}`} style={style} title={t("reading.showOutline")} aria-label={t("reading.showOutline")}
        onClick={onToggle}>
        <BulletListIcon size={20} />
      </button>
    );
  }
  return (
    <aside className={`doc-outline${editor ? " in-editor" : ""}`} style={style} aria-label={t("reading.outline")}>
      <button type="button" className="round doc-outline-close" title={t("reading.hideOutline")} aria-label={t("reading.hideOutline")} onClick={onToggle}>
        <ArrowLeftIcon size={24} />
      </button>
      <h2>{t("reading.outline")}</h2>
      {headings.length ? (
        <ol>
          {headings.map(({ level, words }, index) => (
            <li key={index} aria-current={index === current ? "true" : undefined}>
              <button type="button" style={{ paddingInlineStart: 21 + 12 * Math.min(level, 8) }} title={words} onClick={() => onGo(index)}>{words}</button>
            </li>
          ))}
        </ol>
      ) : <p className="doc-outline-none">{t("reading.noHeadings")}</p>}
    </aside>
  );
}
