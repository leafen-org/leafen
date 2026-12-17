// View › Theme builder of a deck only read, as the original's viewer opens
// it: over the stage the band of the editors' theme builder — the theme's
// name, what is shown and how many slides use it, Rename greyed, the close
// —, down the side the theme and its layouts in their order, and in the rest
// the one picked, drawn large. Each is drawn as a slide made of its own part
// of the file (deckFile.ts), its placeholders with the words the file gives
// them, by the drawer the filmstrip draws with; nothing of the file changes.
import { useEffect, useMemo, useRef, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { deckThemes, type DeckTheme } from "./deckFile";
import { t } from "./i18n";
import "./menus/theme-band.css";

/** What the drawer keeps of the deck, as much of it as the theme builder reads. */
type Model = {
  slides: object[];
  slideToLayout: Map<number, string>;
  layoutToMaster: Map<string, string>;
  layouts: Map<string, { rels: unknown }>;
  masters: Map<string, { rels: unknown }>;
};
type Handle = { dispose: () => void };
export type Drawer = {
  presentationData?: Model | null; slideWidth: number; slideHeight: number;
  renderThumbnailToContainer: (index: number, into: HTMLElement, size: { width: number }) => Handle | null;
};

/** A theme or a layout to show, its place among the drawer's slides, and how many of the deck's slides use it. */
type Item = { path: string; name: string; theme: string; layout: string | null; index: number; used: number };

// Where each theme's and layout's slide was put among a drawer's, so it is put there once.
const placed = new WeakMap<object, Map<string, number>>();

/**
 * A slide made of a theme's or a layout's own part, put among the drawer's slides: read the first time it is
 * drawn, as the drawer reads a slide; a theme's drawn over its first layout's background.
 */
function placeOf(model: Model, path: string, xml: string, layout: string, rels: unknown): number {
  const kept = placed.get(model) ?? new Map<string, number>();
  placed.set(model, kept);
  const had = kept.get(path);
  if (had !== undefined) return had;
  const index = model.slides.length;
  model.slides.push({ index, nodes: [], layoutIndex: layout, rels, slidePath: path, showMasterSp: true, sourceXml: xml, nodesMaterialized: false });
  kept.set(path, index);
  return index;
}

function itemsOf(model: Model, themes: DeckTheme[]): Item[] {
  const uses = [...model.slideToLayout.values()];
  return themes.flatMap(({ path, xml, theme, layouts }) => {
    const first = layouts[0]?.path ?? "";
    const own = model.masters.get(path);
    const master: Item[] = own ? [{ path, name: theme, theme, layout: null, index: placeOf(model, path, xml, first, own.rels),
      used: uses.filter((layout) => model.layoutToMaster.get(layout) === path).length }] : [];
    return [...master, ...layouts.flatMap((layout) => {
      const kept = model.layouts.get(layout.path);
      return kept ? [{ path: layout.path, name: layout.name, theme, layout: layout.name, index: placeOf(model, layout.path, layout.xml, layout.path, kept.rels),
        used: uses.filter((one) => one === layout.path).length }] : [];
    })];
  });
}

/** How many slides use what is shown, as the editors' band says it. */
const usage = (used: number, all: number) => (used === all ? t("builder.usedByAll") : used === 1 ? t("builder.usedByOne") : t("builder.usedBy", { n: used }));

/** One drawn as large as its place lets it be, again as the place changes size. */
function Large({ drawer, index }: { drawer: Drawer; index: number }) {
  const place = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const at = place.current;
    if (!at) return;
    let drawn: Handle | null = null;
    let width = 0;
    const draw = () => {
      const shape = drawer.slideWidth / Math.max(1, drawer.slideHeight);
      // Within the band's room and 16px from each side, as a slide is shown.
      const height = at.clientHeight - parseFloat(getComputedStyle(at).paddingTop) - 32;
      const next = Math.floor(Math.min(at.clientWidth - 32, height * shape));
      if (next <= 0 || next === width) return;
      width = next;
      drawn?.dispose();
      drawn = drawer.renderThumbnailToContainer(index, at, { width });
    };
    const resized = new ResizeObserver(draw);
    resized.observe(at);
    draw();
    return () => (resized.disconnect(), drawn?.dispose());
  }, [drawer, index]);
  return <div className="deck-builder-large" ref={place} />;
}

export function ReadingBuilder({ drawer, bytes, count: all, thumbnail, onClose }: {
  drawer: Drawer;
  bytes: Uint8Array;
  /** The deck's slides. */
  count: number;
  /** Draws one of the drawer's slides small, as the filmstrip does. */
  thumbnail: (index: number) => React.ReactNode;
  onClose: () => void;
}) {
  const [themes, setThemes] = useState<DeckTheme[]>([]);
  const [picked, setPicked] = useState(0);
  useEffect(() => void deckThemes(bytes).then(setThemes, () => setThemes([])), [bytes]);
  const model = drawer.presentationData;
  const items = useMemo(() => (model ? itemsOf(model, themes) : []), [model, themes]);
  const shown = items[picked];
  return (
    <>
      <div className="theme-band deck-builder-band">
        <div className="theme-band-name" style={{ inlineSize: "220px" }}>{shown?.theme}</div>
        <div className="theme-band-editing">
          {shown && (
            <>
              <span className="theme-band-what">{t("builder.editing", { theme: shown.theme, what: shown.layout ?? t("builder.theme") })}</span>
              <span className="theme-band-usage">{usage(shown.used, all)}</span>
              <button type="button" className="theme-band-rename" disabled>{t("menu.rename")}</button>
            </>
          )}
          <button type="button" className="theme-band-close" aria-label={t("builder.close")} title={t("builder.close")} onClick={onClose}>
            <CloseIcon size={18} />
          </button>
        </div>
      </div>
      <aside className="deck-strip deck-builder-strip" aria-label={t("slides.master")}>
        <ol>
          {items.map((item, at) => (
            <li key={item.path} className={item.layout === null ? "deck-builder-theme" : undefined}>
              <span className="deck-number" aria-hidden />
              <button type="button" className="deck-thumb" aria-current={at === picked ? "true" : undefined} aria-label={item.name || item.theme} title={item.name || item.theme}
                onClick={() => setPicked(at)}>
                {thumbnail(item.index)}
              </button>
            </li>
          ))}
        </ol>
      </aside>
      {shown && <Large key={shown.index} drawer={drawer} index={shown.index} />}
    </>
  );
}
