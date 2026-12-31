import type { Need } from "@/bringInWire.generated";
import { useServiceSwitch } from "@/components/manageApps/useServiceSwitch";
import { isSwitchedService } from "@/components/startScreen/ServiceOffDialog";
import type { Session } from "@/types";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { needKey } from "./bringInModel";
import styles from "./BringIn.module.css";

/**
 * What has to be here before a part comes in: a service that is off, or an app
 * that isn't installed. A server administrator turns it on or goes
 * to install it right here; anyone else asks one, and the import goes on by
 * itself once it is there.
 */
export function BringInNeeds({ session, needs, administrator, asked, waiting, onAsk, onCame, onOpenApps }: {
  session: Session;
  needs: readonly Need[];
  administrator: boolean;
  /** An administrator was asked already. */
  asked: boolean;
  /** The import is under way and waits for these; before it starts only an administrator has something to do. */
  waiting: boolean;
  onAsk(): Promise<unknown>;
  /** A service was turned on. */
  onCame(): void;
  /** Goes to where apps are installed, looking for one of these words. */
  onOpenApps(words: string): void;
}) {
  const { t } = useTranslation("bringIn");
  const services = useServiceSwitch(session, onCame);
  const [asking, setAsking] = useState(false);
  const said = (need: Need) => {
    if (need.service && isSwitchedService(need.service)) return t(`needs.off.${need.service}`);
    // The name may be the file's own: it ends where it is set.
    return sentencePlaces({ name: <bdi>{need.service || (need.app ?? need.plugin)?.name}</bdi> }, (at) => t(need.service ? "needs.off.other" : "needs.app", at));
  };
  return (
    <div className={styles.needs} data-bring-in-needs="">
      {needs.map((need) => (
        <div key={needKey(need)} className={styles.need}>
          <span>{said(need)}</span>
          {!administrator ? null : need.service && isSwitchedService(need.service) ? (
            <button type="button" className={styles.quiet} data-bring-in-turn-on={need.service}
              onClick={() => { if (isSwitchedService(need.service!)) services.askOn(need.service, false); }}>{t(waiting ? "needs.turnOn" : "needs.turnOnFirst")}</button>
          ) : need.service ? null : (
            <button type="button" className={styles.quiet} data-bring-in-install={need.app?.id}
              onClick={() => onOpenApps(need.app?.name ?? "")}>{t("needs.install")}</button>
          )}
        </div>
      ))}
      <p className={styles.note}>{asked ? t("needs.asked") : t(administrator ? "needs.comesAfter" : "needs.byAdministrator")}</p>
      {!administrator && waiting && !asked ? (
        <button type="button" className={styles.quiet} disabled={asking} data-bring-in-ask-administrator=""
          onClick={() => { setAsking(true); void onAsk().finally(() => setAsking(false)); }}>{t("needs.ask")}</button>
      ) : null}
      {services.dialog}
    </div>
  );
}
