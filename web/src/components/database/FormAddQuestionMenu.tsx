import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { DotsHorizontal, RoundCloseIcon } from "@/icons/leafen";
import { useEdgeFadeAsSized } from "@/lib/edgeFade";
import { placeAround, placeBeside, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { PopoverLayer } from "@/lib/popoverLayer";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import type { DbProperty, PropertyType } from "@/lib/types";
import { FormQuestionTypeIcon } from "./FormQuestionTypeIcon";
import { PropertyTypeIcon } from "./PropertyTypeIcon";
import { localizedPropertyTypeLabel } from "./propertyTypes";
import styles from "./FormView.module.css";

// The kinds of new question, in their order and with their names.
const EXISTING_SHOWN = 5;

export const NEW_QUESTION_TYPES = [
  ["rich_text", "text"], ["multi_select", "choice"], ["date", "date"], ["person", "person"], ["files", "files"], ["number", "number"],
  ["checkbox", "checkbox"], ["email", "email"], ["url", "url"], ["phone", "phone"], ["place", "place"],
] as const satisfies readonly (readonly [PropertyType, string])[];

export type NewQuestionType = typeof NEW_QUESTION_TYPES[number][0];

/**
 * Whether a question asks a property of a kind the form makes questions of,
 * which it can copy. A title's or a relation's question has no "질문 복제"; its
 * "질문 유형" still turns it (FormView).
 */
export function formQuestionTypeMadeHere(type: string) {
  return type === "select" || NEW_QUESTION_TYPES.some(([value]) => value === type);
}

/** A new question's name: its kind, numbered while the database has one so named. */
export function newQuestionName(type: NewQuestionType, taken: readonly string[]) {
  const kind = NEW_QUESTION_TYPES.find(([value]) => value === type)![1];
  const base = i18next.t(`formView:newQuestionTypes.${kind}`);
  const names = new Set(taken);
  for (let count = 1; ; count += 1) {
    const name = count === 1 ? base : `${base} ${count}`;
    if (!names.has(name)) return name;
  }
}

/** A row of the menu: a question, a property, the "N개 더 보기" that shows the rest, or a new kind. */
type Row = { key: string; text: string; choose(): void } & (
  | { kind: "question" | "property"; type: PropertyType; detail: string; data: Record<string, string> }
  | { kind: "more" }
  | { kind: "new"; type: NewQuestionType; data: Record<string, string> });

/**
 * "+" under the questions: the database's properties without a question,
 * then a new question of a kind, which makes its property. Its keys are every
 * menu's (useNativeMenu): it opens with its first row lit, ↑ and ↓ move the
 * light round its rows, the group names passed over, and Enter takes the lit
 * row; "N개 더 보기" is lit on the way but shows the rest only when pressed.
 */
export function FormAddQuestionMenu({
  anchor, questions = [], beside = false, besideGap = 24, besideSlot = false, givesFocusBack = true, properties, labels, canCreate, onQuestion,
  onExisting, onNew, onClose,
}: {
  anchor: RefObject<HTMLElement | null>;
  /** Whether the focus goes back to what opened it as it closes; an option's branch, pressed on the page, leaves it there. */
  givesFocusBack?: boolean;
  /** The form's questions a condition group can take in, listed first as "기존 질문". */
  questions?: readonly { id: string; name: string; type: PropertyType }[];
  /**
   * Beside a condition group's add button, as its "조건부 로직 추가", an option's branch and the button itself open it:
   * right of the button where the window has the room, else left of it.
   */
  beside?: boolean;
  /** How far from its button it stands beside. */
  besideGap?: number;
  /**
   * Beside the place a new question takes, the column wide (FormQuestionSlot), as the "+" under the questions and the
   * one between them open it: right of the column where the window has the room, else left of it, 24 from it either way.
   */
  besideSlot?: boolean;
  onQuestion?: (questionId: string) => void;
  properties: readonly DbProperty[];
  labels: readonly string[];
  canCreate: boolean;
  onExisting: (propertyId: string) => void;
  onNew: (type: NewQuestionType) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation(["formView", "common"]);
  // A form's title question is "제목".
  const kindName = (type: PropertyType) => type === "title" ? t("formView:titleKind") : localizedPropertyTypeLabel(type);
  const menu = useRef<HTMLDivElement>(null), list = useRef<HTMLDivElement>(null);
  useEdgeFadeAsSized(list, 1.7);
  // Five of the properties, then "N개 더 보기" for the rest.
  const [allShown, setAllShown] = useState(false);
  const shown = allShown ? properties : properties.slice(0, EXISTING_SHOWN);
  // At most 80% of the window tall, slid up from the window's foot by whole pixels until wholly within its margin
  // (wholeInside: at a 723px window its 578.4 list from a slot at .4 stands at 132.4, not 133.4). It takes the keys
  // as it opens, whatever opened it — its own button, an option's branch or a question's "조건부 로직 추가" — so
  // Escape closes it wherever the focus was.
  const place = usePopoverPlacement(menu, (size, viewport) => beside || besideSlot
    ? placeBeside(popoverRectOf(anchor.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport,
      { prefer: "right", gap: besideSlot ? 24 : besideGap, cap: viewport.height * 0.8, wholeInside: true })
    : placeAround(popoverRectOf(anchor.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport,
      { gap: 4, cap: viewport.height * 0.8, wholeInside: true }),
  [anchor, beside, besideGap, besideSlot], undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose, inside: () => [anchor.current],
    initialFocus: menu, shouldRestoreFocus: () => givesFocusBack });
  // How "N개 더 보기" was last pressed: Enter on it, lit by the keys, leaves the list as it is.
  const morePressedBy = useRef<string | null>(null);
  // The first of the rest, drawn where "N개 더 보기" was pressed, takes the light from it.
  const lightShown = useRef<string | null>(null);
  const hidden = properties.length - shown.length;
  const rows: Row[] = [
    ...questions.map((question): Row => ({ kind: "question", key: `question:${question.id}`, text: question.name, type: question.type,
      detail: kindName(question.type), data: { "data-form-add-existing-question": question.id }, choose: () => onQuestion?.(question.id) })),
    ...shown.map((property, index): Row => ({ kind: "property", key: `property:${property.id}`, text: labels[index], type: property.type,
      detail: kindName(property.type), data: { "data-form-add-property": property.id }, choose: () => onExisting(property.id) })),
    ...(hidden > 0 ? [{ kind: "more", key: "more", text: t("formView:moreProperties", { count: hidden }), choose: () => {
      if (morePressedBy.current === "keyboard") return;
      const next = properties[shown.length];
      lightShown.current = next ? `property:${next.id}` : null;
      setAllShown(true);
    } } satisfies Row] : []),
    ...(canCreate ? NEW_QUESTION_TYPES.map(([type, kind]): Row => ({ kind: "new", key: `new:${type}`, text: t(`formView:newQuestionTypes.${kind}`), type,
      data: { "data-form-new-question": type }, choose: () => onNew(type) })) : []),
  ];
  const picker = useNativeMenu({ items: rows, open: true, menuRef: menu, label: t("formView:chooseType"), keyOf: (row) => row.key,
    textOf: (row) => row.text, onAction: (row) => row.choose(), highlightOnOpen: true });
  useLayoutEffect(() => {
    const key = lightShown.current;
    lightShown.current = null;
    if (!allShown || !key || !picker.state.collection.getItem(key)) return;
    picker.state.selectionManager.setFocused(true);
    picker.state.selectionManager.setFocusedKey(key);
  }, [allShown, picker.state]);
  // A question or property already there keeps its type's mark; a new kind has the form's own (FormQuestionTypeIcon).
  const item = (row: Row) => row.kind === "more" ? (
    <NativeMenuItem key={row.key} state={picker.state} itemKey={row.key} className={styles.addMenuMore} data-form-add-more
      itemOptions={{ onPressStart: (event) => { morePressedBy.current = event.pointerType; } }}>
      {({ labelProps }) => <><DotsHorizontal aria-hidden="true" /><span {...labelProps}>{row.text}</span></>}
    </NativeMenuItem>
  ) : (
    <NativeMenuItem key={row.key} state={picker.state} itemKey={row.key} className={styles.addMenuItem} {...row.data}>
      {({ labelProps, descriptionProps }) => <>
        <span className={styles.addMenuIcon}>{row.kind === "new" ? <FormQuestionTypeIcon type={row.type} /> : <PropertyTypeIcon type={row.type} />}</span>
        <span className={styles.addMenuText}><span {...labelProps}>{row.text}</span>
          {row.kind !== "new" ? <small {...descriptionProps}>{row.detail}</small> : null}</span>
      </>}
    </NativeMenuItem>
  );
  const head = (words: string) => <div role="presentation" className={styles.addMenuSection}>{words}</div>;
  // Its rows light grey alone, the keys' as the pointer's, with no keyboard ring.
  return (
    <PopoverLayer><div {...picker.menuProps} ref={menu} className={styles.addMenu} data-ringless="true" style={popoverPlacementStyle(place)}>
      <div className={styles.addMenuHeader}>
        <span>{t("formView:chooseType")}</span>
        <button type="button" aria-label={t("common:actions.close")} onClick={onClose}><RoundCloseIcon size="tiny" aria-hidden="true" /></button>
      </div>
      {/* The head stays while the rows under it scroll, fading out at an end they run on past. */}
      <div ref={list} className={styles.addMenuList} data-edge-fade="">
        {questions.length > 0 ? head(t("formView:existingQuestions")) : null}
        {rows.filter((row) => row.kind === "question").map(item)}
        {properties.length > 0 ? head(t("formView:existingProperties")) : null}
        {rows.filter((row) => row.kind === "property" || row.kind === "more").map(item)}
        {/* "새로운 질문" heads the new kinds under other rows; alone they have no head. */}
        {canCreate && (questions.length > 0 || properties.length > 0) ? head(t("formView:newQuestion")) : null}
        {rows.filter((row) => row.kind === "new").map(item)}
      </div>
    </div></PopoverLayer>
  );
}
