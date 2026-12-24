// What the sharing windows are built of: the window itself, a field with its
// label on its border, a menu that opens under a button, a question over the
// window, and how people and groups are drawn in their rows.
import { useEffect, useLayoutEffect, useRef, useState, type MouseEventHandler, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";
import type { Permission } from "../api";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { initials } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { guideUrl, openOutside } from "../shell/guide";
import { useDrive } from "../state";

/** Closes what is open on Escape, the last opened first. */
const closers: (() => void)[] = [];
export function useEscape(close: () => void): void {
  const latest = useRef(close);
  latest.current = close;
  useEffect(() => {
    const mine = () => latest.current();
    closers.push(mine);
    if (closers.length === 1) window.addEventListener("keydown", escape, true);
    return () => {
      closers.splice(closers.indexOf(mine), 1);
      if (!closers.length) window.removeEventListener("keydown", escape, true);
    };
  }, []);
}
function escape(event: KeyboardEvent) {
  if (event.key !== "Escape") return;
  event.stopPropagation();
  closers.at(-1)?.();
}

type WindowProps = {
  title: string;
  /** Goes back a page; a window's first page has none. */
  onBack?: () => void;
  /** The window's settings, behind its gear. */
  onSettings?: () => void;
  /** Words under the title. */
  lead?: ReactNode;
  children: ReactNode;
  /** A note that stays over the foot's buttons. */
  note?: ReactNode;
  /** What starts the foot, before the window's settings and help: copying the link, where the window has it there. */
  footStart?: ReactNode;
  /** What ends the foot: leaving the window, and doing what it is for. */
  foot?: ReactNode;
  /** The request windows are narrower, and those that show pictures wider. */
  narrow?: boolean;
  wide?: boolean;
  /** A change being saved: a bar runs along the top. */
  busy?: boolean;
  /** What Escape or a click outside does instead of closing, as when changes wait unsaved. */
  onClose?: () => void;
  /** Its help though it has no settings, as a shared drive's settings window has. */
  help?: boolean;
  /** What takes the keyboard as it opens, in place of its first field: the way back, or the window itself. */
  start?: "back" | "window";
};

/**
 * A sharing window: its head stays, what is under it scrolls, and its foot stays with a line over it once something is
 * hidden. What it is about comes first; its settings and its help, seldom needed, are at the foot before what ends it.
 */
export function ShareWindow({ title, onBack, onSettings, lead, children, note, footStart, foot, narrow = false, wide = false, busy = false, onClose, help = false, start }: WindowProps) {
  const { closeDialog } = useDrive();
  const close = onClose ?? closeDialog;
  useEscape(close);
  const keyboard = useDialogKeyboard(start && (start === "back" ? ".share-back" : ""));
  const body = useRef<HTMLDivElement>(null);
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const box = body.current;
    if (!box) return;
    const measure = () => setCut(box.scrollHeight > box.clientHeight + 1);
    const watch = new ResizeObserver(measure);
    watch.observe(box);
    for (const child of box.children) watch.observe(child);
    measure();
    return () => watch.disconnect();
  }, [children]);
  return (
    <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && close()}>
      <div className={`share-window${narrow ? " narrow" : wide ? " wide" : ""}${cut ? " cut" : ""}`} aria-busy={busy || undefined} {...keyboard}>
        {busy && <div className="share-progress" aria-hidden />}
        <header className="share-top">
          {onBack && (
            <button className="icon-button share-back" aria-label={t("share.back")} onClick={onBack}>
              <Icon name="back" size={24} />
            </button>
          )}
          <h2 className="share-title dialog-title">{title}</h2>
        </header>
        {lead}
        <div className="share-body" ref={body}>{children}</div>
        <div className="share-end">
          {note}
          {(foot || footStart || onSettings || help) && (
            <footer className="share-foot">
              {footStart}
              {onSettings && (
                <button className="icon-button" aria-label={t("share.settings")} data-tip={t("share.settings")} onClick={onSettings}>
                  <Icon name="settings" size={20} />
                </button>
              )}
              {/* Leafen's own chapter on sharing. */}
              {(onSettings || help) && (
                <button className="icon-button" aria-label={t("help.help")} data-tip={t("help.help")} onClick={() => openOutside(guideUrl("sharing"))}>
                  <Icon name="help" size={20} />
                </button>
              )}
              <span className="grow" />
              {foot}
            </footer>
          )}
        </div>
      </div>
    </div>
  );
}

