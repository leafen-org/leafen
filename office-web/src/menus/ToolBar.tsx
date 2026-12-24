// The toolbar over the page written in: the buttons most used, lists that open under
// one, and the text's size written in a box. What doesn't fit the window's width
// waits under More, in a row of its own under it.
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { entered } from "../entered";
import { t } from "../i18n";
import { ToolMark } from "./icons";
import { shownKeys } from "./keys";
import { Lines } from "./Lines";
import { ReadingPill } from "./ReadingPill";
import "./tool-lists.css";
import { linesOf, type Do, type Doing, type Here, type Line, type Lines as Listed, type Page, type Tool } from "./types";
import type { MessageKey } from "../i18n";
import { noted } from "../joined";

export function ToolBar({ tools, end, after, here, page, onDo }: {
  tools: Tool[]; /** What stands at the bar's far end: the mode. */ end?: Tool; /** After it, the button folding the menus. */ after?: ReactNode;
  here: Here; page: Page; onDo: (act: Do) => void;
}) {
  const bar = useRef<HTMLDivElement>(null);
  const strip = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<{ tool: number; lines: Line[]; label: string; start: number; top: number; end: number; quiet: boolean; previewed: boolean; fitted?: true } | null>(null);
  // A list whose lines are drawn as what they name (a document's styles): their looks, as last read, by the tool.
  type Looks = Partial<Record<MessageKey, CSSProperties>>;
  const [looks, setLooks] = useState<Record<number, Looks>>({});
  const moreButton = useRef<HTMLButtonElement>(null);
  const [more, setMore] = useState<{ end: number } | null>(null);
  // The first tool that doesn't fit, or -1 when they all do.
  const [from, setFrom] = useState(-1);
  useLayoutEffect(() => {
    const element = strip.current;
    if (!element) return;
    // The strip is one line high: what wraps to the next doesn't fit.
    const measure = () => {
      const top = element.getBoundingClientRect().top;
      setFrom(Array.from(element.children).findIndex((child) => child.getBoundingClientRect().top - top >= lineHigh));
    };
    measure();
    const seen = new ResizeObserver(measure);
    seen.observe(element);
    return () => seen.disconnect();
  }, [tools]);
  // The row stands under the bar, its end 5px past More's.
  const showMore = () => {
    const button = moreButton.current?.getBoundingClientRect();
    const whole = bar.current?.getBoundingClientRect();
    if (!button || !whole) return;
    setMore({ end: sidesOf(whole).end - sidesOf(button).end - 5 });
  };
  let rest = from;
  while (rest >= 0 && tools[rest] === "line") rest++;
  useEffect(() => {
    if (!open && !more) return;
    const away = (event: PointerEvent) => {
      if (bar.current?.contains(event.target as Node)) return;
      setOpen(null);
      setMore(null);
    };
    window.addEventListener("pointerdown", away, true);
    return () => window.removeEventListener("pointerdown", away, true);
  }, [open, more]);
  // What had the keys before a list took them: the engine's page, which they go back to.
  const before = useRef<HTMLElement | null>(null);
  const close = () => {
    setOpen(null);
    before.current?.focus({ preventScroll: true });
    before.current = null;
  };
  const act = (what: Do) => {
    close();
    onDo(what);
  };
  // Opened by a press, no line is lit till one is pointed at or an arrow pressed; opened by a key, the first line has the keys.
  const opens = (n: number, tool: { lines: Listed; label: Parameters<typeof t>[0]; looks?: (doing: Doing) => Promise<Looks>; fitted?: true }, button: HTMLElement,
    pressed: boolean) => {
    if (open?.tool === n) return close();
    if (!open) before.current = document.activeElement as HTMLElement | null;
    const box = button.getBoundingClientRect();
    setOpen({ tool: n, lines: linesOf(tool.lines, here), label: t(tool.label), ...sidesOf(box), top: box.bottom + 4, quiet: pressed, previewed: Boolean(tool.looks), fitted: tool.fitted });
    // Read as it opens: drawn as last read meanwhile, plain the first time.
    const { looks: read } = tool;
    if (read) {
      onDo(async (doing) => {
        const by = await read(doing).catch(() => null);
        if (by) setLooks((now) => ({ ...now, [n]: by }));
        // The lines too, which what was read may add to: a heading under the deepest used.
        setOpen((now) => (now?.tool === n ? { ...now, lines: linesOf(tool.lines, here) } : now));
      });
    }
  };
  // A press by the pointer (a key's press has none).
  const byPointer = (event: { detail: number }) => event.detail > 0;
  const draw = (tool: Tool, n: number) => {
    if (tool === "line") return <span key={n} className="tool-line" aria-hidden />;
    if ("lock" in tool) return <Fragment key={n}>{tool.lock}</Fragment>;
    if ("told" in tool) return <ReadingPill key={n} label={tool.told} onAsk={tool.ask && ((ask) => () => onDo(ask))(tool.ask)} />;
    if ("number" in tool) {
      return <SizeBox key={n} value={tool.number(here)} label={t(tool.label)} onSet={(value) => onDo(tool.set(value))} onLess={() => onDo(tool.less)} onMore={() => onDo(tool.more)}
        lessKeys={tool.lessKeys} moreKeys={tool.moreKeys} />;
    }
    const title = "keys" in tool && tool.keys ? noted(t(tool.label), shownKeys(tool.keys)) : t(tool.label);
    // What a screen reader says of it: its keys' punctuation in words.
    const name = "keys" in tool && tool.keys ? noted(t(tool.label), shownKeys(tool.keys, true)) : t(tool.label);
    if ("shown" in tool) {
      const shown = tool.shown(here);
      // A list's own word for what the engine calls by another name: a style's ID, a zoom by percent.
      const line = linesOf(tool.lines, here).find((one) => one !== "line" && one.on?.(here, page));
      return (
        <button key={n} type="button" className="tool-list" style={tool.fits ? { minWidth: tool.width } : { width: tool.width }} title={title} aria-label={name}
          aria-haspopup="menu" aria-expanded={open?.tool === n} onClick={(event) => opens(n, tool, event.currentTarget, byPointer(event))}>
          <span>{line && line !== "line" ? line.text ?? t(line.label) : shown}</span>
          <span aria-hidden>▾</span>
        </button>
      );
    }
    if ("word" in tool) {
      const { lines, do: done } = tool;
      return (
        <button key={n} type="button" className="tool tool-word" style={{ minWidth: tool.width }} title={t(tool.label)} aria-label={t(tool.label)}
          aria-haspopup={lines ? "menu" : undefined} aria-expanded={lines ? open?.tool === n : undefined} disabled={tool.off?.(here)}
          onClick={(event) => (lines ? opens(n, { lines, label: tool.label }, event.currentTarget, byPointer(event)) : done && act(done))}>
          {tool.icon && <ToolMark name={tool.icon} size={20} />}{t(tool.word)}
        </button>
      );
    }
    if ("do" in tool && tool.lines) {
      const on = tool.on?.(here);
      const listTitle = t(tool.listLabel ?? tool.label);
      return (
        <span key={n} className="tool-split">
          <button type="button" className="tool" data-icon={tool.icon} title={title} aria-label={name} aria-pressed={tool.on ? Boolean(on) : undefined}
            disabled={tool.off?.(here)} onClick={() => act(tool.do)}>
            <ToolMark name={tool.icon} rightward={here.rightward} />
          </button>
          <button type="button" className="tool tool-caret" title={listTitle} aria-label={listTitle} aria-haspopup="menu" aria-expanded={open?.tool === n}
            disabled={tool.off?.(here) || tool.listOff?.(here)} onClick={(event) => opens(n, { lines: tool.lines!, label: tool.listLabel ?? tool.label }, event.currentTarget, byPointer(event))}>
            <span className="tool-under" aria-hidden>▾</span>
          </button>
        </span>
      );
    }
    if (!("do" in tool)) {
      return (
        <button key={n} type="button" className="tool under" data-icon={tool.icon} title={title} aria-label={name} aria-haspopup="menu"
          aria-expanded={open?.tool === n} disabled={tool.off?.(here)} onClick={(event) => opens(n, tool, event.currentTarget, byPointer(event))}>
          <ToolMark name={tool.icon} rightward={here.rightward} />
          <span className="tool-under" aria-hidden>▾</span>
        </button>
      );
    }
    return (
      <button key={n} type="button" className="tool" data-icon={tool.icon} title={title} aria-label={name}
        aria-pressed={tool.on ? Boolean(tool.on(here)) : undefined} disabled={tool.off?.(here)} onClick={() => act(tool.do)}>
        <ToolMark name={tool.icon} rightward={here.rightward} />
      </button>
    );
  };
  return (
    <div className="tool-bar" role="toolbar" aria-label={t("tool.bar")} ref={bar} onPointerDown={(event) => !(event.target instanceof HTMLInputElement) && event.preventDefault()}>
      <div className="tool-strip" ref={strip}>{tools.map(draw)}</div>
      {from >= 0 && (
        <button ref={moreButton} type="button" className="tool more" title={t("tool.more")} aria-label={t("tool.more")} aria-expanded={Boolean(more)}
          onClick={() => (more ? setMore(null) : showMore(), setOpen(null))}>
          <ToolMark name="more" />
        </button>
      )}
      {more && from >= 0 && (
        <div className="tool-more" role="group" aria-label={t("tool.more")} style={{ insetInlineEnd: more.end }}>
          {tools.slice(rest).map((tool, n) => draw(tool, rest + n))}
        </div>
      )}
      {(end || after) && (
        <span className="tool-end">
          {end && draw(end, tools.length)}
          {end && after && <span className="tool-line" aria-hidden />}
          {after}
        </span>
      )}
      {/* Keyed apart from the tools beside it: the mode at the bar's end is keyed by its place, and a list sharing its key would leave copies of it. */}
      {open && <Lines key={`list-${open.tool}`} lines={open.lines} here={here} page={page} at={open} label={open.label} endChecks dropped quiet={open.quiet} fitted={open.fitted}
        looks={open.previewed ? (looks[open.tool] ?? {}) : undefined} onDo={act} onClose={close} />}
    </div>
  );
}

