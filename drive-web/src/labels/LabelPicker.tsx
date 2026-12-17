// The search box labels are picked with, its list open under it.
import { useEffect, useRef, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import type { Label } from "./labelsApi";

/**
 * folds: the list hangs over what is below and Escape folds it alone, the box staying, as the original's window that
 * applies a label; typing, a click or the down arrow in the box opens it again.
 */
export function LabelPicker({ labels, title = "labels.canApply", onPick, onLeave, folds = false }: {
  labels: Label[]; title?: MessageKey; onPick: (label: Label) => void; onLeave?: () => void; folds?: boolean;
}) {
  const [text, setText] = useState("");
  const [at, setAt] = useState(0);
  const [open, setOpen] = useState(true);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const asked = text.trim().toLowerCase();
  const found = labels.filter((label) => label.properties.title.toLowerCase().includes(asked));
  useEffect(() => input.current?.focus(), []);
  useEffect(() => setAt(0), [text]);
  useEffect(() => {
    list.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" });
  }, [at]);
  return (
    <div className={`label-picker${folds ? " folds" : ""}`} onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && onLeave?.()}>
      <span className="label-picker-box">
        <Icon name="search" size={folds ? 24 : 20} />
        <input
          ref={input}
          role="combobox"
          aria-expanded={open}
          aria-label={t("labels.search")}
          placeholder={t("labels.search")}
          value={text}
          onChange={(event) => (setText(event.target.value), setOpen(true))}
          onClick={() => setOpen(true)}
          onKeyDown={(event) => {
            const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
            if (!open && by) return event.preventDefault(), setOpen(true);
            if (by && found.length) (event.preventDefault(), setAt((at + by + found.length) % found.length));
            if (event.key === "Enter" && open && found[at]) (event.preventDefault(), onPick(found[at]));
            if (event.key === "Escape" && folds && open) (event.stopPropagation(), setOpen(false));
            else if (event.key === "Escape" && onLeave) (event.stopPropagation(), onLeave());
          }}
        />
      </span>
      {open && <div className="label-picker-list" role="listbox" aria-label={t(title)} ref={list} onMouseDown={(event) => event.preventDefault()}>
        <span className="label-picker-title">{t(found.length ? title : "labels.none")}</span>
        {found.map((label, index) => (
          <div key={label.id} role="option" aria-selected={index === at} className={`label-picker-option${index === at ? " on" : ""}`} onMouseMove={() => setAt(index)} onClick={() => onPick(label)}>
            <Icon name="tag" size={20} />
            <span className="label-title">{label.properties.title}</span>
          </div>
        ))}
      </div>}
    </div>
  );
}
