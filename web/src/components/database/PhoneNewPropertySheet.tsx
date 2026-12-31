import { useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { PropertyType } from "@/lib/types";
import { Search } from "@/icons/leafen";
import { PhoneSheet, PhoneSheetGroup, phoneSheetStyles } from "../shell/PhoneSheet";
import { propertyTypesInParts } from "@/lib/menuChoiceParts";
import { menuPartTitle, type MenuPartName } from "../MenuPartTitle";
import { BuiltInIconGlyph } from "../page/PageIcon";
import { parseNativeIconValue } from "../page/nativeIcons";
import type { IconPickerAnchor } from "../page/AnchoredEmojiPicker";
import { propertyNameButtonClass, PropertyTypeIcon } from "./PropertyTypeIcon";
import { PropertyIconPicker, propertyIconPickerAnchor } from "./PropertyIconPicker";
import { PropertyTypeSearchToggle } from "./PropertyTypeSearchToggle";
import { menuIconButtonProps } from "./menuIconButton";
import { useNewPropertyTypeRule } from "./newPropertyTypeRule";
import { propertyTypeFound, propertyTypeLabel } from "./propertyTypes";
import type { NewPropertySource } from "./tableAddPropertyModel";
import { PhoneRelationCreation } from "./PhoneRelationCreation";
import type { RelationCreationAsk } from "./useRelationCreation";
import { useEnglishAlsoRead } from "@/i18n/englishAlsoRead";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import styles from "./PageLayoutAddMenu.module.css";
import phoneStyles from "./PhonePageLayoutBuilder.module.css";
import menuStyles from "./TablePropertyMenu.module.css";
import sheetStyles from "./PageLayoutNewPropertySheet.module.css";

/**
 * A new property on a touch screen, a "새 속성" sheet wherever one is made by
 * name and type — a database page's "속성 추가" and a layout's title or property
 * group's: the name's row starts with the boxed button that picks its icon,
 * then "유형" with its 🔍 over the types, their marks bare. The name waits for a
 * tap, no keyboard raised over the types, and none rises once an icon is
 * picked either, the focus left where the card found it (PageIconPicker). A
 * type picked makes the property named as typed, else for its type, with the
 * icon picked; the ID type is dimmed where the database has one
 * (useNewPropertyTypeRule). A relation asks which database it is to in the
 * same sheet, "‹" back to these types as they were left
 * (PhoneRelationCreation).
 */
export function PhoneNewPropertySheet({ label, types, source, relation, onCreate, onClose, data }: {
  label: string;
  /** The types offered, in the order for where it opens. */
  types: readonly PropertyType[];
  /** The data source, whose ID property dims "ID" and Verification leaves it out. */
  source?: NewPropertySource;
  /** Where a relation is made; what it makes takes the name typed and the icon picked here. */
  relation?: Omit<RelationCreationAsk, "initialName" | "initialIcon">;
  onCreate(type: PropertyType, name: string, icon?: string): void;
  onClose(): void;
  data: Record<`data-${string}`, string>;
}) {
  const { t } = useTranslation(["pageLayout", "tableView"]);
  const [name, setName] = useState("");
  const [icon, setIcon] = useState<string | null>(null);
  const [iconAnchor, setIconAnchor] = useState<IconPickerAnchor | null>(null);
  const [typeQuery, setTypeQuery] = useState<string | null>(null);
  // The relation's screens over the types, and how far down the types were as it was chosen.
  const [relating, setRelating] = useState(false);
  const typesRef = useRef<HTMLDivElement>(null), typesAt = useRef(0);
  useLayoutEffect(() => { if (!relating && typesRef.current?.parentElement) typesRef.current.parentElement.scrollTop = typesAt.current; }, [relating]);
  const { leftOut, idDimmed } = useNewPropertyTypeRule(source, Boolean(source));
  // The types' English names (propertyTypeFound), asked for as a search is typed: it is drawn again as they come.
  useEnglishAlsoRead(Boolean(typeQuery?.trim()));
  // In their parts (propertyTypesInParts), each a white group; those a search finds in one, as it finds them.
  const offered = types.filter((type) => !leftOut.includes(type));
  const parts: { title?: MenuPartName; rows: readonly PropertyType[] }[] = typeQuery ? [{ rows: offered.filter((type) => propertyTypeFound(type, typeQuery)) }]
    : propertyTypesInParts(offered, (type) => type);
  const chosenIcon = icon ? parseNativeIconValue(icon) : undefined;
  function choose(type: PropertyType) {
    if (type !== "relation" || !relation) return onCreate(type, name, icon ?? undefined);
    typesAt.current = typesRef.current?.parentElement?.scrollTop ?? 0;
    setRelating(true);
  }
  return (
    <PhoneSheet title={label} onClose={onClose} data={data}>
      {relating && relation ? (
        <PhoneRelationCreation {...relation} initialName={name} initialIcon={icon ?? undefined} onBack={() => setRelating(false)} />
      ) : (
      <div ref={typesRef} className={phoneSheetStyles.stack}>
        <PhoneSheetGroup>
          <div className={`${phoneStyles.searchRow} ${sheetStyles.nameRow}`}>
            <button type="button" className={`${menuStyles.headIcon} ${propertyNameButtonClass} ${sheetStyles.iconButton}`}
              {...menuIconButtonProps(t("tableView:changePropertyIcon"), iconAnchor !== null)} data-new-property-icon-button
              onClick={(event) => setIconAnchor(propertyIconPickerAnchor(event.currentTarget))}>
              {chosenIcon ? <BuiltInIconGlyph icon={chosenIcon} size={18} /> : <PropertyTypeIcon type="rich_text" size="regular" />}
            </button>
            <input autoFocus={fieldFocusOnOpen()} className={phoneStyles.search} value={name} placeholder={t("propertyName")} aria-label={t("propertyName")}
              onChange={(event) => setName(event.target.value)} data-layout-new-property-name />
          </div>
        </PhoneSheetGroup>
        {parts.map((part, index) => (
        <PhoneSheetGroup key={index} label={<>
          {index > 0 ? null : <div className={styles.typeHeadPhone}>
            <span>{t("propertyType")}</span>
            <PropertyTypeSearchToggle label={t("searchTypes")} open={typeQuery !== null}
              onClick={() => setTypeQuery((current) => current === null ? "" : null)} data={{ "data-layout-type-search-button": "" }} />
          </div>}
          {part.title ? <div>{menuPartTitle(part.title)}</div> : null}
        </>}>
          {typeQuery === null || index > 0 ? null : (
            <label className={phoneStyles.searchRow}>
              <Search size="page" aria-hidden="true" />
              <input autoFocus={fieldFocusOnOpen()} className={phoneStyles.search} value={typeQuery} placeholder={t("searchingTypes")} aria-label={t("searchTypes")}
                onChange={(event) => setTypeQuery(event.target.value)} data-layout-type-search />
            </label>
          )}
          {part.rows.map((type) => {
            const dimmed = idDimmed && type === "unique_id";
            return (
              <button key={type} type="button" className={`${phoneStyles.addRow} ${sheetStyles.typeRow}`} aria-disabled={dimmed || undefined}
                onClick={() => { if (!dimmed) choose(type); }} data-layout-add-type={type}>
                <span className={sheetStyles.typeMark} aria-hidden="true"><PropertyTypeIcon type={type} size="regular" /></span>
                <span className={phoneStyles.addText}><span>{propertyTypeLabel(type)}</span></span>
              </button>
            );
          })}
        </PhoneSheetGroup>
        ))}
        {parts.every((part) => part.rows.length === 0) ? <p className={phoneStyles.empty}>{t("noResults")}</p> : null}
        {iconAnchor ? (
          <PropertyIconPicker anchor={iconAnchor} marker="new-property-icon-picker" onClose={() => setIconAnchor(null)}
            picker={{
              label: t("tableView:changePropertyIcon"),
              onPickBuiltInIcon: (picked) => { setIcon(picked); setIconAnchor(null); },
              onRemove: () => { setIcon(null); setIconAnchor(null); },
            }} />
        ) : null}
      </div>
      )}
    </PhoneSheet>
  );
}
