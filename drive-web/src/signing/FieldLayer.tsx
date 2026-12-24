// The fields on a PDF's pages. While they are being placed each can be moved,
// sized, given to another signer and taken away; on a request they show what
// each signer has signed, or that they haven't yet.
import { useEffect, useRef, useState, type PointerEvent as Press } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { PickButton, useEscape } from "../share/parts";
import { MarkShown, Words } from "./MarkShown";
import { colourOf, type Places, type Rect, type Signature, type SignField } from "./signatures";
import type { PageBox } from "./usePageBoxes";

export const fieldIcon = { signature: "signature", initials: "initials", name: "person", text: "textField", date: "date" } as const;

const placeOf = (box: PageBox, rect: Rect) => ({ left: box.left + rect.x * box.width, top: box.top + rect.y * box.height, width: rect.w * box.width, height: rect.h * box.height });

const edges = ["nw", "n", "ne", "e", "se", "s", "sw", "w"] as const;
/** A text's height goes by the size of its words: it is pulled wider alone. */
const edgesOf = (field: SignField) => (field.type === "text" ? (["e", "w"] as const) : edges);

/** A page is taken to be as wide as A4, in points, for a size given in them. */
const pointsAcross = 595;

/** A text's place for words of a size: a line of them and the room round it high, standing where it stood. */
function sized(rect: Rect, size: number, box: PageBox): Rect {
  const h = Math.max(16, ((1.19 * size + 10.4) * box.width) / pointsAcross) / box.height;
  return within({ ...rect, y: rect.y + rect.h - h, h }, box);
}

/** A place kept within its page, and no smaller than can be pressed. */
export function within(rect: Rect, box: PageBox): Rect {
  const w = Math.min(1, Math.max(rect.w, 24 / box.width));
  const h = Math.min(1, Math.max(rect.h, 16 / box.height));
  return { x: Math.min(Math.max(rect.x, 0), 1 - w), y: Math.min(Math.max(rect.y, 0), 1 - h), w, h };
}

