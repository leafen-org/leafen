// What the sharing windows are built of: the window itself, a field with its
// label on its border, a menu that opens under a button, a question over the
// window, and how people and groups are drawn in their rows.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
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

// What had the keyboard as the first window opened, which has it back once
// none is open: a window's pages are windows of their own, one after another.
let opener: HTMLElement | null = null;
let windows = 0;

/** Keeps who opened the windows: the first thing in one, so it looks before a field in it takes the keyboard. */
function KeepOpener() {
  useEffect(() => {
    const now = document.activeElement;
    if (!opener && now instanceof HTMLElement && now !== document.body) opener = now;
    windows++;
    return () => {
      windows--;
      window.setTimeout(() => {
        if (windows) return;
        const left = document.activeElement === null || document.activeElement === document.body;
        if (left && opener?.isConnected) opener.focus({ preventScroll: true });
        opener = null;
      });
    };
  }, []);
  return null;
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
  foot?: ReactNode;
  /** The request windows are narrower, and those that show pictures wider. */
  narrow?: boolean;
  wide?: boolean;
  /** A change being saved: a bar runs along the top. */
  busy?: boolean;
  /** What Escape or a click outside does instead of closing, as when changes wait unsaved. */
  onClose?: () => void;
  /** Its help by the title though it has no settings, as a shared drive's settings window has. */
  help?: boolean;
};

/** A sharing window: its head stays, what is under it scrolls, and its foot stays with a line over it once something is hidden. */
export function ShareWindow({ title, onBack, onSettings, lead, children, note, foot, narrow = false, wide = false, busy = false, onClose, help = false }: WindowProps) {
  const { closeDialog } = useDrive();
  const close = onClose ?? closeDialog;
  useEscape(close);
  const keyboard = useDialogKeyboard();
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
        <KeepOpener />
        <header className="share-top">
          {onBack && (
            <button className="icon-button share-back" aria-label={t("share.back")} onClick={onBack}>
              <Icon name="back" size={24} />
            </button>
          )}
          <h2 className="share-title dialog-title">{title}</h2>
          {/* As the original's: its help beside its settings, here Leafen's own chapter on sharing. */}
          {(onSettings || help) && (
            <button className="icon-button" aria-label={t("help.help")} data-tip={t("help.help")} onClick={() => openOutside(guideUrl("sharing"))}>
              <Icon name="help" size={20} />
            </button>
          )}
          {onSettings && (
            <button className="icon-button" aria-label={t("share.settings")} onClick={onSettings}>
              <Icon name="settings" size={20} />
            </button>
          )}
        </header>
        {lead}
        <div className="share-body" ref={body}>{children}</div>
        <div className="share-end">
          {note}
          {foot && <footer className="share-foot">{foot}</footer>}
        </div>
      </div>
    </div>
  );
}

/** Asked as the original asks before a window with changes unsaved closes: its question alone, Discard lit. */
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

/** A question over the window, which waits under it. */
export function Confirm({ title, children, yes, no = t("share.cancel"), danger = false, strong = false, busy = false, onYes, onNo }: {
  title: string; children?: ReactNode; yes: string; /** null: there is nothing to choose, only to read. */ no?: string | null; danger?: boolean; /** Its title larger and its yes filled, as the original's over a PDF to sign. */ strong?: boolean; busy?: boolean; onYes: () => void; onNo: () => void;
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
export function Field({ label, filled, children, className = "", onClick }: { label: string; filled: boolean; children: ReactNode; className?: string; onClick?: () => void }) {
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
  /** Small words at the menu's foot, over a line, as the original's under a shared drive's roles. */
  | { note: string; more?: { label: string; href: string } }
  | { label: ReactNode; hint?: string; /** One of the choices that can be marked. */ choice?: boolean; checked?: boolean; disabled?: boolean; onPick?: () => void };

/** A button that opens a menu of choices under it, its right end at the button's. */
export function PickButton({ label, picks, className = "", menuClass = "", start = false, disabled = false, name }: {
  label: ReactNode; picks: Pick[]; className?: string; /** The menu's own measures, where the original's differ. */ menuClass?: string; /** Opens from the button's left end. */ start?: boolean; disabled?: boolean; name?: string;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const [place, setPlace] = useState<DOMRect | null>(null);
  return (
    <>
      <button
        ref={button} type="button" className={`pick-button ${className}`} aria-haspopup="menu" aria-expanded={place !== null} aria-label={name} disabled={disabled}
        onClick={() => setPlace(place ? null : (button.current?.getBoundingClientRect() ?? null))}
      >
        {label}
        <span className="pick-caret" aria-hidden />
      </button>
      {place && <Picks picks={picks} from={place} start={start} className={menuClass} onClose={() => (setPlace(null), button.current?.focus())} />}
    </>
  );
}

function Picks({ picks, from, start, className = "", onClose }: { picks: Pick[]; from: DOMRect; start: boolean; className?: string; onClose: () => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<{ left?: number; right?: number; top: number; maxHeight?: number } | null>(null);
  useEscape(onClose);
  useLayoutEffect(() => {
    const menu = box.current?.getBoundingClientRect();
    if (!menu) return;
    const left = start ? from.left : from.right - menu.width;
    // Where there is no room under its button it opens over it; taller than the room there, it stops 32 from the top and scrolls, as the original's.
    const below = from.bottom + menu.height + 8 <= window.innerHeight;
    const room = from.top - 32;
    const top = below ? from.bottom : Math.max(32, from.top - menu.height);
    const across = start || left < 8 ? { left: Math.max(8, Math.min(left, window.innerWidth - menu.width - 8)) } : { right: Math.max(8, window.innerWidth - from.right) };
    // Held by its right end, a menu that grows by its scroll bar grows to the left, as the original's.
    setAt({ ...across, top, ...(!below && menu.height > room ? { maxHeight: room } : {}) });
  }, [from, start]);
  // The keyboard goes to the choice made, once the menu has its place: what isn't shown takes no focus.
  const placed = at !== null;
  useEffect(() => {
    const rows = box.current;
    if (placed) (rows?.querySelector<HTMLElement>("[aria-checked=true]:not(:disabled)") ?? rows?.querySelector<HTMLElement>("button:not(:disabled)"))?.focus();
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
    <div ref={box} className={`picks ${className}${at?.maxHeight ? " scrolls" : ""}`} role="menu" style={at ?? { left: from.left, top: from.bottom, visibility: "hidden" }} onKeyDown={step}>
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
          <button
            key={index} type="button" role={pick.choice ? "menuitemradio" : "menuitem"} aria-checked={pick.choice ? pick.checked === true : undefined}
            className={pick.choice ? "pick choice" : "pick"} disabled={pick.disabled} onClick={() => (onClose(), pick.onPick?.())}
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
      <input ref={box} type="checkbox" checked={checked} disabled={disabled || held} onChange={(event) => onChange(event.target.checked)} />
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
