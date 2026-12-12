import { useRef } from "react";
import { SearchClearButton } from "@/components/PageActionSearch";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import menuStyles from "./automationTargetMenu.module.css";

/**
 * The search over an automation's data source picker and open target
 * picker: its words, and "입력 값 지우기" at its end while it holds any, the
 * search keeping the focus as it clears.
 */
export function AutomationTargetSearch({ label, placeholder = label, value, onValue }: {
  label: string;
  placeholder?: string;
  value: string;
  onValue(value: string): void;
}) {
  const field = useRef<HTMLInputElement>(null);
  return <span className={menuStyles.targetSearchBox}>
    <input ref={field} autoFocus={fieldFocusOnOpen()} className={menuStyles.targetSearch} aria-label={label} placeholder={placeholder}
      data-has-words={value ? "" : undefined} value={value} onChange={(event) => onValue(event.target.value)} />
    <SearchClearButton value={value} inputRef={field} onClear={() => onValue("")} over />
  </span>;
}
