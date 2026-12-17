// The toolbar over the page written in, as the original's: the buttons most
// used, lists that open under one, and the text's size written in a box.
// What doesn't fit the window's width waits under More, in a row of its own under it.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { entered } from "../entered";
import { t } from "../i18n";
import { ToolMark } from "./icons";
import { shownKeys } from "./keys";
import { Lines } from "./Lines";
import { ReadingPill } from "./ReadingPill";
import { linesOf, type Do, type Here, type Line, type Lines as Listed, type Page, type Tool } from "./types";

export function ToolBar({ tools, end, after, moreKept, here, page, onDo }: {
  tools: Tool[]; /** What stands at the bar's far end: the mode. */ end?: Tool; /** After it, the button folding the menus. */ after?: ReactNode;
  /** More stays after the tools, a rule before it, greyed while all fit, as a document's does; else it is there only while some don't. */ moreKept?: boolean;
  here: Here; page: Page; onDo: (act: Do) => void;
}) {
  const bar = useRef<HTMLDivElement>(null);
  const strip = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<{ tool: number; lines: Line[]; label: string; left: number; top: number } | null>(null);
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
  // As the original's, the row stands under the bar, its end 5px past More's.
  const showMore = () => {
    const button = moreButton.current?.getBoundingClientRect();
    const whole = bar.current?.getBoundingClientRect();
    if (!button || !whole) return;
    setMore({ end: (document.documentElement.dir === "rtl" ? button.left - whole.left : whole.right - button.right) - 5 });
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
  const opens = (n: number, tool: { lines: Listed; label: Parameters<typeof t>[0] }, button: HTMLElement) => {
    if (open?.tool === n) return close();
    if (!open) before.current = document.activeElement as HTMLElement | null;
    const { left, bottom } = button.getBoundingClientRect();
    setOpen({ tool: n, lines: linesOf(tool.lines, here), label: t(tool.label), left, top: bottom + 4 });
  };
  const draw = (tool: Tool, n: number) => {
    if (tool === "line") return <span key={n} className="tool-line" aria-hidden />;
    if ("told" in tool) return <ReadingPill key={n} label={tool.told} onAsk={tool.ask && ((ask) => () => onDo(ask))(tool.ask)} />;
    if ("number" in tool) {
      return <SizeBox key={n} value={tool.number(here)} label={t(tool.label)} onSet={(value) => onDo(tool.set(value))} onLess={() => onDo(tool.less)} onMore={() => onDo(tool.more)}
        lessKeys={tool.lessKeys} moreKeys={tool.moreKeys} />;
    }
    const title = `${t(tool.label)}${"keys" in tool && tool.keys ? ` (${shownKeys(tool.keys)})` : ""}`;
    if ("shown" in tool) {
      const shown = tool.shown(here);
      // A list's own word for what the engine calls by another name: a style's ID, a zoom by percent.
      const line = linesOf(tool.lines, here).find((one) => one !== "line" && one.on?.(here, page));
      return (
        <button key={n} type="button" className="tool-list" style={{ width: tool.width }} title={title} aria-label={title}
          aria-haspopup="menu" aria-expanded={open?.tool === n} onClick={(event) => opens(n, tool, event.currentTarget)}>
          <span>{line && line !== "line" ? line.text ?? t(line.label) : shown}</span>
          <span aria-hidden>▾</span>
        </button>
      );
    }
    if ("word" in tool) {
      const { lines, do: done } = tool;
      return (
        <button key={n} type="button" className="tool tool-word" style={{ width: tool.width }} title={t(tool.label)} aria-label={t(tool.label)}
          aria-haspopup={lines ? "menu" : undefined} aria-expanded={lines ? open?.tool === n : undefined} disabled={tool.off?.(here)}
          onClick={(event) => (lines ? opens(n, { lines, label: tool.label }, event.currentTarget) : done && act(done))}>
          {tool.icon && <ToolMark name={tool.icon} size={20} />}{t(tool.word)}
        </button>
      );
    }
    if ("do" in tool && tool.lines) {
      const on = tool.on?.(here);
      const listTitle = t(tool.listLabel ?? tool.label);
      return (
        <span key={n} className="tool-split">
          <button type="button" className="tool" data-icon={tool.icon} title={title} aria-label={title} aria-pressed={tool.on ? Boolean(on) : undefined}
            disabled={tool.off?.(here)} onClick={() => act(tool.do)}>
            <ToolMark name={tool.icon} />
          </button>
          <button type="button" className="tool tool-caret" title={listTitle} aria-label={listTitle} aria-haspopup="menu" aria-expanded={open?.tool === n}
            disabled={tool.off?.(here) || tool.listOff?.(here)} onClick={(event) => opens(n, { lines: tool.lines!, label: tool.listLabel ?? tool.label }, event.currentTarget)}>
            <span className="tool-under" aria-hidden>▾</span>
          </button>
        </span>
      );
    }
    if (!("do" in tool)) {
      return (
        <button key={n} type="button" className="tool under" data-icon={tool.icon} title={title} aria-label={title} aria-haspopup="menu"
          aria-expanded={open?.tool === n} disabled={tool.off?.(here)} onClick={(event) => opens(n, tool, event.currentTarget)}>
          <ToolMark name={tool.icon} />
          <span className="tool-under" aria-hidden>▾</span>
        </button>
      );
    }
    return (
      <button key={n} type="button" className="tool" data-icon={tool.icon} title={title} aria-label={title}
        aria-pressed={tool.on ? Boolean(tool.on(here)) : undefined} disabled={tool.off?.(here)} onClick={() => act(tool.do)}>
        <ToolMark name={tool.icon} />
      </button>
    );
  };
  return (
    <div className="tool-bar" role="toolbar" aria-label={t("tool.bar")} ref={bar} onPointerDown={(event) => !(event.target instanceof HTMLInputElement) && event.preventDefault()}>
      <div className="tool-strip" ref={strip}>{tools.map(draw)}</div>
      {moreKept && <span className="tool-line" aria-hidden />}
      {(from >= 0 || moreKept) && (
        <button ref={moreButton} type="button" className="tool more" title={t("tool.more")} aria-label={t("tool.more")} aria-expanded={Boolean(more)}
          disabled={from < 0} onClick={() => (more ? setMore(null) : showMore(), setOpen(null))}>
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
      {open && <Lines key={`list-${open.tool}`} lines={open.lines} here={here} page={page} at={open} label={open.label} endChecks dropped onDo={act} onClose={close} />}
    </div>
  );
}

const lineHigh = 32;

/** The text's size, stepped or written in: the keys go back to the page once it is. */
function SizeBox({ value, label, onSet, onLess, onMore, lessKeys, moreKeys }: {
  value: number | null | undefined; label: string; onSet: (value: number) => void; onLess: () => void; onMore: () => void; lessKeys?: string; moreKeys?: string;
}) {
  const smaller = `${t("format.smaller")}${lessKeys ? ` (${shownKeys(lessKeys)})` : ""}`;
  const larger = `${t("format.larger")}${moreKeys ? ` (${shownKeys(moreKeys)})` : ""}`;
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
      <button type="button" className="tool" aria-label={smaller} title={smaller} onClick={onLess}>−</button>
      <input inputMode="decimal" aria-label={label} title={label} value={written ?? (value ? String(Math.round(value * 10) / 10) : "")} 
        onFocus={(event) => ((before.current = event.relatedTarget as HTMLElement | null), event.target.select())} onChange={(event) => setWritten(event.target.value)} onBlur={() => setWritten(null)}
        onKeyDown={(event) => {
          if (!entered(event) && event.key !== "Escape") return;
          event.preventDefault();
          if (event.key === "Enter") done();
          before.current?.focus({ preventScroll: true });
        }} />
      <button type="button" className="tool" aria-label={larger} title={larger} onClick={onMore}>+</button>
    </span>
  );
}
