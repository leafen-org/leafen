import { useEffect, useLayoutEffect, useRef, useState, type MutableRefObject, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { onceHeldRests } from "@/lib/heldInPlace";
import type { Page } from "@/lib/types";
import { DotsHorizontal, Pencil, SidePeekIcon } from "@/icons/leafen";
import { titleOnOneLine } from "../page/titlePaste";
import { RowTitleText } from "./RichTextCellText";
import { ArchivedRowMark } from "./DatabaseArchivedRowsMode";
import styles from "./CardRowTitle.module.css";
import { fieldReads } from "@/lib/fieldReads";
import { useRowNameTyped } from "./rowNameTyped";
import { useRowDisplayTitle } from "./untitledRowName";
import { useCardTitleFit } from "./cardTitleFit";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { keysLedFocus } from "@/lib/lastPress";
import { usePagesOpen } from "@/lib/publicPageLinks";
import { keepRightPress } from "@/lib/desktopTextMenu";
import { PICKS_LETTERS } from "@/lib/useDragReorder";

/**
 * A key pressed on a card's tools is theirs, not the card's: Enter or Space
 * presses the tool rather than opening the card, and the card's menu and
 * move keys stay with the card itself. The page's own chords — ⌘ or Ctrl
 * with a letter or a sign, as ⌘Z and ⌘⇧Z — go on to the page as they do from
 * the card, so a "⋯" its menu gave the focus back to still takes back the
 * copy ⌘D made.
 */
function pageChord(event: { key: string; metaKey: boolean; ctrlKey: boolean }) {
  return (event.metaKey || event.ctrlKey) && event.key.length === 1 && event.key !== " ";
}

/** Letters into a title, for its caret or, as two, for the letters picked from one to the other. */
export type TitleCaret = number | readonly [from: number, to: number];

/** A card's pencil edits its title in place. Enter, Escape and leaving the
 * field keep the title; focus goes back only when the keyboard started the
 * edit and Enter or Escape ends it — a row made in place or a pencil clicked
 * leaves nothing chosen. The pencil is not reached with Tab, so where the
 * keys' edit gives it back is chosen here: where it began, the pencil
 * drawn again in the place the side view button held while typing, or the
 * card if it has none, so the next Tab and Enter go on from there. The
 * caller keys this surface by its view context. What is typed is the row's
 * name at each key, kept and saved as a table's title cell is
 * (rowNameTyped.ts); the caller hears it once as the typing ends
 * (`onCommit`), when it changed.
 * An unrelated refreshed row must not discard the title being typed; one
 * renamed elsewhere shows that name in the field with what is typed there.
 * A row just made in place opens its title for typing (editNow). */
export function CardRowTitle({ row, icon, editingIcon, className, readOnly, inline = false, showTitle = true, editNow = false,
  editCaret, opensBeside = false, onEditStarted, onEscaped, onCommit, onMenu, onOpenSide, onEditingChange, holdRef, after }: {
  row: Page; icon?: ReactNode; className?: string; readOnly: boolean; inline?: boolean; showTitle?: boolean;
  /** A card's title being typed stands by this where its page has no icon: the empty page's. */
  editingIcon?: ReactNode;
  /** What a list row shows right after its title and before its pencil: its comment count. */
  after?: ReactNode;
  editNow?: boolean; onEditStarted?(): void; onEscaped?(): void;
  /** Where the caret goes as `editNow` starts the typing: so many letters in, past the end its end; two such places pick the letters between them. */
  editCaret?: TitleCaret;
  /** A press on the row types its title, so the pointer shows the side view button, not the pencil. */
  opensBeside?: boolean;
  onCommit(title: string): Promise<unknown>; onMenu?(element: HTMLElement): void;
  /** While a title is typed, the pencil's place opens it in the side view, keeping what was typed. */
  onOpenSide?(): void;
  /** Whether its title is being typed, for the card's property slots (CardPropertySlots). */
  onEditingChange?(editing: boolean): void;
  /** True while one of those slots' editors is open: the title leaving the caret stays typed, and ends at a press outside its card. */
  holdRef?: MutableRefObject<boolean>;
}) {
  const { t } = useTranslation("tableView");
  const [draft, setDraft] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const finished = useRef(false), fromKeyboard = useRef(false), editRef = useRef<HTMLButtonElement>(null), fieldRef = useRef<HTMLInputElement>(null);
  const name = useRowNameTyped(row.id), began = useRef("");
  const typed = useRef<string | null>(null), caretAt = useRef<TitleCaret | undefined>(undefined);
  // The card a keyboard's edit, just ended, gives the focus back to once its pencil is drawn again.
  const giveBack = useRef<{ card: HTMLElement | null } | null>(null);
  typed.current = draft;
  const title = useRowDisplayTitle()(row);
  const writable = !readOnly && !row.isLocked;
  // A view link's reader has none of the menu's ways: its rows open nowhere (usePagesOpen).
  const menu = usePagesOpen() ? onMenu : undefined;
  // A title with line breaks keeps them until it is changed here.
  const shown = titleOnOneLine(row.title ?? "");
  const open = () => { name.opened({ title: row.title ?? "", spans: row.titleSpans }); setDraft(began.current = shown); };
  useEffect(() => {
    if (!editNow || !writable) return;
    finished.current = false;
    fromKeyboard.current = false;
    caretAt.current = editCaret;
    open();
    onEditStarted?.();
    // Once, when asked.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editNow]);
  const editing = draft !== null;
  // What is being typed for it keeps the focus till it rests (heldInPlace.ts).
  useLayoutEffect(() => { if (editing) onceHeldRests(() => fieldRef.current, () => fieldRef.current?.focus(), row.id); }, [editing]);
  useLayoutEffect(() => {
    const field = fieldRef.current, words = field && name.taken({ title: row.title ?? "", spans: row.titleSpans }, field.value);
    if (!field || words === null) return;
    fieldReads(field, titleOnOneLine(words));
    setDraft(field.value);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- as the row's name changes
  }, [row.title, row.titleSpans]);
  // The field is named by the title it opened on, which each key changes under it.
  const named = useRef(title);
  if (!editing) named.current = title;
  // A card's title wraps where its lines are set to break (cardTitleFit).
  const titleRef = useRef<HTMLSpanElement>(null);
  useCardTitleFit(titleRef, !inline && !editing && Boolean(row.title), title);
  useEffect(() => { onEditingChange?.(editing); }, [editing]); // eslint-disable-line react-hooks/exhaustive-deps -- reports the change only
  // Held, it ends at a press outside its card and its slots' editors.
  useEffect(() => {
    if (!editing || !holdRef) return;
    const card = fieldRef.current?.closest("[data-row-card]");
    const press = (event: PointerEvent) => {
      // A slot's editor open takes the press itself.
      if (holdRef.current || document.activeElement === fieldRef.current || !(event.target instanceof Node) || card?.contains(event.target)) return;
      holdRef.current = false;
      if (typed.current !== null) void finish(typed.current);
    };
    document.addEventListener("pointerdown", press, true);
    return () => document.removeEventListener("pointerdown", press, true);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- finish reads refs and state setters
  }, [editing, holdRef]);
  // While typed, the pencil's place holds the side view button, so the focus waits for the pencil drawn again with the title.
  useLayoutEffect(() => {
    const back = giveBack.current;
    if (draft !== null || !back) return;
    giveBack.current = null;
    const place = editRef.current ?? back.card;
    if (place?.isConnected) place.focus({ preventScroll: true });
  }, [draft]);
  async function finish(value: string, returnFocus = false) {
    if (finished.current) return;
    finished.current = true;
    giveBack.current = returnFocus && fromKeyboard.current ? { card: fieldRef.current?.closest<HTMLElement>("[data-row-card]") ?? null } : null;
    setDraft(null);
    if (!writable || value === began.current) return;
    name.flush();
    setBusy(true);
    try { await onCommit(value); } finally { setBusy(false); }
  }
  // A card's tools name themselves over it, the "⋯" as what its menu does.
  const above = inline ? undefined : "top";
  const tools = writable || menu ? <span className={inline ? styles.inlineTools : styles.cardTools}
    data-row-card-tools onClick={event => event.stopPropagation()} onKeyDown={event => { if (!pageChord(event)) event.stopPropagation(); }}
    onPointerDown={event => event.stopPropagation()} onContextMenu={keepRightPress}>
    {writable && (draft !== null || opensBeside) && onOpenSide ? <button type="button" aria-label={t("openInSidePeek")} title={t("openInSidePeek")} data-row-title-open-side
      onMouseDown={event => event.preventDefault()} onClick={() => { if (draft === null) onOpenSide(); else void finish(draft).finally(onOpenSide); }}>
      <SidePeekIcon size="small" aria-hidden="true" /></button>
    : writable && <button ref={editRef} type="button" aria-label={t("editRowTitle", { title })}
      // Not pressed again while the title is saved, yet still able to hold the focus given back to it.
      title={t("editTitle")} data-tip-side={above} aria-disabled={busy || undefined} data-row-title-edit onClick={event => {
        if (busy) return;
        finished.current = false; fromKeyboard.current = keysLedFocus(event.currentTarget); caretAt.current = undefined; open();
      }}><Pencil size="small" aria-hidden="true" /></button>}
    {!inline && menu && <button type="button" aria-label={t("rowMenu", { title })}
      title={t("cardMenuTip")} data-tip-side="top" onClick={event => menu(event.currentTarget)}>
      <DotsHorizontal size="small" aria-hidden="true" /></button>}
  </span> : null;
  const openSide = onOpenSide && draft !== null ? <span className={styles.inlineOpen} data-row-card-tools onClick={event => event.stopPropagation()}
    onPointerDown={event => event.stopPropagation()}>
    <button type="button" aria-label={t("openInSidePeek")} title={t("openInSidePeek")} data-row-title-open-side
      onMouseDown={event => event.preventDefault()} onClick={() => { void finish(draft).finally(onOpenSide); }}>
      <SidePeekIcon size="small" aria-hidden="true" />
    </button>
  </span> : null;
  return <>
    {!inline && tools}
    {showTitle || draft !== null ?
      <span ref={titleRef} className={`${className ?? ""} ${styles.title}`} data-row-title={draft === null ? "" : undefined}
        {...{ [PICKS_LETTERS]: opensBeside && writable ? "" : undefined }}
        data-inline-editing={inline && draft !== null ? "" : undefined}>
      {draft !== null && editingIcon && !row.icon ? editingIcon : icon}
      {/* An untitled row reads "새 페이지" in the faint placeholder color, and an empty title being typed says "이름 입력". */}
      {draft === null ? row.title ? <RowTitleText row={row} title={title} lines={!inline} />
        : <><span className={styles.untitled} data-untitled-row>{title}</span>{row.archivedAt ? <ArchivedRowMark /> : null}</>
        : <input ref={fieldRef} data-row-title-editor placeholder={t("titlePlaceholder")}
        className={styles.input} aria-label={t("editRowTitle", { title: named.current })} value={draft}
        onFocus={event => {
          const field = event.currentTarget, at = caretAt.current ?? field.value.length, [from, to] = typeof at === "number" ? [at, at] : at;
          caretAt.current = undefined;
          field.setSelectionRange(Math.min(from, to), Math.max(from, to), to < from ? "backward" : "forward");
        }} onChange={event => { setDraft(event.currentTarget.value); name.typed(event.currentTarget.value, imeComposing(event.nativeEvent as InputEvent)); }}
        onCompositionEnd={event => name.typed(event.currentTarget.value)}
        onClick={event => event.stopPropagation()} onPointerDown={event => event.stopPropagation()}
        onContextMenu={keepRightPress} onBlur={event => { if (!holdRef?.current) void finish(event.currentTarget.value); }}
        onKeyDown={event => {
          event.stopPropagation();
          if (!imeComposing(event) && (fieldEnter(event) || event.key === "Escape")) {
            event.preventDefault();
            if (event.key === "Escape") onEscaped?.();
            void finish(event.currentTarget.value, true);
          }
        }} />}
      {inline && draft === null && after ? <span className={styles.after}>{after}</span> : null}
      {inline && (openSide ?? tools)}
    </span> : null}
  </>;
}
