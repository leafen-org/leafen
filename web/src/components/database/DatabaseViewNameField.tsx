import { useRef, useState } from "react";
import { useTypedOver } from "../../../../shared-web/src/typedOver";
import { leftSaying } from "../../../../shared-web/src/writtenTogether";
import type { GraphView } from "@/contentGraph";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { useTypedName } from "@/lib/typedName";
import { AnchoredIconPicker } from "../page/AnchoredEmojiPicker";
import { databaseViewLabels } from "./databaseViewLabels";
import { DescribeButton } from "./describeButton";
import { menuIconButtonProps } from "./menuIconButton";
import { ViewIcon, viewOwnName } from "./databaseViewShared";
import styles from "./DatabaseViewSettingsPanel.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { isDashboardWidget } from "@/lib/dashboardLayout";

/**
 * The view settings' first line: the view's icon, its name, and an "i" that
 * opens a line for its description under it.
 */
export function DatabaseViewNameField({ view, newView, locked, describable = true, onRename, onDone, onUpdateConfig }: {
  view: GraphView;
  newView: boolean;
  locked: boolean;
  /** Whether its name takes a description ("i"): a form's doesn't. */
  describable?: boolean;
  onRename(name: string): void;
  /** A new view's "완료" (or a chart's "차트 편집"), which Enter in its name presses too. */
  onDone?(): void;
  onUpdateConfig?(patch: Record<string, unknown>): void;
}) {
  const labels = databaseViewLabels();
  // A view never named has no name of its own: the field is empty over its
  // placeholder.
  const ownName = viewOwnName(view);
  const [viewName, setViewName, given] = useTypedOver(newView ? "" : ownName, view.id);
  const description = typeof view.config.description === "string" ? view.config.description : "";
  // Once opened, the description's line stays while the panel is open.
  const [describing, setDescribing] = useState(false);
  const showDescription = describable && (describing || description !== "");
  const descriptionRef = useRef<HTMLTextAreaElement>(null);
  const [iconAnchor, setIconAnchor] = useState<{ top: number; bottom: number; left: number; right: number } | null>(null);
  const described = useTypedName(view.id, "description", (value) => { if (value !== description) onUpdateConfig?.({ description: value || undefined }); },
    undefined, { now: description, field: descriptionRef });
  // The name the field's words are typed on: what another calls the view meanwhile stays in what is saved (writtenTogether.ts).
  const nameOn = useRef(ownName);
  // The name is kept as typed, spaces too.
  const rename = (value: string) => {
    const said = newView ? value : leftSaying(nameOn.current, value, ownName) ?? ownName;
    if (said !== value) setViewName(said);
    given(said);
    namedKept.saved(said);
  };
  // It is kept too when the settings close another way, or turn to another view, and on this device at
  // each key (useTypedName). A new view's name isn't: its "새 보기" closed by a press outside or Escape
  // leaves it unnamed, its layout's name on its tab; Enter or "완료" names it.
  const namedKept = useTypedName(view.id, "name", (value) => { if (value !== ownName) onRename(value); },
    (value) => (value === ownName ? null : [{ kind: "upsertView", view: { ...view, name: value } }]));
  return (
    <>
      {/* The view's icon ("제거" back to its type's; named "아이콘 바꾸기" with no tip, menuIconButtonProps), its
          name, and an "i" that opens a line for its description under it. A dashboard widget's view, whose head
          names it with no icon, has no icon to change: its name stands alone. */}
      <div className={styles.viewName}>
        {isDashboardWidget(view) ? null : <button type="button" className={styles.viewIconButton} disabled={locked || !onUpdateConfig}
          {...menuIconButtonProps(labels.changeIcon, iconAnchor !== null)} data-view-icon-button onClick={(event) => {
            const rect = event.currentTarget.getBoundingClientRect();
            setIconAnchor({ top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right });
          }}>
          <ViewIcon view={view} size="regular" />
        </button>}
        <span className={styles.viewNameBox}>
          {/* Enter or leaving the field keeps the name, as the view's tab does; in a new view Enter is its "완료"
              too, the panel turning to the view's settings. A new view's name takes the focus, but not on a touch
              screen: a phone's "새 보기" opens with the keyboard down. */}
          <input key={view.id} autoFocus={newView && fieldFocusOnOpen()} data-view-settings-name placeholder={labels.viewName}
            value={viewName} onChange={event => {
              if (viewName === ownName) nameOn.current = ownName;
              setViewName(event.currentTarget.value);
              if (!newView) namedKept.typed(event.currentTarget.value);
            }}
            aria-label={labels.viewName} disabled={locked}
            onFocus={event => event.currentTarget.select()}
            onKeyDown={(event) => {
              if (!fieldEnter(event)) return;
              event.preventDefault();
              rename(event.currentTarget.value);
              if (newView) onDone?.();
            }}
            onBlur={(event) => rename(event.target.value)} />
          {!newView && describable && <DescribeButton className={styles.describe} disabled={locked || !onUpdateConfig}
            name={labels.addViewDescription} open={showDescription} data-view-description-button onClick={() => {
              setDescribing(true);
              focusOpenedField(() => descriptionRef.current);
            }} />}
        </span>
      </div>
      {showDescription && (
        <textarea ref={descriptionRef} key={`${view.id}:description`} className={styles.viewDescription} rows={1} maxLength={2000}
          defaultValue={description} disabled={locked} aria-label={labels.viewDescription} placeholder={labels.viewDescriptionPlaceholder}
          data-view-description
          onKeyDown={(event) => {
            if (!fieldEnter(event) || event.shiftKey) return;
            event.preventDefault();
            described.saved(event.currentTarget.value.trim());
          }}
          onChange={(event) => described.typed(event.currentTarget.value.trim(), event)}
          onBlur={(event) => described.saved(event.target.value.trim())} />
      )}
      {iconAnchor && onUpdateConfig ? (
        <AnchoredIconPicker anchor={iconAnchor} marker="view-icon-picker" onClose={() => setIconAnchor(null)}
          picker={{
            label: labels.viewIcon, current: typeof view.config.icon === "string" ? view.config.icon : undefined,
            // An emoji too: view icons take one.
            onPick: (emoji: string) => { onUpdateConfig({ icon: emoji }); setIconAnchor(null); },
            onPickBuiltInIcon: (icon) => { onUpdateConfig({ icon }); setIconAnchor(null); },
            onRemove: () => { if (typeof view.config.icon === "string") onUpdateConfig({ icon: undefined }); setIconAnchor(null); },
          }} />
      ) : null}
    </>
  );
}
