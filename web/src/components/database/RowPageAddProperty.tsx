import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Plus } from "@/icons/leafen";
import { giveFocusBack } from "@/lib/focusGiveBack";
import type { GraphProperty } from "@/contentGraph";
import type { PropertyType } from "@/lib/types";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { NewPropertyMenu } from "./NewPropertyMenu";
import { PhoneNewPropertySheet } from "./PhoneNewPropertySheet";
import { RelationPropertyCreationDialog } from "./RelationPropertyCreationDialog";
import type { TableRelationCreation } from "./TablePropertyMenu";
import { ROW_PAGE_ADD_PROPERTY_TYPES, type NewPropertySource } from "./tableAddPropertyModel";
import rowPageStyles from "./DatabaseRowPage.module.css";

// A relation asks which database first; without a way to make one it isn't listed.
const OMIT: readonly PropertyType[] = ["relation"];
const NONE: readonly PropertyType[] = [];

/**
 * "속성 추가" under a database page's properties: a new property in one
 * column over it — a name, the icon tile, the types — and choosing one adds
 * a property of that type named as typed or for its type, whose settings
 * then open at its name; a relation first asks which database in the same
 * place, then opens its settings too. On a touch screen, a tablet's as a
 * phone's, it is a "새 속성" sheet instead, the layout's
 * (PhoneNewPropertySheet), which asks for a relation's database itself: the
 * button keeps the focus behind it.
 */
export function RowPageAddProperty({ onAdd, onRelationMade, relation, idSource }: {
  /** The data source, whose ID property dims "ID" and Verification leaves it out. */
  idSource?: NewPropertySource;
  /** Makes the property; one that opens its settings answers true, and keeps the keys. */
  onAdd(type: PropertyType, name: string, icon?: string): boolean | void;
  /** A relation made here, whose settings then open at its name. */
  onRelationMade?(propertyId: string): void;
  /** Where a relation can be made, and its database's property names, which a new one's is told apart from. */
  relation?: { databaseId: string; creation: TableRelationCreation; takenNames?: readonly string[] };
}) {
  const { t } = useTranslation(["rowProperties", "pageLayout"]);
  const touch = useSidebarLayout(true).touch;
  const [menuOpen, setMenuOpen] = useState(false);
  const [relationDraft, setRelationDraft] = useState<{ name: string; icon?: string } | null>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const omit = relation ? NONE : OMIT;

  function finish(type: PropertyType | null, name = "", icon?: string) {
    setMenuOpen(false);
    if (type === "relation" && relation) {
      setRelationDraft({ name, icon });
      return;
    }
    if (type && onAdd(type, name, icon)) return;
    giveFocusBack({ to: buttonRef.current });
  }

  function endRelation() {
    setRelationDraft(null);
    giveFocusBack({ to: buttonRef.current });
  }

  // What makes a relation here, in its window or in the sheet.
  const relationAsk = relation ? {
    context: relation.creation.context, snapshot: relation.creation.snapshot, databaseId: relation.databaseId, takenNames: relation.takenNames,
    onCreated(property: GraphProperty) {
      setMenuOpen(false);
      setRelationDraft(null);
      if (onRelationMade) onRelationMade(property.id);
      else giveFocusBack({ to: buttonRef.current });
    },
  } : undefined;

  return (
    <>
      <button ref={buttonRef} type="button" className={rowPageStyles.rowAddProperty} data-row-add-property aria-haspopup="dialog"
        aria-expanded={menuOpen} onClick={() => setMenuOpen((open) => !open)}>
        <Plus size="small" aria-hidden="true" />
        <span>{t("addProperty")}</span>
      </button>
      {menuOpen && touch ? (
        <TouchSheetLayout>
          <PhoneNewPropertySheet label={t("pageLayout:newPropertyTitle")} source={idSource} types={ROW_PAGE_ADD_PROPERTY_TYPES.filter((type) => !omit.includes(type))}
            relation={relationAsk} onCreate={(type, name, icon) => finish(type, name, icon)} onClose={() => setMenuOpen(false)}
            data={{ "data-row-add-property-menu": "" }} />
        </TouchSheetLayout>
      ) : menuOpen ? (
        <NewPropertyMenu anchor={buttonRef} label={t("newPropertyType")} idSource={idSource}
          types={ROW_PAGE_ADD_PROPERTY_TYPES.filter((type) => !omit.includes(type))}
          onCreate={(type, name, icon) => finish(type, name, icon)} onClose={() => setMenuOpen(false)}
          data={{ "data-row-add-property-menu": "" }} />
      ) : null}
      {relationDraft && relationAsk ? (
        <RelationPropertyCreationDialog {...relationAsk} anchor={buttonRef.current} initialName={relationDraft.name} initialIcon={relationDraft.icon}
          onCancel={endRelation} />
      ) : null}
    </>
  );
}
