import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { CalendarDate } from "@internationalized/date";
import { ArrowLeft, ChevronRight, RoundCloseIcon, UserIcon, X } from "@/icons/leafen";
import { useWeekStartDay } from "@/lib/displayPreferences";
import { readCivilDate } from "@/lib/nativeDate";
import { NativeDateCalendar } from "@/lib/nativeDateCalendar";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import cellStyles from "@/components/database/databaseSheet";
import editorStyles from "@/components/database/PropertyDateEditor.module.css";
import type { PageVerification } from "@/wikiWire.generated";
import { ownerName } from "./PageVerificationOwners";
import styles from "./PageVerification.module.css";
import {
  formatDate, formatMenuDay, localDayAfter, localDayOf, MenuGlyph, periodOf, periodText, verifiedUntilDay, VERIFY_PERIODS, VerifyPeriodRows,
} from "./verifyPeriods";

/** The screens of a verified page's "인증됨" menu. */
export type VerifiedMenuView = "main" | "expiry" | "date" | "owners";

/**
 * A screen's head under the menu's "인증 구성": "←" back, its name and "×",
 * over a line, "날짜 선택" and "소유자".
 */
export function VerifiedViewHead({ title, onBack, onClose }: { title: string; onBack(): void; onClose(): void }) {
  const { t } = useTranslation("common");
  return (
    <div className={styles.viewHead}>
      <button type="button" className={styles.viewBack} aria-label={t("actions.back")} onClick={onBack}>
        <ArrowLeft size="small" aria-hidden="true" />
      </button>
      <strong className={styles.viewTitle}>{title}</strong>
      <button type="button" className={styles.viewClose} aria-label={t("actions.close")} onClick={onClose}>
        <RoundCloseIcon size="tiny" aria-hidden="true" />
      </button>
    </div>
  );
}

/**
 * The menu's first screen, "인증 구성":
 * "만료일 ›" with the day the verification ends ("없음" for none), "소유자 ›"
 * with its owners, a red "인증 정보 제거", and under them who verified it
 * last and on which day. One who may not change it reads the same, the
 * rows that change it dimmed.
 */
export function VerifiedMainView({ expiresAt, verifiedAt, verifierName, owners, editable, onView, onRemove }: {
  expiresAt: string;
  verifiedAt: string;
  verifierName: string;
  owners: PageVerification["owners"];
  editable: boolean;
  onView(view: "expiry" | "owners"): void;
  onRemove(): void;
}) {
  const { t } = useTranslation("pageHeader");
  const listRef = useRef<HTMLDivElement>(null);
  const items = editable ? ["expiry", "owners", "remove"] : ["expiry", "owners"];
  const text = (key: string) => key === "expiry" ? t("verify.expiry") : key === "owners" ? t("verify.owners") : t("verify.remove");
  // Pressed open, its first row is lit.
  const picker = useNativeMenu({ items, open: true, menuRef: listRef, highlightOnOpen: true, label: t("verify.configure"),
    disabledKeys: editable ? [] : ["expiry"], keyOf: (key) => key, textOf: text,
    onAction: (key) => { if (key === "remove") onRemove(); else onView(key as "expiry" | "owners"); } });
  // The first owner, and how many more.
  const first = owners[0] ? ownerName(owners[0]) : "";
  const ownerNames = owners.length > 1 ? t("verify.ownersMore", { name: first, count: owners.length - 1 }) : first;
  return (
    <>
      <div {...picker.menuProps} ref={listRef} className={styles.configList}>
        <div className={styles.configTitle} aria-hidden="true">{t("verify.configure")}</div>
        <NativeMenuItem state={picker.state} itemKey="expiry" className={styles.configRow} data-page-verified-expiry>
          {({ labelProps }) => <>
            <MenuGlyph name="calendar" />
            <span {...labelProps} className={styles.configName}>{t("verify.expiry")}</span>
            <span className={styles.configValue} data-page-verified-until>
              {expiresAt ? formatMenuDay(localDayOf(expiresAt)) : t("verify.noExpiry")}
            </span>
            {editable ? <ChevronRight size="small" className={styles.configChevron} aria-hidden="true" /> : null}
          </>}
        </NativeMenuItem>
        <NativeMenuItem state={picker.state} itemKey="owners" className={styles.configRow} data-page-verified-owners-row>
          {({ labelProps }) => <>
            <UserIcon size="regular" weight="fill" className={styles.configIcon} aria-hidden="true" />
            <span {...labelProps} className={styles.configName}>{t("verify.owners")}</span>
            <span className={styles.configValue}>{ownerNames}</span>
            <ChevronRight size="small" className={styles.configChevron} aria-hidden="true" />
          </>}
        </NativeMenuItem>
        {editable ? (
          <NativeMenuItem state={picker.state} itemKey="remove" className={`${styles.configRow} ${styles.configDanger}`}
            data-page-verification-remove>
            {({ labelProps }) => <>
              <X size="regular" className={styles.configIcon} aria-hidden="true" />
              <span {...labelProps} className={styles.configName}>{t("verify.remove")}</span>
            </>}
          </NativeMenuItem>
        ) : null}
      </div>
      <div className={styles.configFoot} data-page-verified-last>
        <div>{t("verify.lastVerified", { name: verifierName })}</div>
        <div>{formatDate(verifiedAt)}</div>
      </div>
    </>
  );
}

