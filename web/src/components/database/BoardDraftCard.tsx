import { type ReactNode, useEffect, useLayoutEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { FileBlank } from "@/icons/leafen";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { onceHeldRests } from "@/lib/heldInPlace";
import type { DbProperty, Page } from "@/lib/types";
import { DotsHorizontal, SidePeekIcon } from "../icons";
import { CardPropertySlots } from "./CardPropertySlots";
import titleStyles from "./CardRowTitle.module.css";
import styles from "./databaseSheet";
import { TemplateIconGlyph } from "./databaseViewShared";
import type { PropertyValueReadContext } from "./PropValue";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { useRowNameTyped } from "./rowNameTyped";

/** A card being made in place, its title starting as given. */
export type BoardDraft = {
  /** Each card made in turn is a fresh one. */
  serial: number;
  /** The card it sits before: the one first in its group as the head's "+" was pressed; none, at the end. */
  before?: string;
  /** The row it stands for, once made. */
  rowId?: string;
  /** Makes its row now, for a value set before its name (a card Enter started is made only once named). */
  ensureRow?(): Promise<string | null>;
  title?: string;
  /** The title its row was made with, its template's, until something is typed. */
  madeTitle?: string;
  /** The icon of the template its row starts from (useNewRowTemplate); none, the empty page's. */
  templateIcon?: string;
  /** The first's row is made already; Enter names it and starts the next (next), leaving names it — empty, the first stays, a next goes. */
  /** `escaped`: left with Escape, which chooses the card made (cardSelection.tsx). */
  onDone(title: string, next: boolean, escaped?: boolean): void;
  onOpen(title: string): void;
  onMenu(title: string, element: HTMLElement): void;
};

/** A card being made: a card at once, counted in its column, with its template's icon
 * or else the empty page's, "이름을 입력하세요" and the side peek and "⋯" buttons, standing
 * for the row made as "+" was pressed. Enter names it, empty or not, and opens the
 * next; Escape or leaving names it too, and an empty one stays — but a next one left
 * empty goes. Its row has the name as it is typed (rowNameTyped.ts), one Enter
 * started made as its name begins. */
export type DraftSlots = { cardProps: DbProperty[]; context: PropertyValueReadContext; page?: Page; environment?: PropertyCellEnvironment;
  /** Before its row is made, the grouping property's slot shows the column's own value. */
  group?: { propertyId: string; value: ReactNode } };

export function BoardDraftCard({ draft, cardSize, slots }: { draft: BoardDraft; cardSize?: string; slots: DraftSlots }) {
  const { t } = useTranslation(["boardView", "tableView"]);
  const done = useRef(false);
  const input = useRef<HTMLInputElement>(null);
  // A slot's editor open over the card: the title's leaving does not end it.
  const editingRef = useRef(false);
  const name = useRowNameTyped(draft.rowId);
  // What is typed from the press on keeps the focus till it rests (heldInPlace.ts).
  useLayoutEffect(() => onceHeldRests(() => input.current, () => input.current?.focus()), []);
  function typed(value: string, composing = false) {
    if (done.current) return;
    name.typed(value.trim(), composing);
    if (!composing && !draft.rowId && value.trim()) void draft.ensureRow?.();
  }
  useEffect(() => { if (draft.madeTitle && input.current && !input.current.value) input.current.value = draft.madeTitle; }, [draft.madeTitle]);
  function hand(act: (title: string) => void) {
    if (done.current) return;
    done.current = true;
    act(input.current?.value.trim() ?? "");
  }
  return (
    <div className={styles.boardCardSlot}>
      <div className={styles.card} data-board-draft-card data-size={cardSize}>
        {/* Its buttons keep the title being typed until they act on it. */}
        <span className={titleStyles.cardTools} data-row-card-tools onMouseDown={(event) => event.preventDefault()}>
          <button type="button" aria-label={t("tableView:openInSidePeek")} title={t("tableView:openInSidePeek")}
            onClick={() => hand(draft.onOpen)}><SidePeekIcon size="small" aria-hidden="true" /></button>
          <button type="button" aria-label={t("tableView:rowActions")} title={t("tableView:cardMenuTip")} data-tip-side="top"
            onClick={(event) => { const element = event.currentTarget; hand((title) => draft.onMenu(title, element)); }}>
            <DotsHorizontal size="small" aria-hidden="true" /></button>
        </span>
        <span className={`${styles.cardTitle} ${titleStyles.title}`} data-board-draft-title>
          {draft.templateIcon?.trim() ? <span className={styles.cardTitleIcon} aria-hidden="true"><TemplateIconGlyph icon={draft.templateIcon} pixels={18} /></span>
            : <span className={`${styles.cardTitleIcon} ${styles.cardEditingIcon}`} aria-hidden="true"><FileBlank pixels={18} /></span>}
          <input ref={input} className={styles.boardDraftTitle} placeholder={t("draftTitle")} aria-label={t("draftTitle")} defaultValue={draft.title}
            onChange={(event) => typed(event.currentTarget.value, imeComposing(event.nativeEvent as InputEvent))} onCompositionEnd={(event) => typed(event.currentTarget.value)}
            onBlur={() => { if (!editingRef.current) hand((title) => draft.onDone(title, false)); }}
            onKeyDown={(event) => {
              if (imeComposing(event) || (!fieldEnter(event) && event.key !== "Escape")) return;
              event.preventDefault(); event.stopPropagation();
              const next = fieldEnter(event);
              hand((title) => draft.onDone(title, next, event.key === "Escape"));
            }} />
        </span>
        <CardPropertySlots className={styles.cardMeta} data-board-draft-slots="" cardProps={slots.cardProps} context={slots.context}
          page={slots.page} rowId={draft.rowId} environment={slots.environment} group={slots.group} holdRef={editingRef}
          ensureRow={draft.ensureRow} onClosed={() => input.current?.focus()} />
      </div>
    </div>
  );
}