/** Asked before a window with changes unsaved closes: its question alone, Discard lit. */
export function Discard({ onYes, onNo }: { onYes: () => void; onNo: () => void }) {
  useEscape(onNo);
  const keyboard = useDialogKeyboard();
  return (
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && onNo()}>
      <div className="share-confirm share-discard" {...keyboard} role="alertdialog" aria-label={t("share.discardTitle")}>
        <h2 className="dialog-title">{t("share.discardTitle")}</h2>
        <div className="share-confirm-foot dialog-actions">
          <button className="text-button" onClick={onNo}>{t("share.cancel")}</button>
          <button className="text-button tonal" autoFocus onClick={onYes}>{t("share.discard")}</button>
        </div>
      </div>
    </div>
  );
}

/** The name over a part of a window: its people, and who its link opens it to. */
export const PartTitle = ({ name }: { name: "people" | "link" }) => <p className="share-part">{t(`share.part.${name}`)}</p>;

/** A question over the window, which waits under it. */
export function Confirm({ title, children, yes, no = t("share.cancel"), danger = false, strong = false, busy = false, onYes, onNo }: {
  title: string; children?: ReactNode; yes: string; /** null: there is nothing to choose, only to read. */ no?: string | null; danger?: boolean; /** Its title larger and its yes filled, over a PDF to sign. */ strong?: boolean; busy?: boolean; onYes: () => void; onNo: () => void;
}) {
  useEscape(onNo);
  const keyboard = useDialogKeyboard();
  return (
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && onNo()}>
      <div className={strong ? "share-confirm strong" : "share-confirm"} {...keyboard} role="alertdialog">
        <h2 className="dialog-title">{title}</h2>
        {children}
        <div className="share-confirm-foot dialog-actions">
          {no !== null && (
            <button className={strong ? "text-button" : "text-button plain"} onClick={onNo}>
              {no}
            </button>
          )}
          <button className={strong ? `share-pill filled${danger ? " decline" : ""}` : `text-button ${danger ? "danger" : "primary"}`} disabled={busy} onClick={onYes}>
            {yes}
          </button>
        </div>
      </div>
    </div>
  );
}

/** A field whose label sits in it while it is empty, and on its border once it is used. */
export function Field({ label, filled, children, className = "", onClick }: { label: string; filled: boolean; children: ReactNode; className?: string; onClick?: MouseEventHandler }) {
  return (
    <div className={`share-field${filled ? " filled" : ""} ${className}`} onClick={onClick}>
      <span className="share-field-label" aria-hidden>
        {label}
      </span>
      {children}
    </div>
  );
}

/** A message to write, in a field of its own. */
export function MessageField({ label = t("share.message"), value, onChange }: { label?: string; value: string; onChange: (value: string) => void }) {
  return (
    <Field label={label} filled={Boolean(value)} className="share-message">
      <textarea aria-label={label} value={value} onChange={(event) => onChange(event.target.value)} />
    </Field>
  );
}

export type Pick =
  | "separator"
  | { heading: string }
  /** Small words at the menu's foot, over a line, as under a shared drive's roles. */
  | { note: string; more?: { label: string; href: string } }
  | { label: ReactNode; hint?: string; /** One of the choices that can be marked. */ choice?: boolean; checked?: boolean; disabled?: boolean; /** Why it is dimmed. */ why?: string; onPick?: () => void };

