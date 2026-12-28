import type { ReactNode, RefObject } from "react";
import { useTranslation } from "react-i18next";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheet } from "../shell/PhoneSheet";
import { GuidePhoneHeadButton, MenuGuideRow } from "@/components/GuideHelp";
import { CellMenuPortal } from "./PropertyCellMenu";
import { PickerOpened } from "./PropertySelectPicker";
import styles from "./databaseSheet";
import sheet from "./DateEditorSheet.module.css";

/**
 * Where a date property's editor stands: a window hanging from its value, moved up to show
 * whole, 248px wide for its month and as wide as its widest line beyond that (widestLine);
 * on a touch screen a phone sheet "날짜", the type's name whatever the property is
 * called:
 * the whole screen, its date field, calendar, settings and "삭제"
 * each a group of their own (DateEditorSheet.module.css), its field not
 * focused, so no keyboard rises until it is pressed.
 */
export function DateEditorFrame({ label, triggerRef, onClose, children }: {
  label: string;
  triggerRef: RefObject<HTMLButtonElement | null>;
  onClose(): void;
  children: ReactNode;
}) {
  const { touch } = useSidebarLayout(true);
  if (touch) return <DateEditorSheet label={label} triggerRef={triggerRef} help onClose={onClose}>{children}</DateEditorSheet>;
  return (
    <CellMenuPortal rise under triggerRef={triggerRef} onClose={onClose} ariaLabel={label} className={styles.dateMenu}
      backdropClassName={styles.menuBackdrop} width={248} widestLine searchKeys="p-over">
      {children}
    </CellMenuPortal>
  );
}

/**
 * Every date editor on a touch screen — a date property's, a date mention's
 * (a to-do's due date and a comment's date too) and a form's date answer,
 * whatever the date is called: its groups the date field (data-date-inputs),
 * the calendar, the settings (data-date-options) and "삭제" (data-date-clear),
 * DateEditorSheet.module.css.
 */
export function DateEditorSheet({ label, triggerRef, help = false, onClose, children }: {
  label: string;
  /** What opened it, whose cell's row it holds. */
  triggerRef?: RefObject<HTMLElement | null>;
  /** A date with reminders: the head's start has the "?" to the guide on them, where a window has its foot row (DateReminderGuide). */
  help?: boolean;
  onClose(): void;
  children: ReactNode;
}) {
  const { t } = useTranslation("propertyTypes");
  return (
    <TouchSheetLayout>
      <PhoneSheet title={t("propertyTypes:labels.date")} label={label} tone="settings" onClose={onClose} data={{ "data-date-sheet": "" }}
        start={help ? <GuidePhoneHeadButton place="reminders" /> : undefined}>
        <div className={sheet.sheet}>{children}</div>
      </PhoneSheet>
      <PickerOpened triggerRef={triggerRef} />
    </TouchSheetLayout>
  );
}

/**
 * A date editor's last row in a window, under "삭제": "리마인더에 대해 알아보기",
 * the guide on a date's reminders; a touch screen's sheet has its "?" at
 * its head instead (DateEditorSheet `help`).
 */
export function DateReminderGuide() {
  const { touch } = useSidebarLayout(true);
  return touch ? null : <MenuGuideRow place="reminders" />;
}
