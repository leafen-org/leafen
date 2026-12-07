import { useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import { PageLayoutIcon } from "@/icons/leafen";
import type { DatabasePropertyEditing } from "./DatabasePropertyEditPanel";
import { RowPagePropertyMenu } from "./RowPagePropertyMenu";

// Where a property just made is listed: a desktop card's settings, a phone's sheet of them.
const MADE_ROW_PLACES = ["[data-layout-card-popover]", "[data-layout-module-sheet]"];

/**
 * A property's menu in the builder's settings, as Notion's. One made by a
 * "속성 추가" there opens its own settings once its row is drawn: on a
 * desktop its menu under its row (seen 2026-11-01), on a phone its "속성
 * 편집" sheet over the group's, which shows again once it closes (seen
 * 2026-12-05 in Android Chrome at 411), over the whole screen and with no
 * "속성 복제" or "속성 삭제" (RowPagePropertyMenu inLayoutBuilder). A row of
 * the property group's list, pressed, opens the menu under it, a phone's half
 * sheet over the group's (seen 2026-12-05 in Chrome 1440 and on the A90's
 * Chrome at 411), the title's pinned and unpinned rows alike (seen 2026-12-05
 * in Chrome 1440). Its "레이아웃에 추가" makes the property a card of its
 * own, faded where it is one already (seen 2026-12-05).
 */
export function usePageLayoutMadeProperty({ properties, editing, carded, onAddToLayout }: {
  properties: readonly GraphProperty[];
  editing?: DatabasePropertyEditing;
  /** The properties that are a card of their own (pageLayoutCardedProperties). */
  carded: ReadonlySet<string> | null;
  onAddToLayout(propertyId: string): void;
}) {
  const { t } = useTranslation("pageLayout");
  const [made, setMade] = useState<{ id: string; anchor: DOMRect; listed?: boolean } | null>(null);
  const madeId = useRef<string | null>(null);
  // Looked for after each drawing until its row is there.
  useLayoutEffect(() => {
    const id = madeId.current;
    const row = id ? document.querySelector<HTMLElement>(MADE_ROW_PLACES.map((place) => `${place} [data-layout-list-property="${CSS.escape(id)}"]`).join(", ")) : null;
    if (!id || !row) return;
    madeId.current = null;
    setMade({ id, anchor: row.getBoundingClientRect() });
  });
  const property = made ? properties.find((candidate) => candidate.id === made.id) : undefined;
  const menu = property && made && editing ? (
    <RowPagePropertyMenu key={property.id} property={property} anchor={made.anchor} editing={editing} opened={made.listed ? undefined : "new"} inLayoutBuilder
      inLayoutList={made.listed}
      extraActions={[{ key: "addToLayout", label: t("addToLayout"), icon: <PageLayoutIcon size="regular" />, disabled: carded?.has(property.id),
        run: () => { setMade(null); onAddToLayout(property.id); } }]}
      onClose={() => setMade(null)} />
  ) : null;
  return {
    /** The property just made, whose settings open once its row is drawn. */
    expect: (id: string) => { madeId.current = id; },
    /** A listed property's menu, under its row. */
    open: (id: string, row: HTMLElement) => setMade({ id, anchor: row.getBoundingClientRect(), listed: true }),
    close: () => setMade(null),
    menu,
  };
}
