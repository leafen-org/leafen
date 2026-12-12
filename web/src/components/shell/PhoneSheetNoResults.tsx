import type { ReactNode } from "react";
import { PhoneSheetGroup } from "./PhoneSheet";
import parts from "./PhoneSheetRowParts.module.css";

/**
 * What a phone sheet's search that finds nothing shows where its list was:
 * a group holding one gray row, "결과 없음" — every phone sheet alike.
 */
export function PhoneSheetNoResults({ children }: { children: ReactNode }) {
  return (
    <PhoneSheetGroup>
      <p className={parts.noResults} role="status" data-phone-sheet-no-results="">{children}</p>
    </PhoneSheetGroup>
  );
}
