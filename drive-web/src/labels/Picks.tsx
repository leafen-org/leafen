// The outlined boxes a label's fields are filled in with: the field's name
// in the box until it has something, then on its edge; a list to pick from
// that opens under it, what is picked of several as chips.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";

export function OutlinedBox({ label, plain = false, required = false, missing = false, filled, icon, onClear, hint, count, children }: {
  label: string; /** The name only while there is nothing in the box. */ plain?: boolean; required?: boolean; missing?: boolean; filled: boolean; icon?: IconName; onClear?: () => void; hint?: string; count?: string; children: ReactNode;
}) {
  return (
    <div className={`label-box${filled ? " filled" : ""}${missing ? " missing" : ""}${plain ? " plain" : ""}`}>
      <div
        className="label-box-edge"
        onMouseDown={(event) => {
          // A press beside the input is a press on it.
          if (event.target instanceof Element && event.target.closest("input, button, [role=option]")) return;
          event.preventDefault();
          event.currentTarget.querySelector<HTMLElement>("input, button")?.focus();
        }}
      >
        <span className="label-box-name" aria-hidden>
          {label}
          {required && "*"}
        </span>
        {children}
        {onClear ? (
          <button type="button" className="icon-button small" aria-label={t("labels.clear", { name: label })} onClick={onClear}>
            <Icon name="close" size={18} />
          </button>
        ) : (
          icon && (
            <span className="label-box-icon" aria-hidden>
              <Icon name={icon} size={20} />
            </span>
          )
        )}
      </div>
      {(hint || count) && (
        <span className="label-box-foot">
          <span>{hint}</span>
          <span>{count}</span>
        </span>
      )}
    </div>
  );
}

/** Where a list opened from a box stands, over the window the box is in: under it, or over it where there is no room under; `again` places it anew as the box grows. */
export function usePlaceUnder(boxOf: () => Element | null | undefined, open: boolean, again?: unknown): CSSProperties | undefined {
  const [place, setPlace] = useState<CSSProperties>();
  const box = useRef(boxOf);
  box.current = boxOf;
  useLayoutEffect(() => {
    if (!open) return setPlace(undefined);
    const follow = () => {
      const edge = box.current()?.getBoundingClientRect();
      if (!edge) return;
      const under = window.innerHeight - edge.bottom - 16;
      const side = under < 180 && edge.top > under ? { bottom: window.innerHeight - edge.top + 2, maxHeight: Math.min(264, edge.top - 16) } : { top: edge.bottom + 2, maxHeight: Math.min(264, under) };
      setPlace({ insetInlineStart: sidesOf(edge).start, width: edge.width, ...side });
    };
    follow();
    window.addEventListener("scroll", follow, true);
    window.addEventListener("resize", follow);
    return () => {
      window.removeEventListener("scroll", follow, true);
      window.removeEventListener("resize", follow);
    };
  }, [open, again]);
  return place;
}

export type Pick = { id: string; name: string; note?: string; shown?: ReactNode; /** A picture before the name in the list. */ face?: ReactNode };

/** The empty line of a list one of which may be picked, or none. */
const EMPTY: Pick = { id: "", name: "\u00a0" };

/**
 * A list to pick one of, or several up to `most`: typed at to narrow it,
 * gone through with the arrows. `options` are what it offers for what is
 * typed; `picked` what is picked, by `options`' IDs. A list of `none` begins
 * with an empty line that picks nothing, and has no other way to empty the box.
 */
