import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import type { useDragReorder } from "@/lib/useDragReorder";
import { ownWords } from "@/lib/textDirection";
import { DragHandleIcon } from "../icons";
import { PropertyAccessKey, PropertyAccessLock } from "./PropertyAccessMarks";
import { usePropertyDescriptionTip } from "./PropertyDescriptionTip";
import { PropertyIcon } from "./PropertyIcon";
import { PropertyWarningMark, usePropertyWarningTip } from "./RollupTargetWarning";
import { propertyWarning } from "./propertyWarnings";
import rowPageStyles from "./DatabaseRowPage.module.css";
import nameStyles from "./RowPagePropertyName.module.css";

// A property's name, with its name and description in a tip beside it while
// the pointer is over it; where the database's properties can change,
// pressing it opens the property's menu. A rollup with no value to show, for a
// reason its tip gives, ends in its ⚠ (propertyWarnings.ts).
export function RowPagePropertyName({ property, open, handle, grip, onOpenMenu, propertiesBySource }: {
  property: GraphProperty;
  open: boolean;
  /** The drag handle its icon turns into while the line is under the pointer. */
  handle?: ReturnType<ReturnType<typeof useDragReorder>["handle"]>;
  /** The name drags its line too. */
  grip?: (element: HTMLElement | null) => void;
  onOpenMenu?(rect: DOMRect): void;
  /** The properties read so far by data source, which tell whether a rollup's rolled-up property changed type. */
  propertiesBySource?: Readonly<Record<string, readonly { id: string; type: string; config?: unknown }[] | undefined>>;
}) {
  const { t } = useTranslation(["rowProperties", "databaseView"]);
  const marked = propertyWarning(property, propertiesBySource), warning = usePropertyWarningTip(marked);
  const { said, handlers, tip } = usePropertyDescriptionTip(property, "left", { nameAlone: true, delay: 500, warning });
  const name = (
    <>
      <span className={rowPageStyles.rowPropertyGlyph} aria-hidden="true"><PropertyIcon property={property} size="regular" /></span>
      <span className={nameStyles.label} data-row-property-label {...ownWords("frame")}>{property.name}</span>
      <span className={nameStyles.marks}>
        <PropertyAccessKey property={property} place="row" />
        <PropertyWarningMark warning={marked} place="row" />
        {property.access?.restricted ? <PropertyAccessLock /> : null}
      </span>
    </>
  );
  return (
    <dt ref={grip} className={rowPageStyles.rowPropertyName} aria-description={said} {...handlers}>
      {handle ? (
        <span className={rowPageStyles.rowPropertyHandle} data-row-property-handle role="button" tabIndex={-1}
          aria-label={t("databaseView:dragToMoveProperty", { name: property.name })} {...handle}
          onClick={(event) => onOpenMenu?.(event.currentTarget.parentElement!.getBoundingClientRect())}>
          <DragHandleIcon size="small" aria-hidden="true" />
        </span>
      ) : null}
      {onOpenMenu ? (
        <button type="button" className={rowPageStyles.rowPropertyNameButton} aria-haspopup="menu" aria-expanded={open}
          aria-label={t("propertyOptions", { name: property.name })} data-row-property-name
          onClick={(event) => onOpenMenu(event.currentTarget.getBoundingClientRect())}>
          {name}
        </button>
      ) : name}
      {tip}
    </dt>
  );
}
