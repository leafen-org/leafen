import { useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import type { GraphProperty, GraphView } from "@/contentGraph";
import { Plus } from "@/icons/leafen";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { DbProperty, FilterGroup, ViewFilter } from "@/lib/types";
import { useDragReorder } from "@/lib/useDragReorder";
import {
  conditionalColorHasOneCondition,
  conditionalColorSettings,
  newConditionalColorSetting,
  type ConditionalColorSetting,
} from "./conditionalColorModel";
import { FilterGroupEditor, databasePropertyOptions, defaultOperator, defaultValue } from "./DatabaseFilterEditors";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { updateFilterGroupAt } from "./databaseToolbarModel";
import { databaseViewLabels } from "./databaseViewLabels";
import { ConditionalColorCard } from "./ConditionalColorCard";
import { ConditionalColorPreview } from "./ConditionalColorPreview";
import { ConditionalColorPropertySheet, ConditionalColorSheet } from "./ConditionalColorSheet";
import { DatabasePropertyPicker } from "./DatabasePropertyPicker";
import { withFilterRemoved, withGroupRemoved, withNextFilterAdded, withNextGroupAdded } from "./filterGroupTerms";
import cardStyles from "./ConditionalColorMenu.module.css";
import filterStyles from "./filterGroups.module.css";
import styles from "./databaseSheet";
import { fieldEscape } from "@/lib/fieldKeyBoundary";

const COLOR_DRAG = "application/x-leafen-conditional-color";

function colorSettingId() {
  return `color-${Math.random().toString(36).slice(2, 10)}`;
}

const CONDITIONAL_COLOR_SKIPPED: ReadonlySet<string> = new Set(["unique_id", "url", "email", "phone", "files", "place", "button"]);

/** The properties a new setting colors by, 4 under its button (over it where there is no room under): a 258 window
 * holding the search 12 in and the rows 4 in, 4 under the last, as the filter's "+ 필터" window holds them. Escape gives
 * the button the keys back, ringed. */
function AddSetting({ label, first, properties, onPick }: {
  label: string; first: boolean; properties: DbProperty[]; onPick(property: DbProperty): void;
}) {
  const labels = databaseViewLabels();
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null), pickerRef = useRef<HTMLDivElement>(null);
  const close = (restore = false) => { setOpen(false); if (restore) buttonRef.current?.focus({ preventScroll: true }); };
  const place = usePopoverPlacement(pickerRef, open ? (size, viewport) => placeAround(popoverRectOf(buttonRef.current)!, size, viewport,
    { gap: 4, align: "start", alignFallback: true }) : null, [open], undefined,
  { kind: "menu", restoreFocus: false, onEscape: () => close(true), onOutsidePress: () => close(), inside: () => [buttonRef.current] });
  return <>
    <button ref={buttonRef} type="button" className={first ? cardStyles.addFirst : cardStyles.addMore} data-conditional-color-add
      data-first={first ? "true" : undefined} disabled={!properties.length} aria-haspopup="dialog" aria-expanded={open}
      onClick={() => setOpen(!open)}>
      <Plus size="small" trim aria-hidden="true" /><span>{label}</span>
    </button>
    {open && typeof document !== "undefined" && createPortal(
      <div ref={pickerRef} role="dialog" aria-label={labels.searchProperties} className={cardStyles.picker} data-property-picker-window=""
        style={{ position: "fixed", ...popoverPlacementStyle(place) }} onKeyDown={(event) => {
          if (fieldEscape(event)) { event.preventDefault(); event.stopPropagation(); close(true); }
        }}>
        <DatabasePropertyPicker placeholder={labels.searchProperties} properties={properties}
          onPick={(picked) => {
            const property = properties.find(({ id }) => id === picked.id);
            if (property) onPick(property);
            close(true);
          }} />
      </div>, document.body)}
  </>;
}

/**
 * The Conditional color menu: with no settings, a preview, a line on
 * what it does and a blue "새로운 색상 설정하기"; else a card per setting and
 * "+ 더 추가하기" under them, each asking first for the property it
 * colors by.
 */
