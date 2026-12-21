"use client";

import { type ReactNode, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import type { DbProperty, PropertyType } from "@/lib/types";
import { ConfirmCard, confirmAction } from "@/components/ConfirmActionDialog";
import { localizedPropertyTypeLabel } from "./propertyTypes";
import { focusedOpener } from "@/lib/lastPress";
import { giveFocusBack } from "@/lib/focusGiveBack";

// A stored cell value a person would miss: `false` and empty containers count
// as empty.
export function isNonEmptyStoredValue(value: unknown): boolean {
  if (value == null || value === "" || value === false) return false;
  if (Array.isArray(value)) return value.some((item) => item != null && item !== "");
  if (typeof value === "object") {
    return Object.values(value as Record<string, unknown>).some(
      (item) => item != null && item !== ""
    );
  }
  return true;
}

type RelationQuestion = { kind: "links" | "twoWay"; message: string; detail?: ReactNode };

type PendingTypeChange = RelationQuestion & {
  apply: () => void;
} | {
  kind: "unsupported";
  propName: string;
  nextType: PropertyType;
};

// The server converts existing cells for every type change except title,
// which keeps its own lifecycle. Changes to relation go to the relation
// conversion dialog.
const SERVER_UNCONVERTIBLE_TYPES = new Set<PropertyType>(["title"]);

function typeChangeIsServerConvertible(
  currentType: PropertyType,
  nextType: PropertyType,
) {
  if (currentType === nextType || nextType === "relation") return true;
  return !SERVER_UNCONVERTIBLE_TYPES.has(currentType)
    && !SERVER_UNCONVERTIBLE_TYPES.has(nextType);
}

/**
 * What making a relation another type asks first, whether any row has a link or not: every type but text, whose
 * cells mention the pages, leaves the rows with none, and the other side of a two-way relation stops following it.
 * Null where nothing is asked.
 */
function relationQuestion(type: string, config: { relatedPropertyId?: unknown } | null | undefined, nextType: string): RelationQuestion | null {
  if (type !== "relation" || nextType === "relation") return null;
  const t = i18next.getFixedT(null, "propertyTypeChangeConfirm");
  const ends = config?.relatedPropertyId ? t("twoWayEnds") : null;
  if (nextType === "rich_text") return ends ? { kind: "twoWay", message: ends } : null;
  return { kind: "links", message: t("linksGo"), detail: <>{t("linksComeBack")}{ends ? <><br />{ends}</> : null}</> };
}

/** Asks that question on a card of its own, for a change of type with no menu left under it: whether it goes on. */
export async function relationTypeChangeAgreed(prop: { type: string; config?: unknown }, nextType: string): Promise<boolean> {
  const question = relationQuestion(prop.type, prop.config as { relatedPropertyId?: unknown } | null, nextType);
  if (!question) return true;
  return Boolean(await confirmAction({ message: question.message, detail: question.detail, danger: "filled",
    confirmLabel: i18next.t("propertyTypeChangeConfirm:twoWayContinue"), cancelLabel: i18next.t("common:actions.cancel"),
    markers: { dialog: { "data-property-type-change-confirm": question.kind } } }));
}

/**
 * Guard for property type changes: blocks transitions the server does not
 * convert, asks before a relation loses its links or stops being two-way
 * (relationQuestion), and applies every other
 * change at once, values or not. The change's "Property type changed."
 * notice offers Undo, which puts the original cells back, and ⌘Z / ⌘⇧Z take
 * it back and make it again.
 *
 * Shared by every type-change path (table column header, row property panel,
 * view-settings property detail).
 */
export function usePropertyTypeChangeConfirm() {
  const { t } = useTranslation(["propertyTypeChangeConfirm", "common"]);
  const [pending, setPending] = useState<PendingTypeChange | null>(null);
  const restoreFocusRef = useRef<HTMLElement | null>(null);

  // closeAsker: the menu that asks, closed as the card shows (the table's column menu).
  function confirmPropertyTypeChange(prop: DbProperty, nextType: PropertyType, apply: () => void, closeAsker?: () => void) {
    if (nextType === prop.type) {
      apply();
      return;
    }
    restoreFocusRef.current = focusedOpener();
    if (!typeChangeIsServerConvertible(prop.type, nextType)) {
      setPending({ kind: "unsupported", propName: prop.name, nextType });
      return;
    }
    // From a table's column menu the menu closes as the card shows, and "취소" leaves nothing open, the page's body
    // focused and a typed letter landing nowhere (유형 변경 › 텍스트 pressed).
    const question = relationQuestion(prop.type, prop.config, nextType);
    if (question) {
      if (closeAsker) {
        closeAsker();
        void relationTypeChangeAgreed(prop, nextType).then(go => { if (go) apply(); });
        return;
      }
      setPending({ ...question, apply });
      return;
    }
    restoreFocusRef.current = null;
    apply();
  }

  // Cancelled, the card gives the keys back to what asked, the menu or panel
  // that asked still open under it (a row page's or the view settings'
  // property).
  function closeDialog(restoreFocus: boolean) {
    setPending(null);
    if (restoreFocus) giveFocusBack({ to: restoreFocusRef.current });
    restoreFocusRef.current = null;
  }

  function applyPending() {
    if (!pending || pending.kind === "unsupported") return;
    const { apply } = pending;
    closeDialog(false);
    apply();
  }

  // The app's one confirmation card, over the menu that asked; cancel, the
  // safe answer, takes focus.
  const typeChangeConfirmDialog = pending
    ? createPortal(
        <ConfirmCard
          message={pending.kind === "unsupported" ? t("propertyTypeChangeConfirm:unsupportedTitle") : pending.message}
          detail={pending.kind === "unsupported" ? t("propertyTypeChangeConfirm:unsupportedMessage",
            { propName: pending.propName, typeLabel: localizedPropertyTypeLabel(pending.nextType) },
          ) : pending.detail}
          confirmLabel={pending.kind === "unsupported" ? t("common:actions.close") : t("propertyTypeChangeConfirm:twoWayContinue")}
          cancelLabel={pending.kind === "unsupported" ? null : t("common:actions.cancel")}
          danger={pending.kind === "unsupported" ? false : "filled"}
          markers={{ dialog: { "data-property-type-change-confirm": pending.kind } }}
          onAnswer={(answer) => (answer === null || pending.kind === "unsupported" ? closeDialog(true) : applyPending())}
        />,
        document.body
      )
    : null;

  return { confirmPropertyTypeChange, typeChangeConfirmDialog };
}
