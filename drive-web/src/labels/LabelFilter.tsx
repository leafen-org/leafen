// Searching by label: the chip over what a search found, with the labels to
// choose from and what their fields say, and the advanced search's row.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { t } from "../i18n";
import { Icon } from "../icons";
import type { LabelAsk } from "./asks";
import { LabelConditions } from "./LabelConditions";
import { LabelPicker } from "./LabelPicker";
import { useLabels, type Label } from "./labelsApi";
import "./labelSearch.css";

const askedOf = (asks: LabelAsk[], label: Label) => asks.find((ask) => ask.label === label.id);

/** The Labels chip, where the organization has labels; asked: what it picked itself — what the advanced search asked it neither picks nor shows. */
export function LabelFilter({ asked, onChange }: { asked: LabelAsk[]; onChange: (asked: LabelAsk[]) => void }) {
  const labels = useLabels();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (event: MouseEvent) => event.target instanceof Element && !box.current?.contains(event.target) && !event.target.closest(".label-pick-list") && setOpen(false);
    window.addEventListener("mousedown", away, true);
    return () => window.removeEventListener("mousedown", away, true);
  }, [open]);
  if (!labels?.length) return null;
  const named = asked.flatMap((ask) => labels.filter((label) => label.id === ask.label));
  return (
    <span className="label-filter" ref={box} onKeyDown={(event) => event.key === "Escape" && open && (event.stopPropagation(), setOpen(false))}>
      <button className={`chip${named.length ? " on" : ""}`} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}>
        {named.length ? [named[0].properties.title, named.length > 1 && `+${named.length - 1}`].filter(Boolean).join(" ") : t("labels.title")} <Icon name="drop" size={18} />
      </button>
      {open && <FilterPanel labels={labels} asked={asked} onClose={() => setOpen(false)} onApply={(next) => (setOpen(false), onChange(next))} />}
    </span>
  );
}

function FilterPanel({ labels, asked, onClose, onApply }: {
  labels: Label[]; asked: LabelAsk[]; onClose: () => void; onApply: (asked: LabelAsk[]) => void;
}) {
  const [asks, setAsks] = useState(asked);
  const [text, setText] = useState("");
  const [at, setAt] = useState(asked[0]?.label ?? "");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => input.current?.focus(), []);
  const wanted = text.trim().toLowerCase();
  const shown = labels.filter((label) => label.properties.title.toLowerCase().includes(wanted));
  // The label whose fields the panel's far side asks of, there once one is picked: the one last picked.
  const current = shown.find((label) => label.id === at && askedOf(asks, label));
  const turn = (label: Label) => {
    const on = askedOf(asks, label);
    setAsks(on ? asks.filter((ask) => ask !== on) : [...asks, { label: label.id, fields: [] }]);
    setAt(on ? "" : label.id);
    // The keyboard goes on to what its fields say.
    if (!on) window.requestAnimationFrame(() => panel.current?.querySelector<HTMLElement>(".label-panel-fields select")?.focus());
  };
  const wide = Boolean(current);
  const changed = JSON.stringify(asks) !== JSON.stringify(asked);
  // Under the chip from its start; with no room on from there, ending where the chip does.
  const panel = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<{ insetInlineStart: number; top: number } | undefined>();
  useLayoutEffect(() => {
    const follow = () => {
      const chip = panel.current?.parentElement?.getBoundingClientRect();
      if (!chip || !panel.current) return;
      const { start, end } = sidesOf(chip), width = panel.current.offsetWidth;
      setPlace({ insetInlineStart: Math.max(8, Math.min(start + width <= window.innerWidth - 16 ? start : end - width, window.innerWidth - 8 - width)), top: chip.bottom });
    };
    follow();
    window.addEventListener("scroll", follow, true);
    window.addEventListener("resize", follow);
    return () => {
      window.removeEventListener("scroll", follow, true);
      window.removeEventListener("resize", follow);
    };
  }, [wide]);
  return (
    <div className={`label-panel${wide ? " wide" : ""}`} ref={panel} style={place} role="dialog" aria-label={t("labels.filter")}>
      <div className="label-panel-labels">
        <label className="label-panel-find">
          <Icon name="search" size={24} />
          <input ref={input} value={text} placeholder={t("labels.search")} aria-label={t("labels.search")} onChange={(event) => setText(event.target.value)} />
        </label>
        <div className="label-panel-list">
          {shown
            .map((label) => {
              const on = askedOf(asks, label);
              return (
                <div key={label.id} className={`label-panel-row${current === label ? " current" : ""}`}>
                  <label>
                    <input type="checkbox" checked={Boolean(on)} onChange={() => turn(label)} />
                    <span>{label.properties.title}</span>
                  </label>
                  {on && label.fields.length > 0 && (
                    <button className="label-panel-count" aria-pressed={current === label} onClick={() => setAt(label.id)}>
                      {t("labels.fieldsAsked", { count: on.fields.filter((field) => field.field).length, most: label.fields.length })} <Icon name="right" size={16} />
                    </button>
                  )}
                </div>
              );
            })}
        </div>
      </div>
      {current && (
        <div className="label-panel-fields">
          <LabelConditions
            key={current.id}
            label={current}
            asks={askedOf(asks, current)?.fields ?? []}
            onChange={(fields) => setAsks(asks.map((ask) => (ask.label === current.id ? { ...ask, fields } : ask)))}
          />
        </div>
      )}
      <div className="label-panel-foot">
        <button className="text-button" disabled={!asks.length} onClick={() => (setAsks([]), setAt(""))}>
          {t("labels.clearAll")}
        </button>
        <span className="grow" />
        <button className="text-button" onClick={onClose}>
          {t("dialog.cancel")}
        </button>
        <button className="text-button" disabled={!changed} onClick={() => onApply(asks)}>
          {t("labels.applyButton")}
        </button>
      </div>
    </div>
  );
}

