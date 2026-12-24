// Picking an emoji: the category row (search first), a search field that has
// the focus, the reader's frequently used ones, every category in a grid of
// nine, and the pointed-at emoji with its name below, beside the skin tone
// button. The arrow keys move through the grids (↓ from the search field to the
// first, a column kept from one grid to the next, ↑ from the first row back to
// the field) and Enter picks.
import { useMemo, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

import { CATEGORIES, emojiTitle, findEmoji, frequentlyUsed, noteUsed, ownEmojis, skinTone, setSkinTone, tonedChar, tonedName, TONES, useEmojiNames, type Emoji } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { useShiftedIn } from "./Submenu";
import type { Words } from "./words";

const CATEGORY_WORD = {
  people: "catPeople",
  nature: "catNature",
  food: "catFood",
  travel: "catTravel",
  activity: "catActivity",
  objects: "catObjects",
  symbols: "catSymbols",
  flags: "catFlags",
} as const;

const COLUMNS = 9;

/** Where an arrow key goes from a cell of the picker's grids. */
function moved(grids: HTMLElement[][], at: [number, number], key: string): [number, number] | "search" | null {
  const [g, i] = at;
  const cells = grids[g];
  if (key === aheadKey()) return i + 1 < cells.length ? [g, i + 1] : g + 1 < grids.length ? [g + 1, 0] : null;
  if (key === backKey()) return i > 0 ? [g, i - 1] : g > 0 ? [g - 1, grids[g - 1].length - 1] : "search";
  const column = i % COLUMNS;
  if (key === "ArrowDown") {
    if (Math.floor(i / COLUMNS) < Math.floor((cells.length - 1) / COLUMNS)) return [g, Math.min(i + COLUMNS, cells.length - 1)];
    return g + 1 < grids.length ? [g + 1, Math.min(column, grids[g + 1].length - 1)] : null;
  }
  if (key === "ArrowUp") {
    if (i >= COLUMNS) return [g, i - COLUMNS];
    if (g === 0) return "search";
    const above = grids[g - 1];
    return [g - 1, Math.min(Math.floor((above.length - 1) / COLUMNS) * COLUMNS + column, above.length - 1)];
  }
  return null;
}

/** says: what one does beside being put there, under its name at the foot. */
export function EmojiPicker(props: { t: Words; style?: CSSProperties; says?: (name: string) => string; onPick: (name: string) => void; onClose: () => void }) {
  useEmojiNames();
  const { t } = props;
  // Wherever it opens, it stands whole in the window.
  const whole = useShiftedIn<HTMLDivElement>();
  const [query, setQuery] = useState("");
  const [pointed, setPointed] = useState<Emoji | null>(null);
  // The reader's skin tone (1 is none), and whether its row of hands is open.
  const [tone, setTone] = useState(skinTone);
  const [tones, setTones] = useState(false);
  const body = useRef<HTMLDivElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const found = useMemo(() => findEmoji(query), [query]);
  const used = useMemo(() => frequentlyUsed(), []);
  const own = useMemo(() => ownEmojis(), []);
  const pick = (emoji: Emoji) => {
    noteUsed(emoji.name);
    props.onPick(tonedName(emoji, tone.tone));
  };
  const gridsNow = () => [...(body.current?.querySelectorAll<HTMLElement>(".m-emoji-grid") ?? [])].map((grid) => [...grid.querySelectorAll<HTMLElement>(".m-emoji")]);
  const arrow = (event: KeyboardEvent, from: [number, number] | "search") => {
    // Tab and the rest are not the grids'.
    if (!event.key.startsWith("Arrow")) return;
    const grids = gridsNow();
    const to = from === "search" ? (event.key === "ArrowDown" && grids[0]?.length ? ([0, 0] as [number, number]) : null) : moved(grids, from, event.key);
    if (from === "search" && !to) return;
    event.preventDefault();
    if (to === "search") search.current?.focus();
    else if (to) grids[to[0]][to[1]].focus();
  };
  const grid = (emojis: Emoji[], first?: boolean) => (
    <div className="m-emoji-grid">
      {emojis.map((emoji, index) => (
        <button
          key={emoji.name}
          type="button"
          className={`m-emoji${first && index === 0 ? " m-emoji-chosen" : ""}`}
          aria-label={emojiTitle(emoji.name)}
          onMouseEnter={() => setPointed(emoji)}
          onFocus={() => setPointed(emoji)}
          onClick={() => pick(emoji)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              event.preventDefault();
              props.onClose();
              return;
            }
            const grids = gridsNow();
            const g = grids.findIndex((cells) => cells.includes(event.currentTarget));
            if (g >= 0) arrow(event, [g, grids[g].indexOf(event.currentTarget)]);
          }}
        >
          {emoji.picture ? <EmojiFace name={emoji.name} /> : tonedChar(emoji, tone.tone)}
        </button>
      ))}
    </div>
  );
  const shown = pointed ?? found[0];
  // The row of hands: none chosen yet, the six in order; once one is, the other
  // five and then it, marked.
  const order = tone.chosen ? [...TONES.filter((one) => one !== tone.tone), tone.tone] : TONES;
  return (
    <div ref={whole.ref} className="m-emoji-picker" role="dialog" aria-label={t("emoji")} style={{ ...props.style, ...whole.style }} onClick={(event) => event.stopPropagation()}>
      <div className="m-emoji-tabs">
        <span className="m-emoji-tab">🙂 {t("emojiTab")}</span>
      </div>
      <div className="m-emoji-categories">
        <button type="button" aria-label={t("searchEmoji")} onClick={() => body.current?.scrollTo({ top: 0 })}>
          <I.Search size={18} />
        </button>
        {CATEGORIES.map((category) => (
          <button
            key={category.id}
            type="button"
            aria-label={t(CATEGORY_WORD[category.id as keyof typeof CATEGORY_WORD])}
            onClick={() => {
              setQuery("");
              window.setTimeout(() => body.current?.querySelector(`[data-category="${category.id}"]`)?.scrollIntoView({ block: "start" }), 0);
            }}
          >
            {category.emojis[0]?.char}
          </button>
        ))}
        {own.length > 0 && (
          <button
            type="button"
            aria-label={t("catOwn")}
            onClick={() => {
              setQuery("");
              window.setTimeout(() => body.current?.querySelector('[data-category="own"]')?.scrollIntoView({ block: "start" }), 0);
            }}
          >
            <I.Smile size={18} />
          </button>
        )}
      </div>
      <input
        ref={search}
        className="m-emoji-search"
        autoFocus
        value={query}
        placeholder={t("searchEmoji")}
        onChange={(event) => {
          // The foot shows the first found, until another is pointed at.
          setQuery(event.target.value);
          setPointed(null);
        }}
        onKeyDown={(event) => {
          if (event.key === "Enter" && found[0]) {
            event.preventDefault();
            pick(found[0]);
          } else if (event.key === "Escape") {
            event.preventDefault();
            props.onClose();
          } else if (event.key === "ArrowDown") {
            arrow(event, "search");
          }
        }}
      />
      <div className="m-emoji-body" ref={body}>
        {query.trim() ? (
          <>
            <h4>{t("searchResults")}</h4>
            {found.length > 0 ? grid(found, true) : <p className="m-dim">{t("noEmoji")}</p>}
          </>
        ) : (
          <>
            <h4>{t("frequentlyUsed")}</h4>
            {grid(used)}
            {CATEGORIES.map((category) => (
              <section key={category.id} data-category={category.id}>
                <h4>{t(CATEGORY_WORD[category.id as keyof typeof CATEGORY_WORD])}</h4>
                {grid(category.emojis)}
              </section>
            ))}
            {own.length > 0 && (
              <section data-category="own">
                <h4>{t("catOwn")}</h4>
                {grid(own)}
              </section>
            )}
          </>
        )}
      </div>
      <div className="m-emoji-foot">
        {!pointed && (
          <button type="button" className="m-plain m-small" onClick={() => (props.onClose(), broadcast({ type: "add_emoji" }))}>{t("addEmoji")}</button>
        )}
        {shown && (
          <>
            <span className="m-emoji-big">{shown.picture ? <EmojiFace name={shown.name} /> : tonedChar(shown, tone.tone)}</span>
            <span className="m-emoji-name">
              <strong>{emojiTitle(shown.name)}</strong>
              <span>:{emojiTitle(shown.name)}:{props.says?.(shown.name) && ` — ${props.says(shown.name)}`}</span>
            </span>
          </>
        )}
        <div className="m-skin-holder">
          <button type="button" className="m-skin-button" aria-label={t("skinTone")} aria-expanded={tones} onClick={() => setTones(!tones)}>
            <span>{handOf(tone.tone)}</span>
            {!tone.chosen && t("skinTone")}
          </button>
          {tones && (
            <SkinRow t={t}>
              {order.map((one) => (
                <button
                  key={one}
                  type="button"
                  role="menuitemradio"
                  aria-checked={tone.chosen && one === tone.tone}
                  className={tone.chosen && one === tone.tone ? "m-emoji-chosen" : undefined}
                  onClick={() => {
                    setSkinTone(one);
                    setTone({ tone: one, chosen: true });
                    setTones(false);
                  }}
                >
                  {handOf(one)}
                </button>
              ))}
            </SkinRow>
          )}
        </div>
      </div>
    </div>
  );
}

/** The row of skin tones, kept inside the window as it opens. */
function SkinRow(props: { t: Words; children: ReactNode }) {
  const { ref, style } = useShiftedIn<HTMLDivElement>();
  return (
    <div ref={ref} className="m-skin-row" role="menu" aria-label={props.t("skinTone")} style={style}>
      {props.children}
    </div>
  );
}

/** The raised hand in a skin tone: the skin tone button's face. */
function handOf(tone: number): string {
  return tone > 1 ? "✋" + String.fromCodePoint(0x1f3fb + tone - 2) : "✋";
}
