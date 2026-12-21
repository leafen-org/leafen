import type { ReactNode } from "react";
import css from "./StartFound.module.css";

/** A line of what the search found: a place, or the way on to the app store. */
export type FoundRow = { key: string; label: string; icon: ReactNode; run(): void; apart?: boolean };

/**
 * What the start screen's search found, over the field it was typed in: the
 * places whose names hold the words, the first lit, each line opening what it
 * is by a press, or by Enter while it is lit (StartScreen.tsx); and where
 * nothing matches, the words that say so. The field keeps the focus and says
 * which line is lit (`lit`, by the line's id: `${id}-${index}`).
 */
export function StartFound({ id, label, rows, lit, none, onLight }: {
  id: string;
  label: string;
  rows: readonly FoundRow[];
  /** The line lit, by its place among them; -1 for none. */
  lit: number;
  /** What is said where nothing matches, "" where something does. */
  none: string;
  onLight(index: number): void;
}) {
  return (
    <div className={css.found} data-start-found="">
      {rows.length ? (
        <div id={id} className={css.list} role="listbox" aria-label={label}>
          {rows.map((row, index) => (
            <div key={row.key} id={`${id}-${index}`} className={css.row} role="option" aria-selected={index === lit} data-apart={row.apart ? "" : undefined}
              onPointerMove={() => { if (index !== lit) onLight(index); }} onClick={row.run} data-start-found-row={row.key}>
              <span className={css.picture} aria-hidden="true">{row.icon}</span>
              <span className={css.words}>{row.label}</span>
            </div>
          ))}
        </div>
      ) : null}
      {none ? <p className={css.none} role="status" data-start-none="">{none}</p> : null}
    </div>
  );
}