/**
 * "만료일": the ready periods, the one it runs for now checked — none once it
 * ran out — each verifying the page again until then, and "날짜 선택" to the calendar.
 */
export function VerifiedExpiryView({ expiresAt, onPick, onChoose }: {
  expiresAt: string;
  onPick(expiresAt?: string): void;
  onChoose(): void;
}) {
  const { t } = useTranslation("pageHeader");
  const listRef = useRef<HTMLDivElement>(null);
  const picker = useNativeMenu({ items: VERIFY_PERIODS, open: true, menuRef: listRef, quietOnPointer: true, label: t("verify.expiry"),
    keyOf: (key) => key, textOf: (key) => periodText(t, key), onAction: (key) => {
      if (key === "choose") onChoose();
      else onPick(key === "indefinite" ? undefined : verifiedUntilDay(localDayAfter(Number(key))));
    } });
  return (
    <div {...picker.menuProps} ref={listRef} className={styles.configPeriods}>
      <VerifyPeriodRows state={picker.state} checked={periodOf(expiresAt)} />
    </div>
  );
}

/**
 * "날짜 선택": the day it runs until over a month's calendar; a day pressed
 * verifies it again until that day begins, the screen staying. From tomorrow on, as its "페이지 인증" (today and before
 * can't be picked).
 */
export function VerifiedDateView({ expiresAt, onPick }: { expiresAt: string; onPick(day: string): void }) {
  const { t } = useTranslation(["pageHeader", "propertyCell"]);
  const weekStart = useWeekStartDay();
  const day = expiresAt ? readCivilDate(localDayOf(expiresAt)) : null;
  const earliest = readCivilDate(localDayAfter(1)) ?? undefined;
  // One that ran out ended before the first day to pick: its calendar starts from that one.
  const [focused, setFocused] = useState<CalendarDate | null>(day && earliest && day.compare(earliest) < 0 ? earliest : day ?? earliest ?? null);
  return (
    <div className={styles.dateView}>
      <div className={styles.dateField} data-page-verified-date>
        {day ? formatDate(verifiedUntilDay(day.toString())) : t("pageHeader:verify.pickDate")}
      </div>
      <NativeDateCalendar value={day} focusedValue={focused} onFocusChange={setFocused} weekStart={weekStart}
        label={t("pageHeader:verify.pickDate")} previousLabel={t("propertyCell:prevMonth")} nextLabel={t("propertyCell:nextMonth")}
        min={earliest} classes={{ head: editorStyles.calendarHead, weekdays: cellStyles.dateWeekdays, grid: cellStyles.dateGrid }}
        isSelected={(candidate) => Boolean(day && candidate.compare(day) === 0)}
        onPick={(picked) => { if (!earliest || picked.compare(earliest) >= 0) onPick(picked.toString()); }} />
    </div>
  );
}
