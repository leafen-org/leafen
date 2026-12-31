import { useTranslation } from "react-i18next";
import type { AdministratorChangesLeft } from "../../administratorWire.generated";
import { displayReplicaMoment } from "@/lib/displayDate";
import { pageHref } from "@/lib/navigation";
import dataStyles from "./AdministratorDataManagement.module.css";

/**
 * What a primary took in its last seconds that didn't reach the server that
 * took over: on the one that goes on ("here"), and on the old one ("old"),
 * where the pages open so that somebody can copy them.
 */
export function ChangesLeftBehind({ left, on }: { left?: AdministratorChangesLeft; on: "here" | "old" }) {
  const { t } = useTranslation("serverConsole");
  if (!left) return null;
  const count = (name: string) => left.services.find(({ service }) => service === name)?.count ?? 0;
  const more = left.morePages ?? 0;
  return (
    <div role="status" data-changes-left={on}>
      <p className={dataStyles.live}>{t(on === "old" ? "standby.changesLeftOld" : "standby.changesLeft", { time: displayReplicaMoment(left.since) })}</p>
      <ul className={dataStyles.lacked} tabIndex={0} aria-label={t("standby.changesLeftList")}>
        {left.pages.map(({ id, title }) => {
          const name = title || t("common:labels.untitled");
          return <li key={id}>{on === "old" ? <a className={dataStyles.lackedLink} href={pageHref(id)}>{name}</a> : name}</li>;
        })}
        {more > 0 ? <li>{t("standby.changesLeftPages", { count: more })}</li> : null}
        {left.comments ? <li>{t("standby.changesLeftComments", { count: left.comments })}</li> : null}
        {count("messenger") > 0 ? <li>{t("standby.changesLeftMessages", { count: count("messenger") })}</li> : null}
        {count("drive") > 0 ? <li>{t("standby.changesLeftDrive", { count: count("drive") })}</li> : null}
      </ul>
    </div>
  );
}