/**
 * Off while a change it started is saved, a control that has the keyboard keeps it: taken out of the keyboard's way,
 * it would leave the keyboard to the window, which gives it to its first field.
 */
function offKeepingKeyboard(control: HTMLElement | null, off: boolean) {
  const kept = off && control !== null && control === document.activeElement;
  return { disabled: off && !kept, "aria-disabled": kept || undefined };
}

/** A button that opens a menu of choices under it, its right end at the button's. */
export function PickButton({ label, picks, className = "", menuClass = "", start = false, disabled = false, name }: {
  label: ReactNode; picks: Pick[]; className?: string; /** The menu's own measures, where they differ. */ menuClass?: string; /** Opens from the button's left end. */ start?: boolean; disabled?: boolean; name?: string;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const [place, setPlace] = useState<DOMRect | null>(null);
  return (
    <>
      <button
        ref={button} type="button" className={`pick-button ${className}`} aria-haspopup="menu" aria-expanded={place !== null} aria-label={name} {...offKeepingKeyboard(button.current, disabled)}
        onClick={() => !disabled && setPlace(place ? null : (button.current?.getBoundingClientRect() ?? null))}
      >
        {label}
        <span className="pick-caret" aria-hidden />
      </button>
      {place && <Picks name={name ?? button.current?.textContent ?? undefined} picks={picks} from={place} start={start} className={menuClass} onClose={() => (setPlace(null), button.current?.focus())} />}
    </>
  );
}

function Picks({ name, picks, from, start, className = "", onClose }: { name?: string; picks: Pick[]; from: DOMRect; start: boolean; className?: string; onClose: () => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<{ insetInlineStart?: number; insetInlineEnd?: number; top: number; maxHeight?: number } | null>(null);
  useEscape(onClose);
  useLayoutEffect(() => {
    const menu = box.current?.getBoundingClientRect();
    if (!menu) return;
    const { start: begins, end: ends } = sidesOf(from);
    const at = start ? begins : ends - menu.width;
    // Where there is no room under its button it opens over it; taller than the room there, it stops 32 from the top and scrolls.
    const below = from.bottom + menu.height + 8 <= window.innerHeight;
    const room = from.top - 32;
    const top = below ? from.bottom : Math.max(32, from.top - menu.height);
    const across = start || at < 8 ? { insetInlineStart: Math.max(8, Math.min(at, window.innerWidth - menu.width - 8)) } : { insetInlineEnd: Math.max(8, window.innerWidth - ends) };
    // Held by its end, a menu that grows by its scroll bar grows toward its start.
    setAt({ ...across, top, ...(!below && menu.height > room ? { maxHeight: room } : {}) });
  }, [from, start]);
  // The keyboard goes to the choice made, once the menu has its place: what isn't shown takes no focus.
  const placed = at !== null;
  useEffect(() => {
    const rows = box.current;
    const usable = ":not(:disabled, [aria-disabled])";
    if (placed) (rows?.querySelector<HTMLElement>(`[aria-checked=true]${usable}`) ?? rows?.querySelector<HTMLElement>(`button${usable}`))?.focus();
  }, [placed]);
  useEffect(() => {
    const away = (event: MouseEvent) => event.target instanceof Node && !box.current?.contains(event.target) && (event.preventDefault(), event.stopPropagation(), onClose());
    window.addEventListener("mousedown", away, true);
    return () => window.removeEventListener("mousedown", away, true);
  }, [onClose]);
  const step = (event: React.KeyboardEvent) => {
    const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (event.key === "Tab") return onClose();
    if (!by) return;
    event.preventDefault();
    const rows = [...(box.current?.querySelectorAll<HTMLElement>("button:not(:disabled), a[href]") ?? [])];
    rows[(rows.indexOf(document.activeElement as HTMLElement) + by + rows.length) % rows.length]?.focus();
  };
  return (
    <div ref={box} className={`picks ${className}${at?.maxHeight ? " scrolls" : ""}`} role="menu" aria-label={name}
      style={at ?? { insetInlineStart: sidesOf(from).start, top: from.bottom, visibility: "hidden" }} onKeyDown={step}>
      {picks.map((pick, index) =>
        pick === "separator" ? (
          <div key={index} className="picks-line" role="separator" />
        ) : "heading" in pick ? (
          <div key={index} className="picks-heading">{pick.heading}</div>
        ) : "note" in pick ? (
          <div key={index} className="picks-note">
            <span>{pick.note}</span>
            {pick.more && <a role="menuitem" href={pick.more.href} target="_blank" rel="noreferrer">{pick.more.label}</a>}
          </div>
        ) : (
          // Dimmed with a reason, it is there for the pointer and the keyboard to come to, and says it in a tip.
          <button
            key={index} type="button" role={pick.choice ? "menuitemradio" : "menuitem"} aria-checked={pick.choice ? pick.checked === true : undefined}
            className={pick.choice ? "pick choice" : "pick"} disabled={pick.disabled && !pick.why} aria-disabled={(pick.disabled && Boolean(pick.why)) || undefined}
            data-tip={pick.disabled ? pick.why : undefined} onClick={() => !pick.disabled && (onClose(), pick.onPick?.())}
          >
            {pick.choice && <span className="pick-check">{pick.checked && <Icon name="check" size={20} />}</span>}
            <span className="pick-label">
              {pick.label}
              {pick.hint && <span className="pick-hint">{pick.hint}</span>}
            </span>
          </button>
        ),
      )}
    </div>
  );
}

/** A person's or a group's round picture. */
export function Face({ name, group = false, unknown = false, small = false }: { name: string; group?: boolean; /** No account has the address yet. */ unknown?: boolean; small?: boolean }) {
  return (
    <span className={`face${small ? " small" : ""}${group ? " group" : ""}${unknown ? " unknown" : ""}`} aria-hidden>
      {group ? <Icon name="group" size={small ? 14 : 18} filled /> : unknown ? <Icon name="person" size={small ? 14 : 20} filled /> : initials(name)}
    </span>
  );
}

/** A permission's name and the line under it. */
export function nameOf(perm: Permission): { name: string; under: string } {
  if (perm.type === "group") return { name: perm.displayName ?? "", under: t("share.groupOf", { count: perm.memberCount ?? 0 }) };
  return { name: perm.displayName || perm.emailAddress || "", under: perm.emailAddress ?? "" };
}

/** The guide's word on sharing, after a line about it. */
export function LearnMore() {
  return <button type="button" className="learn-more" onClick={() => openOutside(guideUrl("sharing"))}>{t("share.learnMore")}</button>;
}

/** A check with its words, and a line under them. */
export function Check({ checked, mixed = false, disabled = false, held = false, label, hint, more, onChange }: {
  checked: boolean; /** On for some of the items only. */ mixed?: boolean; disabled?: boolean; /** Not to be changed while a change is saved; its words stay. */ held?: boolean; label: string; hint?: string; /** A link under it to read more. */ more?: { label: string; href: string }; onChange: (on: boolean) => void;
}) {
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (box.current) box.current.indeterminate = mixed;
  }, [mixed]);
  return (
    <label className={`share-check${disabled ? " off" : ""}`}>
      <input ref={box} type="checkbox" checked={checked} {...offKeepingKeyboard(box.current, disabled || held)} onChange={(event) => !(disabled || held) && onChange(event.target.checked)} />
      <span>
        {label}
        {hint && <span className="share-check-hint">{hint}</span>}
        {more && (
          <button type="button" className="share-check-more" onClick={(event) => (event.preventDefault(), event.stopPropagation(), openOutside(more.href))}>
            {more.label}
          </button>
        )}
      </span>
    </label>
  );
}
