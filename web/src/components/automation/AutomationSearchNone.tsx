import type { ReactNode } from "react";
import { PhoneSheetRow } from "../shell/PhoneSheet";
import styles from "./AutomationSearchNone.module.css";

/**
 * What an automation's condition or action search shows when it finds
 * nothing, as Notion's (seen 2026-12-08 at 1440 and on a Galaxy A90 at 411,
 * in two tabs each): one row of its list, faded as a row it cannot press —
 * "결과 없음" for conditions, "검색 결과 없음" for actions. On a phone the
 * bottom list's own row (PhoneSheetRow, at 40% while it takes no press);
 * on a desktop a 28px row of 14px words 8 in, at 40%.
 */
export function AutomationSearchNone({ phone = false, children }: { phone?: boolean; children: ReactNode }) {
  if (phone) return <PhoneSheetRow label={children} more={false} disabled onPress={() => {}} data={{ "data-automation-search-none": "" }} />;
  return <div role="menuitem" aria-disabled="true" className={styles.none} data-automation-search-none="">{children}</div>;
}