/** The fields being placed: the one selected has its handles, and what is asked of it once it is pressed or Enter is. */
export function PlacingLayer({ boxes, places, selected, onSelect, onChange, folded, onFold }: {
  boxes: PageBox[]; places: Places; selected: string | null; onSelect: (id: string | null) => void; onChange: (places: Places) => void;
  /** Whether the panel the fields are put from is closed. */ folded: boolean; onFold: (folded: boolean) => void;
}) {
  const [asked, setAsked] = useState<string | null>(null);
  const layer = useRef<HTMLDivElement>(null);
  useEffect(() => setAsked((was) => (was === selected ? was : null)), [selected]);
  const latest = useRef({ places, onChange });
  latest.current = { places, onChange };
  const change = (id: string, next: Partial<SignField>) =>
    latest.current.onChange({ ...latest.current.places, fields: latest.current.places.fields.map((field) => (field.id === id ? { ...field, ...next } : field)) });
  const remove = (id: string) => {
    latest.current.onChange({ ...latest.current.places, fields: latest.current.places.fields.filter((field) => field.id !== id) });
    onSelect(null);
  };
  /** Follows the pointer from a press on a field, or on one of its edges. */
  const follow = (event: Press, field: SignField, box: PageBox, edge = "") => {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    (event.currentTarget as HTMLElement).closest<HTMLElement>(".sign-field")?.focus({ preventScroll: true });
    onSelect(field.id);
    const from = { x: event.clientX, y: event.clientY };
    const { x, y, w, h } = field.rect;
    const move = (now: globalThis.PointerEvent) => {
      const dx = (now.clientX - from.x) / box.width;
      const dy = (now.clientY - from.y) / box.height;
      if (!edge) return change(field.id, { rect: within({ x: x + dx, y: y + dy, w, h }, box) });
      const left = edge.includes("w") ? Math.min(x + dx, x + w - 24 / box.width) : x;
      const top = edge.includes("n") ? Math.min(y + dy, y + h - 16 / box.height) : y;
      const right = edge.includes("e") ? x + w + dx : x + w;
      const bottom = edge.includes("s") ? y + h + dy : y + h;
      change(field.id, { rect: within({ x: left, y: top, w: right - left, h: bottom - top }, box) });
    };
    const stop = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      setAsked(field.id);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
  };
  return (
    <div ref={layer} className="sign-layer">
      {places.fields.map((field) => {
        const box = boxes.find((each) => each.page === field.page);
        if (!box) return null;
        const on = selected === field.id;
        const nudge = (dx: number, dy: number) => change(field.id, { rect: within({ ...field.rect, x: field.rect.x + dx / box.width, y: field.rect.y + dy / box.height }, box) });
        return (
          <div
            key={field.id}
            data-field={field.id}
            className={`sign-field${on ? " on" : ""}`}
            style={{ ...placeOf(box, field.rect), background: colourOf(field.signer) }}
            role="group"
            tabIndex={0}
            aria-label={t("sign.fieldOf", { type: t(`sign.type.${field.type}`), signer: places.signers[field.signer] ?? "" })}
            onPointerDown={(event) => follow(event, field, box)}
            onFocus={() => onSelect(field.id)}
            onKeyDown={(event) => {
              const step = event.shiftKey ? 10 : 1;
              const by = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[event.key];
              if (event.target !== event.currentTarget) return;
              if (by) (event.preventDefault(), event.stopPropagation(), nudge(by[0], by[1]));
              if (event.key === "Enter" || event.key === " ") (event.preventDefault(), event.stopPropagation(), setAsked(field.id));
              if (event.key === "Delete" || event.key === "Backspace") (event.preventDefault(), event.stopPropagation(), remove(field.id));
            }}
          >
            <Icon name={fieldIcon[field.type]} size={16} />
            {field.type === "text" && field.label && <span className="sign-field-label">{field.label}</span>}
            {on && edgesOf(field).map((edge) => <i key={edge} className={`sign-edge ${edge}`} onPointerDown={(event) => follow(event, field, box, edge)} />)}
            {on && asked === field.id && (
              <FieldAsked
                field={field} places={places} folded={folded} onRemove={() => remove(field.id)}
                onChange={(next) => change(field.id, next.fontSize ? { ...next, rect: sized(field.rect, next.fontSize, box) } : next)}
                onFold={() => (onSelect(null), onFold(!folded))}
                onClose={() => (setAsked(null), layer.current?.querySelector<HTMLElement>(`[data-field="${field.id}"]`)?.focus({ preventScroll: true }))}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}

/** What is asked of a field: whose it is, a text's hint and size, the panel closed or opened, and the field taken away. */
function FieldAsked({ field, places, folded, onChange, onRemove, onFold, onClose }: {
  field: SignField; places: Places; folded: boolean; onChange: (next: Partial<SignField>) => void; onRemove: () => void; onFold: () => void; onClose: () => void;
}) {
  useEscape(onClose);
  // A field past the middle of its page has it by the field's other end, on the page still.
  const end = field.rect.x + field.rect.w / 2 > 0.5;
  return (
    <div className={`sign-of${end ? " end" : ""}`} onPointerDown={(event) => event.stopPropagation()} onKeyDown={(event) => event.stopPropagation()}>
      <span className="sign-of-title">{t("sign.assignee")}</span>
      <PickButton
        name={t("sign.assignee")}
        className="boxed"
        start
        label={<SignerName places={places} signer={field.signer} />}
        picks={places.signers.map((_, signer) => ({ label: <SignerName places={places} signer={signer} />, choice: true, checked: signer === field.signer, onPick: () => onChange({ signer }) }))}
      />
      {field.type === "text" && (
        <div className="sign-text-of">
          <input className="text-field" placeholder={t("sign.textHint")} aria-label={t("sign.textHint")} maxLength={200} value={field.label ?? ""} onChange={(event) => onChange({ label: event.target.value })} />
          <FontSize value={field.fontSize ?? 11} onChange={(fontSize) => onChange({ fontSize })} />
        </div>
      )}
      <div className="sign-does">
        <button onClick={onFold}>
          <Icon name="sidePane" size={24} /> {t(folded ? "sign.openPanel" : "sign.closePanel")}
        </button>
        <button onClick={onRemove}>
          <Icon name="trash" size={24} /> {t("sign.removeField")}
        </button>
      </div>
    </div>
  );
}

function FontSize({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  return (
    <span className="sign-size" role="group" aria-label={t("sign.fontSize")}>
      <button aria-label={t("sign.smaller")} disabled={value <= 6} onClick={() => onChange(value - 1)}>−</button>
      <input
        inputMode="numeric" aria-label={t("sign.fontSize")} value={value} onBlur={() => value < 6 && onChange(6)}
        onChange={(event) => onChange(Math.min(72, Math.max(1, Number(event.target.value.replace(/\D/gu, "")) || 1)))}
      />
      <button aria-label={t("sign.larger")} disabled={value >= 72} onClick={() => onChange(value + 1)}>+</button>
    </span>
  );
}

export function SignerName({ places, signer }: { places: Places; signer: number }) {
  return (
    <span className="signer-name">
      <i style={{ background: colourOf(signer) }} />
      <span>{places.signers[signer]}</span>
    </span>
  );
}

/** A request's fields as they stand: what is signed, and what waits. The signed PDF has them in it. */
export function SignedLayer({ boxes, signature }: { boxes: PageBox[]; signature: Signature }) {
  if (signature.status === "NONE" || signature.status === "COMPLETED") return null;
  return (
    <div className="sign-layer" aria-hidden>
      {signature.places.fields.map((field) => {
        const box = boxes.find((each) => each.page === field.page);
        const signer = signature.signers?.[field.signer];
        if (!box || !signer) return null;
        const signed = signer.status === "SIGNED" ? signer.signed : undefined;
        return (
          <div key={field.id} className={`sign-field shown${signed ? " signed" : ""}`} style={{ ...placeOf(box, field.rect), background: signed ? undefined : colourOf(field.signer) }}>
            {signed ? <Given field={field} name={signer.name ?? ""} signed={signed} box={box} /> : <Icon name={fieldIcon[field.type]} size={18} />}
          </div>
        );
      })}
    </div>
  );
}

export function Given({ field, name, signed, box }: { field: SignField; name: string; signed: NonNullable<NonNullable<Signature["signers"]>[number]["signed"]>; box: PageBox }) {
  if (field.type === "signature" && signed.signature) return <MarkShown mark={signed.signature} />;
  if (field.type === "initials" && signed.initials) return <MarkShown mark={signed.initials} />;
  if (field.type === "name") return <Words text={name} />;
  if (field.type === "date") return <Words text={signed.date ?? ""} />;
  if (field.type === "text") return <Words text={signed.texts?.[field.id] ?? ""} size={((field.fontSize ?? 11) * box.width) / pointsAcross} />;
  return null;
}

/** Lets a press outside the fields and what belongs to them leave them. */
export function useLeaving(on: boolean, leave: () => void): void {
  const latest = useRef(leave);
  latest.current = leave;
  useEffect(() => {
    if (!on) return;
    const away = (event: globalThis.PointerEvent) => {
      if (event.target instanceof Element && !event.target.closest(".sign-field, .sign-panel, .menu-layer, .picks, .scrim")) latest.current();
    };
    window.addEventListener("pointerdown", away, true);
    return () => window.removeEventListener("pointerdown", away, true);
  }, [on]);
}
