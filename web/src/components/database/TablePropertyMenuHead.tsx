import { type RefObject, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { keyCameLast } from "@/lib/lastPress";
import { useTypedName } from "@/lib/typedName";
import { PropertyIcon, propertyOwnIcon } from "./PropertyIcon";
import { propertyNameButtonClass } from "./PropertyTypeIcon";
import { configWithDescription, propertyDescription } from "./propertyDescription";
import { type PropertyHeadChange, typedPropertyName } from "./propertyHeadChange";
import menuStyles from "./TablePropertyMenu.module.css";
import type { IconPickerAnchor } from "../page/AnchoredEmojiPicker";
import { menuIconButtonProps } from "./menuIconButton";
import { PropertyIconPicker, propertyIconPickerAnchor } from "./PropertyIconPicker";
import { DescribeButton } from "./describeButton";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";

/**
 * Whether a name typed for a property is another of its database's: the
 * screen's renaming takes no such name (TablePropertyMenuHead),
 * where an agent, an import or a form names it apart by a number. Names are
 * matched as they read, without the spaces at their ends, capitals counting.
 */
export function propertyNameTaken(typed: string | undefined, property: GraphProperty, properties: readonly GraphProperty[]) {
  const name = typedPropertyName(typed, property.name);
  return Boolean(name) && name !== property.name && properties.some((other) => other.id !== property.id
    && other.dataSourceId === property.dataSourceId && other.name.trim() === name);
}

/**
 * A column menu's head: the property's own icon, its name with an "i" at
 * its end that opens a line for the property's description under it, shown
 * whenever there is one. Enter or leaving a field keeps what it holds, and
 * the menu stays; so does closing what holds it (useTypedName): a name
 * typed in the view settings' 속성 편집 is kept after a press outside.
 * What is typed is kept on this device at each key as the change keeping
 * it makes.
 *
 * A name another property of the database has is not taken: as it is typed a
 * red line under the head says so, and Enter, leaving the field or closing
 * what holds it keeps the name it had.
 */
export function TablePropertyMenuHead({
  property,
  properties,
  readOnly,
  phone = false,
  nameRef,
  descriptionRef,
  onChange,
  onUpdate,
}: {
  property: GraphProperty;
  /** Its database's properties, whose names a rename can't take (propertyNameTaken). */
  properties: readonly GraphProperty[];
  readOnly: boolean;
  /** In a phone's sheet: the row of a white group, its name 17px (TablePropertyMenu.module.css). */
  phone?: boolean;
  nameRef: RefObject<HTMLInputElement | null>;
  descriptionRef: RefObject<HTMLTextAreaElement | null>;
  onChange(change: PropertyHeadChange): void;
  onUpdate(property: GraphProperty): void;
}) {
  const { t } = useTranslation("tableView");
  const iconButtonRef = useRef<HTMLButtonElement>(null);
  const [iconAnchor, setIconAnchor] = useState<IconPickerAnchor | null>(null);
  const description = propertyDescription(property);
  // The name as typed, for the line under the head while another property has it.
  const [typedName, setTypedName] = useState<{ id: string; value: string } | null>(null);
  const taken = typedName?.id === property.id && propertyNameTaken(typedName.value, property, properties);
  const takenLine = useId();
  const namedKept = useTypedName(property.id, "name", (name) => {
    if (!propertyNameTaken(name, property, properties)) onChange({ name });
  }, (value) => {
    const name = typedPropertyName(value, property.name);
    return name && name !== property.name && !propertyNameTaken(name, property, properties)
      ? [{ kind: "upsertProperty", property: { ...property, name } }] : null;
  }, { now: property.name, field: nameRef });
  const describedKept = useTypedName(property.id, "description", (value) => onChange({ description: value }), (value) => {
    const written = value.trim();
    return written !== description ? [{ kind: "upsertProperty", property: { ...property, config: configWithDescription(property.config, written) } }] : null;
  }, { now: description, field: descriptionRef });
  // The description's line shows once ⓘ is pressed, a written one too, and
  // then stays while the menu is open, even as it is cleared.
  const [describing, setDescribing] = useState(false);
  const showDescription = describing;
  // Closed, the icon picker gives its button the keys back. Escape on one
  // pressed open gives them to the column menu instead, its lit row (the last
  // one pointed at) ringed and a typed letter landing nowhere. Opened from
  // the keys, Escape still gives its button the keys back.
  const iconOpenedByKey = useRef(false);
  function closeIconPicker(restore = true) {
    setIconAnchor(null);
    const button = iconButtonRef.current;
    const menu = restore ? null : button?.closest<HTMLElement>("[data-table-property-menu]");
    giveFocusBack({ to: menu ?? button, keepScroll: true });
  }
  const escapeIconPicker = () => closeIconPicker(iconOpenedByKey.current);
  return (
    <>
      <div className={menuStyles.head} data-phone={phone || undefined} data-name-refused={taken || undefined} data-property-edit-head>
        {/* The property's own icon: an icon picker of the built-in icons
            alone, with "제거" back to the type's icon. */}
        <button ref={iconButtonRef} type="button" className={`${menuStyles.headIcon} ${propertyNameButtonClass}`} disabled={readOnly}
          {...menuIconButtonProps(t("changePropertyIcon"), iconAnchor !== null)} data-property-icon-button
          onClick={(event) => {
            iconOpenedByKey.current = keyCameLast();
            setIconAnchor(propertyIconPickerAnchor(event.currentTarget));
          }}>
          <PropertyIcon property={property} size="regular" />
        </button>
        <span className={menuStyles.nameBox}>
          {/* Taken, it keeps its own rings, blue typed in; the reason is the red line under the head. */}
          <input ref={nameRef} key={property.id} className={menuStyles.name} defaultValue={property.name}
            aria-label={t("propertyName")} disabled={readOnly} aria-invalid={taken || undefined} aria-describedby={taken ? takenLine : undefined}
            data-own-refusal onChange={(event) => {
              setTypedName({ id: property.id, value: event.currentTarget.value });
              namedKept.typed(event.currentTarget.value, event);
            }}
            onKeyDown={(event) => {
              if (!fieldEnter(event)) return;
              event.preventDefault();
              namedKept.saved(event.currentTarget.value);
            }}
            onBlur={(event) => namedKept.saved(event.target.value)} />
          <DescribeButton className={menuStyles.describe} disabled={readOnly}
            name={t("addPropertyDescription")} open={showDescription} data-property-description-button
            onClick={() => {
              setDescribing(true);
              focusOpenedField(() => descriptionRef.current);
            }} />
        </span>
        {taken ? (
          <div id={takenLine} className={menuStyles.nameRefused} role="alert" data-property-name-refused>
            {t("propertyNameTaken", { name: typedName?.value.trim() })}
          </div>
        ) : null}
      </div>
      {showDescription && (
        <textarea ref={descriptionRef} key={property.id} className={menuStyles.description} defaultValue={description} data-phone={phone || undefined}
          rows={1} maxLength={2000} disabled={readOnly} data-property-description
          aria-label={t("propertyDescription")} placeholder={t("propertyDescriptionPlaceholder")}
          onChange={(event) => describedKept.typed(event.currentTarget.value, event)}
          onKeyDown={(event) => {
            if (!fieldEnter(event) || event.shiftKey) return;
            event.preventDefault();
            describedKept.saved(event.currentTarget.value);
          }}
          onBlur={(event) => describedKept.saved(event.target.value)} />
      )}
      {iconAnchor ? (
        <PropertyIconPicker anchor={iconAnchor} marker="property-icon-picker" onClose={() => (keyCameLast() ? escapeIconPicker() : closeIconPicker())}
          picker={{
            label: t("changePropertyIcon"), returnFocusFromKeysOnly: true,
            onPickBuiltInIcon: (icon) => {
              onUpdate({ ...property, config: { ...property.config, icon } });
              closeIconPicker();
            },
            onRemove: () => {
              if (propertyOwnIcon(property)) {
                const { icon: _removed, ...config } = property.config;
                onUpdate({ ...property, config });
              }
              closeIconPicker();
            },
          }} />
      ) : null}
    </>
  );
}
