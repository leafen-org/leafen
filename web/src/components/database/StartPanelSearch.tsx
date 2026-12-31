import type { KeyboardEventHandler, RefObject } from "react";
import { SearchClearButton } from "@/components/PageActionSearch";
import styles from "./DatabaseStartPanel.module.css";

/** A start panel's search, in each of its screens: "입력 값 지우기" over its end while it holds any. */
export function StartPanelSearch({ inputRef, value, label, disabled, leads = false, onChange, onKeyDown }: {
  inputRef: RefObject<HTMLInputElement | null>; value: string; label: string; disabled?: boolean;
  /** The one a new database starts with: its first row stands further under it. */
  leads?: boolean;
  onChange(value: string): void; onKeyDown: KeyboardEventHandler<HTMLInputElement>;
}) {
  return <span className={styles.searchBox} data-leads={leads}>
    <input ref={inputRef} className={styles.search} value={value} placeholder={label} aria-label={label} disabled={disabled}
      data-filled={value ? "" : undefined} onChange={(event) => onChange(event.target.value)} onKeyDown={onKeyDown} />
    <SearchClearButton value={value} inputRef={inputRef} over onClear={() => onChange("")} /></span>;
}
