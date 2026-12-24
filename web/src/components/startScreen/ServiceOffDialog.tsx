import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { StartQuestion } from "./StartQuestion";

/** The services an administrator turns off, each with the question and what it keeps while off. */
const WORDS = {
  messenger: { title: "start.off.title.messenger", kept: "start.off.keptMessenger" },
  drive: { title: "start.off.title.drive", kept: "start.off.keptDrive" },
  office: { title: "start.off.title.office", kept: "start.off.keptOffice" },
} as const;
export type SwitchedService = keyof typeof WORDS;
export const isSwitchedService = (id: string): id is SwitchedService => Object.hasOwn(WORDS, id);

/**
 * "메신저를 끌까요?": asked before a service is turned off for everyone on
 * the server — from how many people it goes, that what it keeps stays and
 * comes back, that the office goes with the drive and which installed apps
 * keep files there, and that the server starts again, or, the desktop app's
 * own, waits for it.
 */
export function ServiceOffDialog({ service, people, office, apps, manual, busy, error, onConfirm, onClose }: {
  service: SwitchedService;
  /** How many accounts the server has; null while that isn't known. */
  people: number | null;
  /** Turning the drive off takes the office, which is on now, with it. */
  office: boolean;
  /** The installed apps that keep files in the drive, which they can't use while it is off. */
  apps: readonly string[];
  /** The server starts again when the person says, not by itself. */
  manual: boolean;
  busy: boolean;
  error: string;
  onConfirm(): void;
  onClose(): void;
}) {
  const { t } = useTranslation("desktopLanding");
  return (
    <StartQuestion title={t(WORDS[service].title)} action={t("start.off.action")} busy={busy} error={error} onConfirm={onConfirm} onClose={onClose}
      data={{ "data-start-off": service }}>
      <p>{people === null ? t("start.goesFromAll") : t("start.goesFrom", { count: people })} {t(WORDS[service].kept)}</p>
      {office ? <p data-start-off-office="">{t("start.off.office")}</p> : null}
      {apps.length ? <p data-start-off-apps="">{t("start.off.apps", { names: listed(apps) })}</p> : null}
      <p>{t(manual ? "start.off.manual" : "start.off.restarts")}</p>
    </StartQuestion>
  );
}
