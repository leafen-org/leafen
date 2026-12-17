import { useRef } from "react";
import { CheckIcon } from "@/icons/leafen";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { mergeStyleModules } from "@/lib/styleModules";
import { databaseViewLabels } from "./databaseViewLabels";
import barStyles from "./DatabaseQuickFilterBar.module.css";
import editorStyles from "./DatabaseQuickFilterEditor.module.css";

const styles = mergeStyleModules(barStyles, editorStyles);

/**
 * A checkbox filter's two states as a menu: 28px rows a pixel apart,
 * unchecked first, the first lit as it opens, the chosen one ticked, and
 * "지우기" under a line while one is chosen. The pill's editor holds it
 * under its head and gives it the focus; a touch screen's middle window
 * holds it over the filter's sheet and leaves the focus where it was
 * (`keepFocus`).
 */
export function CheckboxFilterStates({ name, chosen, keepFocus = false, className, onChoose, onClear }: {
  /** The property's name, naming the menu. */
  name: string;
  chosen: boolean | undefined;
  keepFocus?: boolean;
  className?: string;
  onChoose(state: boolean): void;
  onClear(): void;
}) {
  const labels = databaseViewLabels();
  const menuRef = useRef<HTMLDivElement>(null);
  const items: (boolean | "clear")[] = [false, true, ...(chosen === undefined ? [] : ["clear" as const])];
  const menu = useNativeMenu({ items, open: true, menuRef, highlightOnOpen: true, focusOnOpen: !keepFocus,
    label: labels.filterValueFor(name), keyOf: String,
    textOf: (state) => state === "clear" ? labels.clearValue : state ? labels.checked : labels.unchecked,
    onAction: (state) => (state === "clear" ? onClear() : onChoose(state)) });
  return (
    <div {...menu.menuProps} ref={menuRef} className={className ? `${styles.editorChoices} ${className}` : styles.editorChoices} data-quick-filter-states>
      {[false, true].map((state) => (
        <NativeMenuItem key={String(state)} state={menu.state} itemKey={String(state)} role="menuitemradio"
          className={styles.editorChoice} aria-checked={chosen === state} data-quick-filter-checkbox={String(state)}>
          {({ labelProps }) => <>
            <span {...labelProps}>{state ? labels.checked : labels.unchecked}</span>
            {chosen === state ? <CheckIcon size="small" aria-hidden="true" /> : null}
          </>}
        </NativeMenuItem>
      ))}
      {chosen === undefined ? null : <>
        <div role="separator" className={styles.editorChoicesRule} />
        <NativeMenuItem state={menu.state} itemKey="clear" className={styles.editorChoice} data-quick-filter-checkbox-clear>
          {({ labelProps }) => <span {...labelProps}>{labels.clearValue}</span>}
        </NativeMenuItem>
      </>}
    </div>
  );
}
