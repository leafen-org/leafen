import type { BringIn } from "@/bringInWire.generated";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { relativeAgoLabel, sentenceWithTime } from "@/lib/relativeTime";
import { ownWords } from "@/lib/textDirection";
import { useTranslation } from "react-i18next";
import browseStyles from "../import/ImportBrowse.module.css";
import rowStyles from "../import/ImportHistory.module.css";
import { partsIn } from "./bringInModel";
import { SaidLine } from "./SaidLine";

/**
 * What was imported by a link, among the import screen's rows: the way to what came in, to what of it is still off, and to
 * what stayed of one undone. Its window is the screen's, as a row leaves for another tab while its window stands open.
 */
export function BringInRows({ imports, onOpen }: { imports: readonly BringIn[]; onOpen(id: string, from: HTMLElement): void }) {
  const { t } = useTranslation("bringIn");
  return (
    <>
      {imports.map((one) => {
        const [first] = partsIn(one), kind = t(one.from.file ? "history.kindFile" : "history.kind");
        const ended = one.state === "done" || one.state === "failed" || one.state === "canceled" || one.state === "undone" ? one.state : null;
        // When it was made stands in what it holds; when it was brought in isn't told of one, so a row without says its kind alone.
        const at = (one as BringIn & { at?: number }).at;
        const line = !ended ? t(one.state === "asking" ? "history.kind" : one.state === "waiting" ? "progress.waiting" : one.state === "undoing" ? "progress.undoing" : "progress.title")
          : at ? sentenceWithTime((time) => t(`history.ended.${ended}`, { kind, time }), relativeAgoLabel(new Date(at).toISOString()))
            : ended === "done" ? kind : t(`history.plain.${ended}`);
        const name = one.reviewedTitle || one.about?.title || one.from.host || t(one.from.file ? "history.file" : "history.link");
        const stays = ended !== "done" && one.parts.some((part) => part.leftOut.length > 0);
        const open = (label: string, data: string) => (
          <button type="button" className={`${browseStyles.choose} ${rowStyles.open}`} data-bring-in-row={data}
            onClick={(event) => onOpen(one.id, event.currentTarget)}>{label}</button>
        );
        return (
          <li key={one.id} className={`${rowStyles.row} ${rowStyles.jobCard}`} data-import-history-bring-in={one.state}>
            <span className={`${rowStyles.main} ${rowStyles.named}`}><strong {...ownWords()}>{name}</strong><span>{line}</span></span>
            <span className={rowStyles.actions}>
              {ended === "done" ? open(one.shut ? t("history.off", { count: one.shut }) : t("brought.undo"), one.shut ? "off" : "undo")
                : ended ? stays ? open(t("failed.stays"), "stays") : null : open(t(one.state === "asking" ? "history.answer" : "history.follow"), "follow")}
              {ended === "done" && first?.opens ? (
                <a className={`${browseStyles.choose} ${rowStyles.open} ${rowStyles.openImported}`} href={first.opens}>{t("brought.open")}<ArrowUpRightIcon size="small" aria-hidden="true" /></a>
              ) : null}
            </span>
            {ended === "failed" && one.failure ? <span className={rowStyles.details}><SaidLine said={one.failure} /></span> : null}
          </li>
        );
      })}
    </>
  );
}