export function PickBox({ label, plain, required, missing, options, picked, most, counted = most > 1, icon = "down", none = false, hint, onPick, onDrop, onClear, text, setText, chip }: {
  label: string; plain?: boolean; required?: boolean; missing?: boolean; options: Pick[]; picked: Pick[]; most: number; counted?: boolean; icon?: IconName; none?: boolean; hint?: string;
  onPick: (id: string) => void; onDrop: (id: string) => void; onClear: () => void;
  /** What is typed, where the options are looked up by it; else the list narrows itself. */
  text?: string; setText?: (text: string) => void;
  chip?: (pick: Pick) => ReactNode;
}) {
  const [own, setOwn] = useState("");
  const typed = text ?? own;
  const write = setText ?? setOwn;
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const place = usePlaceUnder(() => box.current?.querySelector(".label-box-edge"), open, picked.length);
  const many = most > 1;
  const full = picked.length >= most;
  const asked = typed.trim().toLowerCase();
  const found = options.filter((option) => (!many || !picked.some((one) => one.id === option.id)) && (setText || !asked || option.name.toLowerCase().includes(asked)));
  const offered = none && !asked ? [EMPTY, ...found] : found;
  // It opens at what is picked, of a list that shows it.
  useEffect(() => setAt(typed || many ? 0 : Math.max(0, offered.findIndex((option) => option.id === picked[0]?.id))), [typed, open]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    list.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" });
  }, [at, open]);
  const pick = (id: string) => {
    if (id === EMPTY.id) onClear();
    else onPick(id);
    write("");
    if (!many || picked.length + 1 >= most) setOpen(false);
  };
  const key = (event: KeyboardEvent) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) return setOpen(true);
      setAt((now) => (offered.length ? (now + (event.key === "ArrowDown" ? 1 : -1) + offered.length) % offered.length : 0));
    } else if (event.key === "Enter" && open && offered[at]) {
      event.preventDefault();
      pick(offered[at].id);
    } else if (event.key === "Escape" && open) {
      // Closes the list alone, not the dialog it is in.
      event.preventDefault();
      event.stopPropagation();
      setOpen(false);
    } else if (event.key === "Tab") setOpen(false);
    else if (event.key === "Backspace" && !typed && picked.length) onDrop(picked[picked.length - 1].id);
  };
  const single = !many && picked[0];
  return (
    <div className="label-pick" ref={box} onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && (setOpen(false), write(""))}>
      <OutlinedBox
        label={label}
        plain={plain}
        required={required}
        missing={missing}
        filled={picked.length > 0 || typed !== ""}
        icon={picked.length && !none ? undefined : icon}
        onClear={picked.length && !none ? onClear : undefined}
        hint={hint ?? (counted && full ? t("labels.full") : undefined)}
        count={counted ? [picked.length, most].join(chip ? " / " : "/") : undefined}
      >
        <span className="label-pick-line">
          {many || chip
            ? picked.map((one) => (
                <span key={one.id} className="label-pick-chip">
                  {chip ? chip(one) : one.name}
                  <button type="button" aria-label={t("labels.drop", { name: one.name })} onClick={() => onDrop(one.id)}>
                    <Icon name="close" size={14} />
                  </button>
                </span>
              ))
            : single && !typed && <span className="label-pick-one">{single.shown ?? single.name}</span>}
          <input
            ref={input}
            role="combobox"
            aria-label={label}
            aria-expanded={open}
            aria-autocomplete="list"
            aria-required={required}
            readOnly={full && (many || Boolean(chip))}
            value={typed}
            onChange={(event) => (write(event.target.value), setOpen(true))}
            onMouseDown={() => !(full && (many || chip)) && setOpen((now) => !now)}
            onKeyDown={key}
          />
        </span>
      </OutlinedBox>
      {open && place && offered.length > 0 && createPortal(
        <div className="label-pick-list" role="listbox" aria-label={label} ref={list} style={place} onMouseDown={(event) => event.preventDefault()}>
          {offered.map((option, index) => (
            <div
              key={option.id}
              role="option"
              aria-selected={option === EMPTY ? !picked.length : picked.some((one) => one.id === option.id)}
              aria-label={option === EMPTY ? t("labels.notSet") : undefined}
              className={`label-pick-option${option.face ? " faced" : ""}${index === at ? " on" : ""}`}
              onMouseMove={() => setAt(index)}
              onClick={() => pick(option.id)}
            >
              {option.face}
              <span>{option.shown ?? option.name}</span>
              {option.note && <span className="label-pick-note" data-own-words>{option.note}</span>}
            </div>
          ))}
        </div>,
        box.current?.closest(".scrim") ?? document.body,
      )}
    </div>
  );
}
