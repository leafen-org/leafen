import { useTranslation } from "react-i18next";
import { earlyAccessLine } from "../../../../shared-web/src/earlyAccess";
import type { SwitchedService } from "./ServiceOffDialog";
import { StartQuestion } from "./StartQuestion";
import own from "./StartQuestion.module.css";

/** Each service's question, and what it is for in a line. */
const WORDS = {
  messenger: { title: "start.on.title.messenger", what: "start.on.messenger" },
  drive: { title: "start.on.title.drive", what: "start.on.drive" },
  office: { title: "start.on.title.office", what: "start.on.office" },
} as const;

/**
 * "메신저를 켤까요?": what a service never on here is, in a line, that it is in
 * early access, and that the drive comes on with the office, whose files are
 * kept there — and its button, which turns it on for everyone on the server at
 * once. It stays up while the service comes on, and says why where it didn't.
 */
export function ServiceOnDialog({ service, withDrive, busy, slow, error, onConfirm, onClose }: {
  service: SwitchedService;
  /** The drive is off, and comes on with it. */
  withDrive: boolean;
  busy: boolean;
  /** Its data takes long to bring up to date. */
  slow: boolean;
  error: string;
  onConfirm(): void;
  onClose(): void;
}) {
  const { t, i18n } = useTranslation("desktopLanding");
  return (
    <StartQuestion title={t(WORDS[service].title)} action={t(busy ? "start.on.turning" : "manageApps.turnOn")} tone="primary"
      busy={busy} error={error} onConfirm={onConfirm} onClose={onClose} data={{ "data-start-on": service }}>
      <p>{t(WORDS[service].what)}</p>
      <p className={own.early} data-start-on-early="">{earlyAccessLine(service, i18n.resolvedLanguage)}</p>
      {withDrive ? <p data-start-on-drive="">{t("start.on.withDrive")}</p> : null}
      {slow ? <p className={own.quiet} role="status" data-start-on-slow="">{t("start.on.slow")}</p> : null}
    </StartQuestion>
  );
}
