// Insert › Emoji: a window where the person writes, to look for an emoji by its name and pick one. All of them in one
// list under nine groups' names, a bar of the groups over it that goes to each; as something is typed, those it finds,
// the likeliest first; at the foot the nine the person puts in most. One with skin tones has a corner that opens them. The
// names, and the words they are found by, are the pages' own emoji picker's (shared-web/src/emojiCatalogLoad.ts), in the
// screens' language, read when the window first opens.
import { memo, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { loadEmojiCatalog, loadedEmojiCatalog } from "@leafen/shared-web/emojiCatalogLoad";
import { emojiName, emojiSections, type EmojiCatalog, type EmojiGroup } from "@leafen/shared-web/emojiCatalogModel";
import { BallIcon, BulbIcon, CheckCircleIcon, EmojiIcon, FlagIcon, FoodIcon, LeafIcon, SearchIcon, TravelIcon, WavingIcon } from "@leafen/shared-web/icons";
import { inlineSign, sidesOf } from "@leafen/shared-web/readingSides";
import { entered } from "../entered";
import { spokenBundle, t, type MessageKey } from "../i18n";
import type { ByLine } from "./useLineBoxes";
import { emojiMost, emojiPut, emojiUses } from "./emojiUses";
import "./emoji-window.css";

type Group = "faces" | EmojiGroup;
const groups: { group: Group; label: MessageKey; icon: ReactNode }[] = [
  { group: "faces", label: "emoji.faces", icon: <EmojiIcon size={24} /> },
  { group: "people", label: "emoji.people", icon: <WavingIcon size={24} /> },
  { group: "nature", label: "emoji.nature", icon: <LeafIcon size={24} /> },
  { group: "food", label: "emoji.food", icon: <FoodIcon size={24} /> },
  { group: "travel", label: "emoji.travel", icon: <TravelIcon size={24} /> },
  { group: "activity", label: "emoji.activity", icon: <BallIcon size={24} /> },
  { group: "objects", label: "emoji.objects", icon: <BulbIcon size={24} /> },
  { group: "symbols", label: "emoji.symbols", icon: <CheckCircleIcon size={24} /> },
  { group: "flags", label: "emoji.flags", icon: <FlagIcon size={24} /> },
];
/** The first of the people's in the catalog, which has the faces before them as one group. */
const firstOfPeople = "👋";
/** How many are drawn as the window opens, and in each step after: the rows in sight first, the rest while nothing waits. */
const [atFirst, more] = [72, 270];
const cell = 40;

type Shown = { group: Group | null; from: number; emoji: readonly string[] };

/** The groups in their order; under what is typed, all it finds as one, the likeliest first. */
function shownOf(catalog: EmojiCatalog, typed: string): Shown[] {
  const sections = emojiSections(catalog, typed, [], 0);
  if (typed.trim()) {
    const found = sections.flatMap(({ items, ranks }) => items.map((emoji, at) => ({ emoji, rank: ranks?.[at] ?? 0 })));
    return found.length ? [{ group: null, from: 0, emoji: found.sort((one, other) => other.rank - one.rank).map(({ emoji }) => emoji) }] : [];
  }
  const of = new Map<Group, readonly string[]>(sections.map(({ key, items }) => [key as Group, items]));
  const people = of.get("people") ?? [];
  const at = Math.max(0, people.indexOf(firstOfPeople));
  of.set("faces", people.slice(0, at)).set("people", people.slice(at));
  let from = 0;
  return groups.map(({ group }) => {
    const emoji = of.get(group) ?? [];
    const shown = { group, from, emoji };
    from += emoji.length;
    return shown;
  });
}

/** A group's emoji, drawn again only as they change: which is chosen is marked on them from without. */
const Cells = memo(function Cells({ catalog, emoji, from, id }: { catalog: EmojiCatalog; emoji: readonly string[]; from: number; id: string }) {
  return emoji.map((one, n) => {
    const entry = catalog.byEmoji.get(one);
    return <span key={one} id={`${id}${from + n}`} role="option" aria-selected={false} aria-label={emojiName(entry)} data-at={from + n}>{one}{entry?.tones && <i data-tones />}</span>;
  });
});

export function EmojiWindow({ at, onPick, onClose }: { at: ByLine; onPick: (emoji: string) => void; onClose: () => void }) {
  const language = spokenBundle();
  const [catalog, setCatalog] = useState(() => loadedEmojiCatalog(language));
  const [failed, setFailed] = useState(false);
  const [typed, setTyped] = useState("");
  const [drawn, setDrawn] = useState(atFirst);
  /** The one the keys are at, by its place among those shown; none before any is gone to. */
  const [on, setOn] = useState(-1);
  /** The one whose skin tones are open, and the tone the keys are at. */
  const [tones, setTones] = useState<{ of: string; at: number; start: number; top: number } | null>(null);
  const [current, setCurrent] = useState<Group>("faces");
  const [told, setTold] = useState<{ name: string; start: number; top: number } | null>(null);
  const [place, setPlace] = useState({ insetInlineStart: at.start, top: at.top });
  const [most] = useState(() => emojiMost(emojiUses(), groups.length));
  const id = useId();
  const box = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  /** The group its button was pressed for before it was drawn: gone to once it is. */
  const wanted = useRef<Group | null>(null);

  useEffect(() => {
    if (catalog) return;
    let live = true;
    loadEmojiCatalog(language).then((come) => live && setCatalog(come), () => live && setFailed(true));
    return () => {
      live = false;
    };
  }, [catalog, language]);
  // Kept on the screen: under the line, over it where there is no room under it, else as low as it goes.
  useLayoutEffect(() => {
    const put = () => {
      const { offsetWidth: width = 0, offsetHeight: height = 0 } = box.current ?? {};
      const top = at.top + height + 8 <= window.innerHeight ? at.top : at.over - height >= 8 ? at.over - height : Math.max(8, window.innerHeight - height - 8);
      setPlace({ insetInlineStart: Math.max(8, Math.min(at.start, window.innerWidth - width - 8)), top });
    };
    put();
    window.addEventListener("resize", put);
    return () => window.removeEventListener("resize", put);
  }, [at]);
  // A press outside shuts it and goes on to what was pressed.
  useEffect(() => {
    const press = (event: PointerEvent) => void (event.target instanceof Node && !box.current?.contains(event.target) && onClose());
    document.addEventListener("pointerdown", press, true);
    return () => document.removeEventListener("pointerdown", press, true);
  }, [onClose]);

  const shown = useMemo(() => (catalog ? shownOf(catalog, typed) : []), [catalog, typed]);
  const count = shown.reduce((sum, { emoji }) => sum + emoji.length, 0);
  useEffect(() => {
    if (!catalog || drawn >= count) return;
    let later = 0;
    const frame = requestAnimationFrame(() => (later = window.setTimeout(() => setDrawn((n) => n + more))));
    return () => (cancelAnimationFrame(frame), window.clearTimeout(later));
  }, [catalog, drawn, count]);
  const groupOf = (n: number) => shown.findIndex(({ from, emoji }) => n >= from && n < from + emoji.length);
  const emojiAt = (n: number): string | undefined => {
    const its = shown[groupOf(n)];
    return its?.emoji[n - its.from];
  };
  const cellAt = (n: number) => list.current?.querySelector<HTMLElement>(`[data-at="${n}"]`) ?? null;
  const tonesOf = (emoji: string) => {
    const entry = catalog?.byEmoji.get(emoji);
    return entry?.tones ? [entry.emoji, ...entry.tones] : [];
  };

  /** Says an emoji's name under it, and in the field while nothing is typed. */
  const tell = (from: HTMLElement | null) => {
    const name = from?.getAttribute("aria-label");
    if (!from || !name || !box.current) return setTold(null);
    const mine = sidesOf(from.getBoundingClientRect()), its = sidesOf(box.current.getBoundingClientRect());
    setTold({ name, start: (mine.start + mine.end) / 2 - its.start, top: from.getBoundingClientRect().bottom - box.current.getBoundingClientRect().top + 4 });
  };
  // Marked where it stands, not by drawing every emoji again.
  useLayoutEffect(() => {
    const marked = cellAt(on);
    if (!marked || !list.current) return;
    marked.setAttribute("aria-selected", "true");
    const seen = list.current.getBoundingClientRect(), its = marked.getBoundingClientRect();
    if (its.top < seen.top) list.current.scrollTop -= seen.top - its.top;
    else if (its.bottom > seen.bottom) list.current.scrollTop += its.bottom - seen.bottom;
    return () => marked.setAttribute("aria-selected", "false");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [on, drawn, shown]);
  useLayoutEffect(() => {
    const to = wanted.current && list.current?.querySelector<HTMLElement>(`[data-group="${wanted.current}"]`);
    if (!to || !list.current) return;
    wanted.current = null;
    list.current.scrollTop += to.getBoundingClientRect().top - list.current.getBoundingClientRect().top;
  });

  const pick = (emoji: string | undefined) => {
    if (!emoji) return;
    emojiPut(emoji);
    onPick(emoji);
  };
  const write = (words: string) => {
    setTyped(words);
    setDrawn(atFirst);
    setTones(null);
    setTold(null);
    // What is typed is for the likeliest it finds.
    setOn(words.trim() ? 0 : -1);
    if (list.current) list.current.scrollTop = 0;
  };
  const goTo = (group: Group) => {
    wanted.current = group;
    setCurrent(group);
    setTold(null);
    setOn(-1);
    if (typed) setTyped("");
    setDrawn(Infinity);
  };
  const followed = () => {
    setTold(null);
    setTones(null);
    const top = (list.current?.getBoundingClientRect().top ?? 0) + 1;
    const last = [...(list.current?.querySelectorAll<HTMLElement>("[data-group]") ?? [])].filter((one) => one.getBoundingClientRect().top <= top).at(-1);
    if (last) setCurrent(last.dataset.group as Group);
  };
  const openTones = (n: number) => {
    const from = cellAt(n), emoji = emojiAt(n);
    if (!from || !emoji || !box.current || !tonesOf(emoji).length) return;
    const outer = box.current.getBoundingClientRect(), its = from.getBoundingClientRect();
    const width = tonesOf(emoji).length * cell + 8;
    setTold(null);
    setTones({ of: emoji, at: 0, start: Math.max(4, Math.min(sidesOf(its).start - sidesOf(outer).start - 4, outer.width - width - 4)), top: Math.min(its.bottom - outer.top, outer.height - cell - 12) });
  };

  /** The place a row up or down, or one before or after, the rows of a group its own. */
  const moved = (key: string): number => {
    const cells = cellAt(on)?.parentElement;
    if (on < 0 || !cells) return key === "ArrowDown" || key === "ArrowRight" ? 0 : on;
    const columns = getComputedStyle(cells).gridTemplateColumns.split(" ").length;
    if (key === "ArrowRight" || key === "ArrowLeft") return Math.min(count - 1, Math.max(0, on + (key === "ArrowRight" ? 1 : -1) * inlineSign()));
    const g = groupOf(on);
    const { from, emoji } = shown[g];
    const row = Math.floor((on - from) / columns), column = (on - from) % columns;
    if (key === "ArrowDown") {
      if ((row + 1) * columns < emoji.length) return Math.min(from + emoji.length - 1, on + columns);
      const next = shown.slice(g + 1).find((one) => one.emoji.length);
      return next ? next.from + Math.min(column, next.emoji.length - 1) : on;
    }
    if (row > 0) return on - columns;
    const before = shown.slice(0, g).reverse().find((one) => one.emoji.length);
    if (!before) return -1;
    const last = Math.floor((before.emoji.length - 1) / columns) * columns;
    return before.from + Math.min(last + column, before.emoji.length - 1);
  };
  const go = (n: number) => {
    if (n >= drawn) setDrawn(Infinity);
    setOn(n);
    // Named once it is marked and in sight.
    requestAnimationFrame(() => tell(n < 0 ? null : cellAt(n)));
  };
  const key = (event: KeyboardEvent<HTMLDivElement>) => {
    const inField = event.target === field.current;
    const done = () => (event.preventDefault(), event.stopPropagation());
    if (event.key === "Escape") return done(), tones ? setTones(null) : onClose();
    if (event.key === "Tab") {
      // Round the window: what is behind it isn't used while it is up.
      const stops = [...(box.current?.querySelectorAll<HTMLElement>("input, button:not([tabindex='-1'])") ?? [])];
      const next = stops[(stops.indexOf(document.activeElement as HTMLElement) + (event.shiftKey ? -1 : 1) + stops.length) % stops.length];
      return done(), next?.focus();
    }
    if (!inField) return;
    if (tones) {
      const all = tonesOf(tones.of);
      if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
        const to = tones.at + (event.key === "ArrowRight" ? 1 : -1) * inlineSign();
        return done(), setTones({ ...tones, at: Math.min(all.length - 1, Math.max(0, to)) });
      }
      if (entered(event)) return done(), pick(all[tones.at]);
      if (event.key === "ArrowUp" || event.key === "ArrowDown") return done(), setTones(null);
      return;
    }
    if (on >= 0 && ((event.altKey && event.key === "ArrowDown") || event.key === "ContextMenu" || (event.shiftKey && event.key === "F10"))) return done(), openTones(on);
    if (event.key === "ArrowDown" || event.key === "ArrowUp") return done(), go(moved(event.key));
    // Left and right are the letters' till the keys have gone to the emoji.
    if ((event.key === "ArrowRight" || event.key === "ArrowLeft") && on >= 0 && !event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey) return done(), go(moved(event.key));
    if (entered(event)) return done(), pick(emojiAt(on));
  };
  const placeOf = (target: EventTarget) => {
    const one = target instanceof Element ? target.closest<HTMLElement>("[data-at]") : null;
    return one ? { one, n: Number(one.dataset.at) } : null;
  };

  let left = drawn;
  return (
    <div className="emoji-window" role="dialog" aria-label={t("insert.emoji")} ref={box} style={place} onKeyDown={key}
      onPointerDown={(event) => event.target !== field.current && event.preventDefault()}>
      <label className="emoji-field">
        <SearchIcon size={18} />
        <input ref={field} autoFocus value={typed} placeholder={told?.name ?? t("emoji.search")} role="combobox" aria-label={t("emoji.search")} aria-expanded="true" aria-autocomplete="list"
          aria-controls={`${id}list`} aria-activedescendant={tones ? `${id}tone${tones.at}` : on >= 0 ? `${id}${on}` : undefined} autoComplete="off" spellCheck={false}
          onChange={(event) => write(event.target.value)} />
      </label>
      <div className="emoji-groups" role="group" aria-label={t("emoji.groups")}>
        {groups.map(({ group, label, icon }) => (
          <button key={group} type="button" aria-label={t(label)} title={t(label)} aria-pressed={!typed && current === group} disabled={!catalog} onClick={() => goTo(group)}>{icon}</button>
        ))}
      </div>
      <div className="emoji-list" id={`${id}list`} role="listbox" aria-label={t("insert.emoji")} ref={list} onScroll={followed} onPointerLeave={() => setTold(null)}
        onPointerOver={(event) => event.pointerType === "mouse" && !tones && tell(placeOf(event.target)?.one ?? null)}
        onContextMenu={(event) => {
          const found = placeOf(event.target);
          if (found) (event.preventDefault(), openTones(found.n));
        }}
        onClick={(event) => {
          const found = placeOf(event.target);
          if (!found) return setTones(null);
          if ((event.target as Element).matches("[data-tones]")) return openTones(found.n);
          pick(emojiAt(found.n));
        }}>
        {!catalog ? <p role="status">{t(failed ? "emoji.failed" : "emoji.coming")}</p> : !count ? <p role="status">{t("emoji.none")}</p> : shown.map(({ group, from, emoji }) => {
          // The same list while all of it is drawn, so it isn't drawn again.
          const now = emoji.length <= left ? emoji : emoji.slice(0, Math.max(0, left));
          left -= emoji.length;
          if (!now.length) return null;
          const label = group && t(groups.find((one) => one.group === group)!.label);
          return (
            // Laid out as it comes near what is in sight, its height known before by its rows.
            <div key={group ?? "found"} role={group ? "group" : undefined} aria-label={label ?? undefined} data-group={group ?? undefined}
              style={group ? { containIntrinsicBlockSize: `auto ${38 + Math.ceil(now.length / 9) * cell}px` } : undefined}>
              {label && <h3 aria-hidden>{label}</h3>}
              <div className="emoji-cells"><Cells catalog={catalog} emoji={now} from={from} id={id} /></div>
            </div>
          );
        })}
      </div>
      <div className="emoji-most" role="group" aria-label={t("emoji.most")}>
        {most.map((emoji) => {
          const name = emojiName(catalog?.byEmoji.get(emoji)) || emoji;
          return <button key={emoji} type="button" aria-label={name} title={name} onClick={() => pick(emoji)}>{emoji}</button>;
        })}
      </div>
      {tones && (
        <div className="emoji-tones" role="listbox" aria-label={t("emoji.tones")} style={{ insetInlineStart: tones.start, top: tones.top }}>
          {tonesOf(tones.of).map((emoji, n) => (
            <span key={emoji} id={`${id}tone${n}`} role="option" aria-selected={n === tones.at} aria-label={`${emojiName(catalog?.byEmoji.get(emoji))} ${n + 1}`}
              onPointerMove={() => n !== tones.at && setTones({ ...tones, at: n })} onClick={() => pick(emoji)}>{emoji}</span>
          ))}
        </div>
      )}
      {told && <div className="emoji-told" aria-hidden style={{ insetInlineStart: told.start, top: told.top }}>{told.name}</div>}
    </div>
  );
}
