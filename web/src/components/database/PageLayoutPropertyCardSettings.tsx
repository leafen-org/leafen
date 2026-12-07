import type { GraphProperty } from "@/contentGraph";
import type { PageLayoutCardStyle, PageLayoutModule } from "@/lib/databasePageLayout";
import type { PropertyType } from "@/lib/types";
import { DatabasePropertyEditPanel, type DatabasePropertyEditing } from "./DatabasePropertyEditPanel";
import { PageLayoutCardStylePicker } from "./PageLayoutCardStylePicker";
import { propertyTypeLabel } from "./propertyTypes";
import popoverStyles from "./PageLayoutCardPopover.module.css";

/**
 * A property card's settings in the layout builder, over its moves: a
 * desktop's under its type (Notion's, seen 2026-11-12: "숫자" over a
 * number's), the property's own settings, then a files or number
 * property's card "스타일" (Notion's, seen 2026-12-06 at 1440 and at 411:
 * a number's under its display options).
 */
export function PageLayoutPropertyCardSettings({ property, module, editing, phone = false, onStyle, onClose }: {
  property: GraphProperty;
  module: Extract<PageLayoutModule, { kind: "property" }>;
  editing: DatabasePropertyEditing;
  phone?: boolean;
  onStyle(style: PageLayoutCardStyle): void;
  onClose(): void;
}) {
  return <>
    {phone ? null : <div className={`${popoverStyles.head} ${popoverStyles.typeHead}`}><span>{propertyTypeLabel(property.type as PropertyType)}</span></div>}
    <DatabasePropertyEditPanel property={property} editing={editing} layoutCard layoutBuilder onClose={onClose} />
    {property.type === "files" || property.type === "number"
      ? <PageLayoutCardStylePicker kind={property.type} value={module.style} phone={phone} onChange={onStyle} /> : null}
  </>;
}
