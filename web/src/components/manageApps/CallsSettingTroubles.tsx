import { useTranslation } from "react-i18next";
import type { AdministratorServiceList } from "@/administratorWire.generated";
import css from "./ManageApps.module.css";

const SAID = {
  portUnread: "services.calls.portUnread",
  portTaken: "services.calls.portTaken",
  portClosed: "services.calls.portClosed",
  addressUnread: "services.calls.addressUnread",
  addressSpare: "services.calls.addressSpare",
  addressUnfound: "services.calls.addressUnfound",
  addressAlone: "services.calls.addressAlone",
} as const;

/**
 * Over the installed apps of a server whose start names a port or an address
 * for the messenger's calls that it can't go by: which, and why. Calls go on
 * by the server's own address all the same, so nobody in one is told; only
 * whoever set it can mend it. Its words stand as long as it is so.
 */
export function CallsSettingTroubles({ list }: { list: AdministratorServiceList | null }) {
  const { t } = useTranslation("serverConsole");
  const troubles = (list?.startTroubles ?? []).filter((trouble) => trouble.problem in SAID);
  if (!troubles.length) return null;
  return (
    <div className={css.asked} role="status" data-calls-setting-troubles="">
      <span className={css.askedWords}>
        <strong>{t("services.calls.title")}</strong>
        {troubles.map(({ setting, problem, value = "" }) => (
          <span key={`${setting} ${problem} ${value}`} data-calls-setting-trouble={problem}>{t(SAID[problem as keyof typeof SAID], { value })}</span>
        ))}
        <span>{t("services.calls.works")}</span>
      </span>
    </div>
  );
}