/** The advanced search's labels: each with what its fields say, and the way to another. */
export function LabelSearch({ asked, onChange }: { asked: LabelAsk[]; onChange: (asked: LabelAsk[]) => void }) {
  const labels = useLabels() ?? [];
  const [adding, setAdding] = useState(false);
  const left = labels.filter((label) => !askedOf(asked, label));
  const more = useRef<HTMLButtonElement>(null);
  // A label picked, or let go, the keyboard waits on the way to another: with none asked, the box to search one in.
  const count = useRef(asked.length);
  useLayoutEffect(() => {
    if (asked.length === count.current) return;
    count.current = asked.length;
    (more.current?.disabled ? more.current.parentElement?.querySelector<HTMLElement>(".label-picker input") : more.current)?.focus({ preventScroll: true });
  }, [asked.length]);
  return (
    <div className="label-search">
      {asked.map((ask) => {
        const label = labels.find((each) => each.id === ask.label);
        if (!label) return null;
        return (
          <div key={ask.label}>
            <span className="label-search-head">
              <Icon name="tag" size={20} />
              <span>{label.properties.title}</span>
              <button type="button" className="icon-button small" aria-label={t("labels.drop", { name: label.properties.title })} onClick={() => onChange(asked.filter((each) => each !== ask))}>
                <Icon name="close" size={18} />
              </button>
            </span>
            {label.fields.length > 0 && <LabelConditions inLine label={label} asks={ask.fields} onChange={(fields) => onChange(asked.map((each) => (each === ask ? { ...ask, fields } : each)))} />}
          </div>
        );
      })}
      {(adding || !asked.length) && (
        <LabelPicker labels={left} title="labels.all" stands="field" start={adding} onPick={(label) => (setAdding(false), onChange([...asked, { label: label.id, fields: [] }]))} />
      )}
      <button ref={more} type="button" className="text-button label-search-add" disabled={adding || !asked.length} onClick={() => setAdding(true)}>
        {t("labels.addLabel")}
      </button>
    </div>
  );
}
