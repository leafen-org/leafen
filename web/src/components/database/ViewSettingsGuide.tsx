import type { MouseEvent } from "react";
import { PanelGuideLink, SheetGuideGroup } from "@/components/GuideHelp";
import styles from "./ViewSettingsGuide.module.css";

/** The settings' own classes its guide rows take: a row (`item`), its mark's box (`itemIcon`) and a line (`divider`). */
type SettingsRowStyles = { readonly [name: string]: string };

/**
 * The guide's row a chart's view settings end with, the other layouts'
 * none: "차트에 대해 알아보기" under a line after "데이터베이스 잠금", in the
 * settings' own row and line and their grey; a phone's sheet ends with it in
 * a group of its own.
 */
export function ViewSettingsEndGuide({ type, rows, phone = false }: { type: string; rows: SettingsRowStyles; phone?: boolean }) {
  if (type !== "chart") return null;
  if (phone) return <SheetGuideGroup place="charts" />;
  return <>
    <div className={rows.divider} role="separator" />
    <PanelGuideLink place="charts" className={`${rows.item} ${styles.greyRow}`} iconClassName={rows.itemIcon} />
  </>;
}

/**
 * A form's settings end with "양식에 대해 알아보기" right under "양식 삭제", in the
 * settings' own row and their grey, 4 over the window's foot as a menu's last row.
 */
export function FormSettingsGuide({ rows }: { rows: SettingsRowStyles }) {
  return <PanelGuideLink place="forms" className={`${rows.item} ${styles.greyRow} ${styles.menuEnd}`} iconClassName={rows.itemIcon} />;
}

/**
 * The guide's "차트에 대해 알아보기" 16 under a chart's blue "차트 편집", with no line between; a phone's layout
 * screen has it in a group of its own under the button.
 */
export function ChartGuideUnderButton({ className = "", phone = false }: { className?: string; phone?: boolean }) {
  if (phone) return <SheetGuideGroup place="charts" />;
  return <PanelGuideLink place="charts" className={`${styles.underButton} ${className}`} />;
}

/**
 * A new view's window's foot: its blue "완료" — a chart's "차트 편집", which
 * opens its settings, with the guide's row under it. A phone's sheet has no
 * button, its name's Enter being its "완료"; a new chart's ends with the
 * guide's row in a group of its own.
 */
export function NewViewFoot({ chart, done, editChart, className, phone = false, onDone }: {
  chart: boolean; done: string; editChart: string; className: string; phone?: boolean; onDone(): void;
}) {
  if (phone) return chart ? <SheetGuideGroup place="charts" /> : null;
  return <>
    <button type="button" className={className} data-new-view-done onClick={(event: MouseEvent) => { event.stopPropagation(); onDone(); }}>
      {chart ? editChart : done}
    </button>
    {chart ? <ChartGuideUnderButton className={styles.inSettingsList} /> : null}
  </>;
}
