import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Page } from "@/lib/types";
import { CheckIcon } from "@/components/icons";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow, phoneSheetStyles as sheetStyles } from "@/components/shell/PhoneSheet";
import { PhoneSheetSearch } from "@/components/shell/PhoneSheetSearch";
import { PhoneSheetNoResults } from "@/components/shell/PhoneSheetNoResults";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { plainTitleOf } from "@/lib/closedMentions";
import { pageIconSource } from "@/lib/pageNames";
import { pickerWindowBox, pickerWindowLine, usePickerWindow } from "@/lib/usePickerWindow";
import { PageIconGlyph } from "../page/PageIcon";
import styles from "./FormulaPreviewRowSheet.module.css";

/**
 * A phone's pick of the page a formula's result is previewed on, from the
 * editor's "미리보기:" button: a half sheet over the editor, "페이지의 수식
 * 결과 미리보기" with a blue "완료" that closes it, its search alone in a group
 * (not focused, so no keyboard rises), then the database's pages in one
 * group, each a row of its page mark and title in grey with a ✓ at the end of
 * the one previewed now (FormulaPreviewRowSheet.module.css) — none lit, as a
 * finger lights nothing. A page pressed is
 * previewed and the sheet closes; the pages keep the order the editor's list
 * has (useFormulaPreviewRows). A large database's pages draw only around what
 * the sheet shows, as the computer's list of them does (usePickerWindow).
 */
export function FormulaPreviewRowSheet({ rows, chosen, onPick, onClose }: {
  /** None yet while the list's pages are put in order (useFormulaPreviewRows). */
  rows?: readonly Page[];
  chosen?: string;
  onPick(rowId: string): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["formulaEditor", "common"]);
  const [search, setSearch] = useState("");
  const query = search.trim().toLowerCase();
  const shown = useMemo(() => !rows ? [] : query ? rows.filter((row) => (row.title || "").toLowerCase().includes(query)) : rows, [rows, query]);
  const titleOf = (row: Page) => plainTitleOf(row) || untitledPageDisplayTitle(row);
  // The sheet's body scrolls the pages: each row 45 high, the last a pixel less (PhoneSheet).
  const stackRef = useRef<HTMLDivElement>(null), scrollRef = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => { scrollRef.current = stackRef.current?.parentElement ?? null; });
  const lines = usePickerWindow({ scrollRef, open: true, count: shown.length, lines: shown, keyAt: (index) => shown[index].id,
    sizeAt: (index) => (index === shown.length - 1 ? 44 : 45), focused: -1 });
  const pageRow = (row: Page) => (
    <PhoneSheetRow key={row.id} icon={<PageIconGlyph page={pageIconSource(row)} size={14.4} />} label={titleOf(row)} more={false}
      value={row.id === chosen ? <CheckIcon size="small" aria-hidden="true" /> : undefined}
      onPress={() => onPick(row.id)} data={{ "data-formula-preview-row": row.id }} />
  );
  return (
    <PhoneSheet size="half" title={t("previewSheetTitle")} action={{ label: t("common:actions.done"), onPress: onClose }}
      onClose={onClose} data={{ "data-formula-preview-sheet": "" }}>
      <div ref={stackRef} className={sheetStyles.stack}>
        <PhoneSheetGroup className={styles.search}>
          <PhoneSheetSearch value={search} placeholder={t("previewSearch")} aria-label={t("previewSearch")} onValueChange={setSearch} />
        </PhoneSheetGroup>
        {shown.length ? (
          <PhoneSheetGroup className={styles.rows}>
            {lines.windowed ? (
              <div ref={lines.linesRef} role="presentation" style={pickerWindowBox(lines.height)}>
                {lines.lines.map((line) => (
                  <div key={line.key} {...pickerWindowLine(line, lines.measure)} data-window-line-last={line.index === shown.length - 1 ? "" : undefined}>
                    {pageRow(shown[line.index])}
                  </div>
                ))}
              </div>
            ) : shown.map(pageRow)}
          </PhoneSheetGroup>
        ) : rows ? <PhoneSheetNoResults>{t("noResult")}</PhoneSheetNoResults> : null}
      </div>
    </PhoneSheet>
  );
}