export function ConditionalColorMenu({
  view,
  properties,
  dbProperties,
  filterSnapshot,
  heading = true,
  sheet,
  onUpdateView,
}: {
  view: GraphView;
  properties: readonly GraphProperty[];
  dbProperties: DbProperty[];
  filterSnapshot: DatabaseFilterSnapshot;
  /** Whether it names itself; the view settings panel's heading does it there. */
  heading?: boolean;
  /** In a phone's settings sheet, its settings (ConditionalColorSheet). */
  sheet?: boolean;
  onUpdateView(view: GraphView): void;
}) {
  const labels = databaseViewLabels();
  const [adding, setAdding] = useState(false);
  const screenRef = useRef<HTMLDivElement>(null);
  // Opened, its last card whose value is typed (a number's or words') has the caret at that value's end, so
  // the rule being written goes on where it was left; with none, the focus stays where the screen put it.
  useLayoutEffect(() => {
    if (sheet) return;
    const fields = screenRef.current?.querySelectorAll<HTMLInputElement>("[data-conditional-color] [data-filter-typed-value] input");
    const field = fields?.[fields.length - 1];
    if (!field) return;
    field.focus();
    field.setSelectionRange(field.value.length, field.value.length);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps -- only as the screen opens
  const settings = conditionalColorSettings(view.config);
  const commit = (next: ConditionalColorSetting[]) => onUpdateView({
    ...view, config: { ...view.config, conditionalColors: next.length ? next : undefined },
  });
  const change = (id: string, patch: (setting: ConditionalColorSetting) => ConditionalColorSetting) =>
    commit(settings.map((setting) => setting.id === id ? patch(setting) : setting));
  const keys = settings.map(({ id }) => id);
  const reorder = useDragReorder(COLOR_DRAG, (sourceId, targetId, side) => {
    const order = keys.filter((key) => key !== sourceId);
    order.splice(order.indexOf(targetId) + (side === "after" ? 1 : 0), 0, sourceId);
    commit(order.map((key) => settings[keys.indexOf(key)]));
  }, { live: true });
  // An ID, a link, an email, a phone number, files, a place or a button colors nothing.
  const shown = dbProperties.filter(({ id, type }) => !CONDITIONAL_COLOR_SKIPPED.has(type) && properties.some((property) => property.id === id));
  const addable = shown.length ? shown : dbProperties;
  const addFor = (property: DbProperty) => commit([...settings, newConditionalColorSetting(property, colorSettingId(), dbProperties)]);
  if (sheet && settings.length > 0) {
    return <ConditionalColorSheet view={view} settings={settings} dbProperties={dbProperties} addable={addable} filterSnapshot={filterSnapshot}
      onCommit={commit} onAdd={addFor} />;
  }
  return (
    <div ref={screenRef} className={sheet ? cardStyles.sheet : cardStyles.screen} data-heading={heading ? "" : undefined}>
      {heading && <div className={styles.toolbarMenuLabel}>{labels.conditionalColor}</div>}
      {settings.length === 0 && <ConditionalColorPreview className={sheet ? styles.conditionalColorPreview : cardStyles.preview} layout={view.type} />}
      {settings.length === 0 && (
        <div className={sheet ? styles.layoutGroupLabel : cardStyles.emptyText} data-conditional-color-empty>{labels.conditionalColorEmpty}</div>
      )}
      {settings.length > 0 && (
        <div className={cardStyles.cards} data-conditional-colors>
          {settings.map((setting, index) => {
            const tree = setting.filterGroup;
            const edit = (next: FilterGroup) => change(setting.id, (current) => ({ ...current, filterGroup: next }));
            const target = dbProperties.find(({ id }) => id === setting.propertyId) ?? dbProperties[0];
            // A rule or group added starts as the advanced filter's do: a copy of the group's last rule (the setting's
            // property's empty rule in a group with none), a new group joining the other way from its parent.
            const first = () => target
              ? { propertyId: target.id, operator: defaultOperator(target, dbProperties), value: defaultValue(target, dbProperties) } : undefined;
            const conditions = conditionalColorHasOneCondition(setting) ? undefined : (
              <FilterGroupEditor group={tree} path={[]} props={dbProperties} snapshot={filterSnapshot}
                propertyOptions={databasePropertyOptions(dbProperties)}
                onSetConjunction={(path, conjunction) => edit(updateFilterGroupAt(tree, path, (group) => ({ ...group, conjunction })))}
                onUpdateFilter={(path, filterIndex, patch) => edit(updateFilterGroupAt(tree, path, (group) => ({
                  ...group, filters: group.filters.map((filter, current) => current === filterIndex ? { ...filter, ...patch } as ViewFilter : filter),
                })))}
                onRemoveFilter={(path, filterIndex) => edit(updateFilterGroupAt(tree, path, (group) => withFilterRemoved(group, filterIndex)))}
                onRemoveGroup={(path, groupIndex) => edit(updateFilterGroupAt(tree, path, (group) => withGroupRemoved(group, groupIndex)))}
                onEdit={(path, next) => edit(updateFilterGroupAt(tree, path, next))}
                onAddFilter={(path) => edit(updateFilterGroupAt(tree, path, (group) => withNextFilterAdded(group, first)))}
                onAddGroup={(path) => edit(updateFilterGroupAt(tree, path, (group) => withNextGroupAdded(group, first)))} />
            );
            return (
              <ConditionalColorCard key={setting.id} view={view} setting={setting} index={index} dbProperties={dbProperties}
                filterSnapshot={filterSnapshot} reorder={reorder} handle={{ above: keys[index - 1], below: keys[index + 1] }}
                conditions={conditions} onChange={(patch) => change(setting.id, patch)}
                onDelete={() => commit(settings.filter((current) => current.id !== setting.id))} />
            );
          })}
        </div>
      )}
      {sheet ? (
        <button type="button" className={filterStyles.addBtn} data-conditional-color-add data-first="true" disabled={!addable.length}
          onClick={() => setAdding(true)}>
          <Plus size="tiny" aria-hidden="true" />{labels.conditionalColorNew}
        </button>
      ) : (
        <AddSetting label={settings.length ? labels.conditionalColorAddMore : labels.conditionalColorNew} first={settings.length === 0}
          properties={addable} onPick={addFor} />
      )}
      {adding && <ConditionalColorPropertySheet properties={addable} onPick={addFor} onClose={() => setAdding(false)} />}
    </div>
  );
}
