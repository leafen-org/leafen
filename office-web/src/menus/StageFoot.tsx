// What stands along the editor's foot, the engines' own status bars being cut away under it (menubar.css
// `--cut-end`): in a presentation, under the slides down the side, the grid view's button; in a workbook, at the
// sheet tabs' end, what the cells chosen sum to, its list naming the average, the least, the most and the counts.
// Each stands over the engine's canvas, in its stage, while the page's bar stands over it (useMenus: the toolbar's
// part). Beside the grid view a button folds the slides down the side away and back, the slide taking their room
// (the engine's view.thumbnails, craft-patches/deckcraft/0004); the grid of slides has no such button, and a
// master being edited neither: the theme builder has its band over the slide (ThemeBand.tsx). The engine lays its slides
// and its tabs from the left in every language, and these stand as it does.
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { CaretLeftIcon, CaretRightIcon, GridIcon } from "@leafen/shared-web/icons";
import { sidesOf } from "@leafen/shared-web/readingSides";
import type { Kind } from "../engine";
import { t, type MessageKey } from "../i18n";
import { Lines } from "./Lines";
import "./stage-foot.css";
import { ThemeBand } from "./ThemeBand";
import type { Do, Here, Line, Page } from "./types";

/** What the engine says of the cells chosen (its selection.stats). */
type Stats = { count?: number; numeric?: number; sum?: number; min?: number | null; max?: number | null; average?: number | null };
type Stat = "sum" | "average" | "min" | "max" | "count" | "numeric";
const stats: Stat[] = ["sum", "average", "min", "max", "count", "numeric"];

/** A number as the screen's language writes one, its grouping with it, and no more places than it has. */
const written = (value: number) => new Intl.NumberFormat(document.documentElement.lang || undefined, { maximumFractionDigits: 10 }).format(value);

/** The stat's value, written; null where the cells chosen have none (no number, no average). */
function valueOf(stat: Stat, of: Stats): string | null {
  const count = of.count ?? 0, numeric = of.numeric ?? 0;
  if (stat === "count") return count > 0 ? written(count) : null;
  if (stat === "numeric") return count > 0 ? written(numeric) : null;
  if (!numeric) return null;
  const value = stat === "sum" ? of.sum : stat === "average" ? of.average : stat === "min" ? of.min : of.max;
  return typeof value === "number" && Number.isFinite(value) ? written(value) : null;
}

export function StageFoot({ kind, here, page, onDo }: { kind: Kind; here: Here; page: Page; onDo: (act: Do) => void }) {
  const [stage, setStage] = useState<HTMLElement | null>(null);
  useEffect(() => setStage(document.querySelector<HTMLElement>(".office-stage")), []);
  if (!stage) return null;
  // The theme builder has neither of the slides' buttons, and its band over the slide instead.
  if (kind === "pptx") return createPortal(here.view.master === true ? <ThemeBand stage={stage} here={here} onDo={onDo} /> : <SlidesFoot here={here} onDo={onDo} />, stage);
  if (kind === "xlsx") return createPortal(<SumChip here={here} page={page} onDo={onDo} />, stage);
  return null;
}

/** Under the slides down the side: the grid view, on and off, and the slides folded away and back. */
function SlidesFoot({ here, onDo }: { here: Here; onDo: (act: Do) => void }) {
  const seenSorter = here.view.view === "sorter";
  const seenFolded = here.view.thumbsHidden === true;
  // Pressed, a button shows its new state on the next frame; the engine's own word takes over once it changes.
  const [said, setSaid] = useState<{ sorter?: boolean; folded?: boolean }>({});
  useEffect(() => setSaid({}), [seenSorter, seenFolded]);
  const sorter = said.sorter ?? seenSorter;
  const folded = said.folded ?? seenFolded;
  const width = typeof here.view.thumbsWidth === "number" ? here.view.thumbsWidth : 236;
  const fold = t(folded ? "slides.showFilmstrip" : "slides.hideFilmstrip");
  return (
    // Pressed, they leave the keys with the slide, as the toolbar's do (ToolBar.tsx).
    <div dir="ltr" className={`slides-foot${sorter ? " sorter" : ""}${folded ? " folded" : ""}`} style={folded || sorter ? undefined : { inlineSize: `${Math.round(width)}px` }}
      onPointerDown={(event) => event.preventDefault()}>
      <button type="button" className="round small sorter-toggle" aria-pressed={sorter} aria-label={t("slides.sorter")} title={t("slides.sorter")}
        onClick={() => { setSaid({ ...said, sorter: !sorter }); onDo((doing) => doing.run(sorter ? "view.normal" : "view.sorter")); }}>
        <GridIcon size={20} />
      </button>
      {!sorter && (
        <button type="button" className="round small" aria-pressed={!folded} aria-label={fold} title={fold}
          onClick={() => { setSaid({ ...said, folded: !folded }); onDo((doing) => doing.run("view.thumbnails", { on: folded })); }}>
          {folded ? <CaretRightIcon size={18} /> : <CaretLeftIcon size={18} />}
        </button>
      )}
    </div>
  );
}

/** At the sheet tabs' end, while more than one cell is chosen: one figure of them, and the list of the others. */
function SumChip({ here, page, onDo }: { here: Here; page: Page; onDo: (act: Do) => void }) {
  const [chosen, setChosen] = useState<Stat>("sum");
  const [open, setOpen] = useState<{ start: number; top: number } | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const of = (here.view.stats ?? null) as Stats | null;
  // A cell alone, or one being typed in, shows none, as nothing chosen sums to anything.
  if (!of || here.view.oneCell || (of.count ?? 0) + (of.numeric ?? 0) === 0 || here.boxed) return null;
  // Where there is no number, the count stands for the sum.
  const shown = valueOf(chosen, of) !== null ? chosen : valueOf("sum", of) !== null ? "sum" : "count";
  const value = valueOf(shown, of);
  if (value === null) return null;
  const lines: Line[] = stats.flatMap((stat) => {
    const figure = valueOf(stat, of);
    return figure === null ? [] : [{ label: "menu.item" as MessageKey, text: t(`sum.${stat}` as MessageKey, { value: figure }), on: () => stat === shown, do: () => setChosen(stat) }];
  });
  return (
    <>
      <button ref={button} type="button" className="sum-chip" aria-haspopup="menu" aria-expanded={Boolean(open)}
        onClick={() => {
          const at = button.current?.getBoundingClientRect();
          setOpen(open || !at ? null : { start: sidesOf(at).start, top: at.bottom });
        }}>
        {t(`sum.${shown}` as MessageKey, { value })}
        <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden><path d="M2 3.5 5 6.5l3-3" fill="none" stroke="currentColor" strokeWidth="1.5" /></svg>
      </button>
      {open && <Lines lines={lines} here={here} page={page} at={open} label={t("sum.list")} onDo={onDo} onClose={() => setOpen(null)} />}
    </>
  );
}
