import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { together } from "@/lib/sentenceGap";
import { StartQuestion } from "./StartQuestion";
import own from "./StartQuestion.module.css";

/** What removing an app takes away beside it (internal/platform/remove_ends.go), in the question's words. */
const GOES = {
  allowed: "start.remove.goes.allowed", logins: "start.remove.goes.logins", secrets: "start.remove.goes.secrets",
  webhooks: "start.remove.goes.webhooks", schedules: "start.remove.goes.schedules", guests: "start.remove.goes.guests", links: "start.remove.goes.links",
} as const;

/**
 * "스네이크 앱을 제거할까요?": asked before an installed app is removed from
 * the server — from whom it goes, what it was given that goes with it and is
 * set up again after it is installed again, and, to be ticked, that its data
 * goes too, which can't be taken back. Left unticked, its data stays and the
 * app finds it once installed again.
 */
export function RemoveAppDialog({ name, people, ends, busy, error, exportFirst, onConfirm, onClose }: {
  name: string;
  /** How many accounts have it: the server's, where everyone does; null where that isn't known or it is some groups'. */
  people: number | null;
  ends: readonly string[];
  busy: boolean;
  error: string;
  /** The way to export its data before it goes too. */
  exportFirst?: ReactNode;
  onConfirm(withData: boolean): void;
  onClose(): void;
}) {
  const { t } = useTranslation("desktopLanding");
  const [withData, setWithData] = useState(false);
  const goes = ends.flatMap((end) => (Object.hasOwn(GOES, end) ? [t(GOES[end as keyof typeof GOES])] : []));
  const listed = together(goes);
  return (
    <StartQuestion title={t("start.remove.title", { name })} action={t("start.remove.action")} busy={busy} error={error}
      onConfirm={() => onConfirm(withData)} onClose={onClose} data={{ "data-start-remove": "" }}>
      <p>{people === null ? t("start.goesFromUsers") : t("start.goesFrom", { count: people })}</p>
      {goes.length ? <p data-start-remove-goes="">{t("start.remove.setUpAgain", { list: listed })}</p> : null}
      <label className={own.check}>
        <input type="checkbox" checked={withData} disabled={busy} onChange={(event) => setWithData(event.target.checked)} data-start-remove-data="" />
        <span>{t("start.remove.withData")} <span className={own.quiet}>{t("start.remove.withDataNote")}</span></span>
      </label>
      {withData ? exportFirst ? <p className={own.quiet}>{exportFirst}</p> : null : <p className={own.quiet}>{t("start.remove.dataStays")}</p>}
    </StartQuestion>
  );
}
