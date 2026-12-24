// Tiles drawn as what they put in, for the pictured lists: a table of contents'
// three looks, a page number's four places, a checklist's two kinds, a list's
// marks to pick one of, and a presentation's layouts, each over its name.
import { useSyncExternalStore, type ReactNode } from "react";
import { t } from "../i18n";
import { heardOf, layoutPictures, type LayoutBox } from "./slideLayouts";
import type { Do, Drawing, DrawnTile, Here } from "./types";
import "./drawn.css";

/** A page's grey rule of text, from x to x + width at height y. */
const rule = (x: number, y: number, width: number, key?: string | number) => <rect key={key} x={x} y={y} width={width} height={2} className="drawn-text" />;
/** The rules of text under a table of contents. */
const body = [64, 72, 80].map((y) => rule(14, y, 44, y));
/** Three entries of a table of contents, the second and third set in; with their page numbers at the right, joined to them by dots or not. */
const contents = (numbers: boolean, dots: boolean, links: boolean) => (
  <>
    {[[14, 14, 24], [18, 24, 20], [22, 34, 16]].map(([x, y, width]) => (
      <g key={y} className={links ? "drawn-link" : "drawn-ink"}>
        <rect x={x} y={y} width={width} height={3} />
        {dots && <path d={`M${x + width + 3} ${y + 1.5}H54`} className="drawn-dots" />}
        {numbers && <text x={58} y={y + 3.5} className="drawn-number">{(y - 4) / 10}</text>}
      </g>
    ))}
    {body}
  </>
);
/** Two pages, a number at the head or foot of each but the first where it starts on the second. */
const numbered = (head: boolean, second: boolean) => (
  <>
    {[4, 38].map((x, at) => (
      <g key={x}>
        <rect x={x} y={8} width={30} height={40} className="drawn-page" />
        {(!second || at === 1) && <text x={x + 26} y={head ? 15 : 45} className="drawn-number">{at + 1}</text>}
        {rule(x + 4, head ? 22 : 16, 20)}
        {rule(x + 4, head ? 28 : 22, 16)}
      </g>
    ))}
  </>
);
/** A checklist's two items, the second ticked and struck through or not. */
const checklist = (strike: boolean) => (
  <>
    {[22, 40].map((y, at) => (
      <g key={y}>
        <rect x={8} y={y - 5} width={8} height={8} rx={1} className="drawn-box" />
        {at === 1 && <path d={`M9.5 ${y - 1}l2 2 3.5-4`} className="drawn-tick" />}
        <rect x={22} y={y - 2} width={40} height={3} className={at === 1 && strike ? "drawn-struck" : "drawn-text"} />
        {at === 1 && strike && <path d={`M20 ${y - 0.5}H64`} className="drawn-strike" />}
      </g>
    ))}
  </>
);
const pictures: Record<Drawing, ReactNode> = {
  tocNumbers: contents(true, false, false),
  tocDots: contents(true, true, false),
  tocLinks: contents(false, false, true),
  headerAll: numbered(true, false),
  headerSecond: numbered(true, true),
  footerAll: numbered(false, false),
  footerSecond: numbered(false, true),
  checkStrike: checklist(true),
  checkPlain: checklist(false),
};

/** A layout's title, text and pictures where they stand on the slide: each frame with a rule or two of what goes in it. */
function Layout({ name }: { name: string }) {
  const { width, height, boxes } = useSyncExternalStore(heardOf, layoutPictures).get(name) ?? { width: 16, height: 9, boxes: [] };
  const high = (124 * height) / width;
  const words = ({ x, y, width: wide, height: tall, kind, down, centred }: LayoutBox) => {
    if (kind === "picture") return null;
    const [left, top, across, deep] = [x * 124, y * high, wide * 124, tall * high];
    const thick = kind === "title" ? 3 : 1.5;
    // Words that go down begin at the right.
    if (down) return <rect x={kind === "title" ? left + across / 2 - 1.5 : left + across - 4.5} y={top + 3} width={thick} height={deep * 0.6} className="drawn-words" />;
    return <rect x={centred ? left + across * 0.2 : left + 3} y={top + (kind === "title" ? deep / 2 - 1.5 : 3)} width={across * 0.6} height={thick} className="drawn-words" />;
  };
  return (
    <svg viewBox={`0 0 124 ${high}`} aria-hidden>
      {boxes.map((box, at) => (
        <g key={at}>
          <rect x={box.x * 124} y={box.y * high} width={box.width * 124} height={box.height * high} className={box.kind === "picture" ? "drawn-image" : "drawn-frame"} />
          {words(box)}
        </g>
      ))}
    </svg>
  );
}

export function DrawnTiles({ columns, tiles, here, onDo }: { columns: number; tiles: DrawnTile[]; here: Here; onDo: (act: Do) => void }) {
  return (
    <div className={`drawn-tiles${tiles.some((tile) => tile.glyph) ? " glyphs" : tiles.some((tile) => tile.layout) ? " layouts" : ""}`} style={{ gridTemplateColumns: `repeat(${columns}, auto)` }}>
      {tiles.map((tile) => tile.layout ? (
        <button key={tile.layout} type="button" role="menuitem" aria-current={tile.on?.(here) || undefined} title={tile.layout} onClick={() => onDo(tile.do)}><Layout name={tile.layout} /><bdi>{tile.layout}</bdi></button>
      ) : (
        <button key={tile.label} type="button" role="menuitem" aria-label={t(tile.label)} title={t(tile.label)} aria-pressed={tile.on ? tile.on(here) : undefined}
          onClick={() => onDo(tile.do)}>
          {tile.glyph ?? (tile.picture && <svg viewBox="0 0 72 88" aria-hidden>{pictures[tile.picture]}</svg>)}
        </button>
      ))}
    </div>
  );
}
