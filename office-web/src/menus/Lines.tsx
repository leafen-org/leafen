// The lines of an open menu and those under them: one menu's look and its
// keys — arrows between lines, into and out of one under another, Escape,
// and the first letter of a line.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { CheckIcon } from "@leafen/shared-web/icons";
import { aheadKey, backKey, sidesOf } from "@leafen/shared-web/readingSides";
import { t, type MessageKey } from "../i18n";
import { Colours } from "./Colours";
import { DrawnTiles } from "./DrawnTiles";
import { ToolMark } from "./icons";
import { shownKeys } from "./keys";
import { SizeGrid } from "./SizeGrid";
import { linesOf, type Do, type Here, type Line, type Page } from "./types";

export function Lines({ lines, here, page, at, label, pictures, looks, quiet, still, endChecks, dropped, fitted, onDo, onClose, onOut }: {
  lines: Line[];
  here: Here;
  page: Page;
  /**
   * Where it opens: under a button, or beside the line it belongs to, each side measured from where the screen starts to
   * read (readingSides.ts). Under a button which ends at `end`, one with no room past the button's start ends there, as the
   * mode list at the bar's end does.
   */
  at: { start: number; top: number; beside?: number; end?: number };
  label: string;
  /** The pictures beside the lines, by their labels. */
  pictures?: Partial<Record<MessageKey, ReactNode>>;
  /**
   * Each line's words drawn as what it names, by its label, as the list of styles draws each in the style: the lines
   * then higher (a style's look 32 high at most), a rule under each.
   */
  looks?: Partial<Record<MessageKey, CSSProperties>>;
  /** Opened by the pointer where it stands: no line is lit until it is pointed at or an arrow pressed. */
  quiet?: boolean;
  /** Where the pointer stood as this opened under it: the line it finds itself on opens nothing until it is pressed or pointed at anew. */
  still?: { x: number; y: number };
  /**
   * A toolbar's list: a line with a mark of its own (a mode's) is ticked at its end when it is on, as in the list of
   * modes; in a menu such a line shows its mark alone, as in View › Mode.
   */
  endChecks?: boolean;
  /**
   * Opened under a button — a menu of the bar, a toolbar's list —: it stays under it, as long as the window has
   * room and scrolled within, never over the bar it came from.
   */
  dropped?: true;
  /** A list as wide as its words, as the zoom's: opened beside a line (its `fitted`) or under a button of the toolbar. */
  fitted?: true;
  onDo: (act: Do) => void;
  onClose: () => void;
  /** Goes back to the line this opened beside. */
  onOut?: () => void;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<{ line: number; start: number; top: number; beside: number } | null>(null);
  const [place, setPlace] = useState<{ insetInlineStart: number; top: number; maxHeight?: number }>({ insetInlineStart: at.start, top: at.top });
  // Kept in the window: one dropped under a button as long as the window
  // leaves room under it (22 above its foot), one at the pointer above it and
  // one beside a line higher where they would reach under its foot. One beside
  // a line opens past its end where the window has room, else before its menu
  // where that has room, else against the window's far edge, over the end of
  // its menu and not over the line's words. Placed again as its lines come, a
  // list's figures after it opens.
  useLayoutEffect(() => {
    const { offsetWidth: width = 0, offsetHeight: height = 0 } = box.current ?? {};
    const room = window.innerWidth;
    const start = at.beside === undefined
      ? (at.start + width <= room - 8 ? at.start : at.end !== undefined && at.end - width >= 8 ? at.end - width : room - width - 8)
      : at.start + width <= room ? at.start : at.beside - width >= 8 ? at.beside - width : room - width;
    // One opened at the pointer ends at it where it has no room under it.
    const flipped = at.beside === undefined && at.top + height > window.innerHeight - 8 ? at.top - height : at.top;
    setPlace(dropped
      ? { insetInlineStart: Math.max(8, start), top: at.top, maxHeight: Math.max(120, window.innerHeight - at.top - 22) }
      : { insetInlineStart: Math.max(8, start), top: Math.max(8, Math.min(flipped, window.innerHeight - height - 8)) });
  }, [at.start, at.top, at.beside, at.end, dropped, lines.length]);
  useEffect(() => (quiet ? box.current?.focus({ preventScroll: true }) : focusOn(box.current, 0)), [quiet]);
  const opens = (line: number, button: HTMLElement) => {
    const box = button.getBoundingClientRect(), { start, end } = sidesOf(box);
    setOpen({ line, start: end, top: box.top - 8, beside: start });
  };
  const key = (event: KeyboardEvent) => {
    const all = buttons(box.current);
    const on = all.indexOf(document.activeElement as HTMLButtonElement);
    const to = { ArrowDown: on + 1, ArrowUp: on < 0 ? -1 : on - 1, Home: 0, End: all.length - 1 }[event.key];
    if (to !== undefined) all[(to + all.length) % all.length]?.focus();
    else if (event.key === aheadKey() && all[on]?.ariaHasPopup) all[on].click();
    else if (event.key === backKey() && onOut) onOut();
    else if (event.key === "Escape") onClose();
    else if (event.key.length === 1 && !event.metaKey && !event.ctrlKey) all.find((one, n) => n > on && one.textContent?.trim().toLowerCase().startsWith(event.key.toLowerCase()))?.focus();
    else return;
    event.preventDefault();
    event.stopPropagation();
  };
  const under = open && lines[open.line];
  return (
    <>
      <div className={`menu-lines${pictures ? " pictured" : ""}${looks ? " previewed" : ""}${at.beside === undefined ? "" : " beside"}${fitted ? " fitted" : ""}`} role="menu" aria-label={label}
        ref={box} tabIndex={quiet ? -1 : undefined} style={place} onKeyDown={key} onPointerDown={(event) => event.preventDefault()}>
        {lines.map((line, n) => {
          if (line === "line") return <div key={n} className="menu-line" role="separator" />;
          if (line.grid) return <SizeGrid key={n} onPick={(rows, columns) => onDo(line.grid!(rows, columns))} />;
          if (line.colour) {
            const { none, noneLast, current, theme, gradient, pick } = line.colour;
            return <Colours key={n} none={none} noneLast={noneLast} current={current?.(here)} theme={theme}
              gradient={gradient && ((chosen) => onDo(gradient(chosen)))} onPick={(colour) => onDo(pick(colour))} />;
          }
          if (line.icons) {
            return (
              <div key={n} className="icon-row">
                {line.icons.map((one) => (
                  <button key={one.icon} type="button" role="menuitemradio" aria-checked={Boolean(one.on?.(here))} aria-label={t(one.label)} title={t(one.label)} onClick={() => onDo(one.do)}>
                    <ToolMark name={one.icon} />
                  </button>
                ))}
              </div>
            );
          }
          if (line.tiles) {
            return (
              <div key={n} className="list-tiles">
                {line.tiles.map((tile) => (
                  <button key={tile.label} type="button" role="menuitem" aria-label={t(tile.label)} title={t(tile.label)} onClick={() => onDo(tile.do)}>
                    {[0, 1, 1, 2, 0].map((level, row) => (
                      <span key={row} className={`tile-line level-${level}`}><span className="tile-mark">{tile.marks[row]}</span><span className="tile-rule" /></span>
                    ))}
                  </button>
                ))}
              </div>
            );
          }
          if (line.drawn) return <DrawnTiles key={n} columns={line.drawn.columns} tiles={line.drawn.tiles} here={here} onDo={onDo} />;
          if (line.symbols) {
            return (
              <div key={n} className="symbol-grid">
                {line.symbols.chars.map(([shown, value]) => (
                  <button key={value} type="button" title={shown} onClick={() => onDo(line.symbols!.pick(value))}>{shown}</button>
                ))}
              </div>
            );
          }
          if (line.heading) return <div key={n} className="menu-heading" role="presentation" style={line.look}>{line.textAt?.(here, page) ?? line.text ?? t(line.label)}</div>;
          const on = line.on?.(here, page);
          return (
            <button key={n} type="button" role={line.on ? "menuitemcheckbox" : "menuitem"} aria-checked={line.on ? Boolean(on) : undefined} disabled={line.off?.(here, page)}
              className={line.lit?.(here) ? "lit" : undefined}
              aria-haspopup={line.sub ? "menu" : undefined} aria-expanded={line.sub ? open?.line === n : undefined}
              onPointerEnter={(event) => {
                if (event.clientX === still?.x && event.clientY === still.y) return;
                if (line.sub && !line.off?.(here, page)) opens(n, event.currentTarget);
                else setOpen(null);
              }}
              onClick={(event) => (line.do ? onDo(line.do) : line.sub && opens(n, event.currentTarget))}>
              <span className={`menu-check${line.mark ? " marked" : ""}`}>{line.mark ? <ToolMark name={line.mark} size={18} /> : on ? <CheckIcon size={16} /> : pictures?.[line.label]}</span>
              <span className="menu-label" style={looks?.[line.label] ?? line.look}>
                {boldIn(line.textAt?.(here, page) ?? line.text ?? t(line.label), line.strong?.(here))}
                {line.note && <span className="menu-note">{t(line.note)}</span>}
              </span>
              {(line.keys || line.hint) && <span className="menu-keys">{line.keys ? shownKeys(line.keys) : line.hint}</span>}
              {line.sub && <span className="menu-under" aria-hidden>▸</span>}
              {line.mark && on && (endChecks || line.endCheck) && <span className="menu-end-check" aria-hidden><CheckIcon size={18} /></span>}
            </button>
          );
        })}
      </div>
      {open && under && under !== "line" && under.sub && (
        <Lines key={open.line} lines={linesOf(under.sub, here)} here={here} page={page} at={open} label={under.textAt?.(here, page) ?? under.text ?? t(under.label)} pictures={pictures}
          endChecks={endChecks} fitted={under.fitted}
          onDo={onDo} onClose={onClose}
          onOut={() => (setOpen(null), focusOn(box.current, buttons(box.current).findIndex((one) => one.ariaExpanded === "true")))} />
      )}
    </>
  );
}

/** A line's words with the part set in bold, where they hold it. */
function boldIn(words: string, strong: string | undefined): ReactNode {
  const at = strong ? words.indexOf(strong) : -1;
  if (!strong || at < 0) return words;
  return <>{words.slice(0, at)}<strong className="menu-strong">{strong}</strong>{words.slice(at + strong.length)}</>;
}

const buttons = (box: HTMLElement | null) => [...(box?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") ?? [])];
const focusOn = (box: HTMLElement | null, n: number) => buttons(box)[Math.max(0, n)]?.focus({ preventScroll: true });
