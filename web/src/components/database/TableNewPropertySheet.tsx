import { createContext, useContext } from "react";
import { useTranslation } from "react-i18next";
import { TouchSheetLayout } from "@/components/shell/AppShell";
import type { PropertyType } from "@/lib/types";
import { PhoneNewPropertySheet } from "./PhoneNewPropertySheet";
import { ROW_PAGE_ADD_PROPERTY_TYPES, type NewPropertySource } from "./tableAddPropertyModel";
import type { RelationCreationAsk } from "./useRelationCreation";

const NONE: readonly PropertyType[] = [];

/** Where the table's new relation is made and what follows it, its column beside the one it was inserted at or last. */
export const TableNewRelationContext = createContext<Omit<RelationCreationAsk, "initialName" | "initialIcon"> | undefined>(undefined);

/**
 * A new column on a touch screen wider than a phone: the "새 속성" sheet a
 * database page's "속성 추가" opens there (PhoneNewPropertySheet), its types in
 * the same order, from the header's "+" and a column's "왼쪽에 삽입" and
 * "오른쪽에 삽입" alike. A type chosen finishes it with the name typed and the
 * icon picked; a relation is made in the sheet, and finishes it as "made".
 */
export function TableNewPropertySheet({ omit = NONE, idSource, marker, onFinish }: {
  omit?: readonly PropertyType[];
  idSource?: NewPropertySource;
  marker: "data-table-add-property-menu" | "data-table-insert-property";
  onFinish(chosen: { type: PropertyType; name: string; icon?: string } | "made" | null): void;
}) {
  const { t } = useTranslation("pageLayout");
  const relation = useContext(TableNewRelationContext);
  return (
    <TouchSheetLayout>
      <PhoneNewPropertySheet label={t("newPropertyTitle")} source={idSource} types={ROW_PAGE_ADD_PROPERTY_TYPES.filter((type) => !omit.includes(type))}
        relation={relation && { ...relation, onCreated(property) { relation.onCreated?.(property); onFinish("made"); } }}
        onCreate={(type, name, icon) => onFinish({ type, name, ...(icon ? { icon } : {}) })} onClose={() => onFinish(null)} data={{ [marker]: "" }} />
    </TouchSheetLayout>
  );
}
