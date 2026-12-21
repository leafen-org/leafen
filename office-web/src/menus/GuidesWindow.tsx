// A presentation's View › Guides › Edit guides, as the original's window:
// the guides from the slide's top left, the vertical ones and the
// horizontal ones each on a tab, each at its place in centimetres, taken
// away, and new ones added at the slide's middle; nothing changes till Done.
// (The original's guides have colours; the engine's have none.)
import { useEffect, useState } from "react";
import { TrashIcon } from "@leafen/shared-web/icons";
import { t } from "../i18n";
import "./guides-window.css";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Guide = { vertical: boolean; pos: number; index?: number };

/** Points to a centimetre. */
const perCentimetre = 72 / 2.54;
const shown = (points: number) => String(Math.round((points / perCentimetre) * 100) / 100);

export function GuidesWindow({ engine, ran, onRefused, onClose }: {
  engine: Engine;
  ran: () => void;
  /** Says why the engine wouldn't do what was pressed for. */
  onRefused: (error: unknown) => void;
  onClose: () => void;
}) {
  const [vertical, setVertical] = useState(true);
  const [guides, setGuides] = useState<Guide[] | null>(null);
  const [size, setSize] = useState<[number, number]>([960, 540]);
  useEffect(() => {
    void (async () => {
      const listed = ((await engine("guide.list").catch(() => null)) ?? []) as Guide[];
      const { slideSize } = ((await engine("document.inspect").catch(() => null)) ?? {}) as { slideSize?: { w?: number; h?: number } };
      if (slideSize?.w && slideSize.h) setSize([slideSize.w, slideSize.h]);
      const width = slideSize?.w ?? 960, height = slideSize?.h ?? 540;
      // As the original's: a way with no guide yet shows one at the slide's middle, put in once Done is pressed.
      const pending = [true, false].filter((upright) => !listed.some((guide) => guide.vertical === upright)).map((upright) => ({ vertical: upright, pos: (upright ? width : height) / 2 }));
      setGuides([...listed.map((guide, index) => ({ ...guide, index })), ...pending]);
    })();
  }, [engine]);
  const middle = (upright: boolean) => (upright ? size[0] : size[1]) / 2;
  const shownGuides = (guides ?? []).map((guide, at) => ({ guide, at })).filter(({ guide }) => guide.vertical === vertical);
  const set = (at: number, change: Partial<Guide> | null) =>
    setGuides((before) => (before ?? []).flatMap((guide, n) => (n !== at ? [guide] : change ? [{ ...guide, ...change }] : [])));
  const done = async () => {
    onClose();
    const before = ((await engine("guide.list").catch(() => null)) ?? []) as Guide[];
    const kept = new Set((guides ?? []).flatMap(({ index }) => (index === undefined ? [] : [index])));
    // Those taken away from the last, so the others keep their places; then those moved, then those added.
    for (let index = before.length - 1; index >= 0; index -= 1) if (!kept.has(index)) await engine("guide.delete", { index }).catch(onRefused);
    const left = before.map((_, index) => index).filter((index) => kept.has(index));
    for (const guide of guides ?? []) {
      if (guide.index === undefined) await engine("guide.add", { vertical: guide.vertical, pos: guide.pos }).catch(onRefused);
      else if (guide.pos !== before[guide.index]?.pos) await engine("guide.move", { index: left.indexOf(guide.index), pos: guide.pos }).catch(onRefused);
    }
    await engine("view.guides", { on: true }).catch(() => undefined);
    ran();
  };
  return (
    <div className="scrim">
      <div className="dialog guides-window" role="dialog" aria-modal="true" aria-labelledby="guides-title" onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <h2 id="guides-title">{t("guides.title")}</h2>
        <p className="guides-note">{t("guides.origin")}</p>
        <div className="guides-tabs" role="tablist">
          {[true, false].map((upright) => (
            <button key={String(upright)} type="button" role="tab" aria-selected={vertical === upright} onClick={() => setVertical(upright)}>
              {t(upright ? "guides.vertical" : "guides.horizontal")}
            </button>
          ))}
        </div>
        <div className="guides-list">
          {shownGuides.map(({ guide, at }, n) => (
            <div key={at} className="guides-row">
              <span>{t("guides.guide", { n: n + 1 })}</span>
              <label className="guides-place">
                <input type="number" step="0.01" min={0} aria-label={t("guides.guide", { n: n + 1 })} value={shown(guide.pos)}
                  onChange={(event) => set(at, { pos: Math.max(0, Number(event.target.value) || 0) * perCentimetre })} />
                <span>cm</span>
              </label>
              <button type="button" className="round small" aria-label={t("guides.delete")} title={t("guides.delete")} onClick={() => set(at, null)}><TrashIcon size={18} /></button>
            </div>
          ))}
          <button type="button" className="guides-add" onClick={() => setGuides([...(guides ?? []), { vertical, pos: middle(vertical) }])}>+ {t("guides.add")}</button>
        </div>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="button" className="pill primary" onClick={() => void done()}>{t("guides.done")}</button>
        </div>
      </div>
    </div>
  );
}