const lineHigh = 32;

/** The text's size, stepped or written in: the keys go back to the page once it is. */
function SizeBox({ value, label, onSet, onLess, onMore, lessKeys, moreKeys }: {
  value: number | null | undefined; label: string; onSet: (value: number) => void; onLess: () => void; onMore: () => void; lessKeys?: string; moreKeys?: string;
}) {
  const keyed = (label: "format.smaller" | "format.larger", keys: string | undefined, spoken = false) => (keys ? noted(t(label), shownKeys(keys, spoken)) : t(label));
  const [smaller, larger] = [keyed("format.smaller", lessKeys), keyed("format.larger", moreKeys)];
  // What the person is writing in the box; null while it shows the engine's.
  const [written, setWritten] = useState<string | null>(null);
  const before = useRef<HTMLElement | null>(null);
  const done = () => {
    const size = Number(written);
    setWritten(null);
    if (written !== null && size >= 1 && size <= 400) onSet(size);
  };
  return (
    <span className="size-box">
      <button type="button" className="tool" aria-label={keyed("format.smaller", lessKeys, true)} title={smaller} onClick={onLess}>−</button>
      <input inputMode="decimal" aria-label={label} title={label} value={written ?? (value ? String(Math.round(value * 10) / 10) : "")} 
        onFocus={(event) => ((before.current = event.relatedTarget as HTMLElement | null), event.target.select())} onChange={(event) => setWritten(event.target.value)} onBlur={() => setWritten(null)}
        onKeyDown={(event) => {
          if (!entered(event) && event.key !== "Escape") return;
          event.preventDefault();
          if (event.key === "Enter") done();
          before.current?.focus({ preventScroll: true });
        }} />
      <button type="button" className="tool" aria-label={keyed("format.larger", moreKeys, true)} title={larger} onClick={onMore}>+</button>
    </span>
  );
}
