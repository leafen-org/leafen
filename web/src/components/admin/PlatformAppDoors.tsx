import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { Session } from "@/types";
import { askedSentences } from "./PlatformAppAsks";
import { boxLines, boxName } from "./PlatformAppBoxes";
import { PlatformAppSends, readsOfDoors } from "./PlatformAppSends";
import { platformRefusalText } from "./platformRefusals";
import { setPlatformDoor, type PlatformApp } from "./platformAppsApi";
import type { PlatformDoor } from "./platformAskedApi";
import { asksAgainText } from "./platformAsksAgain";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppReview.module.css";

/** The parts of an app that wait for the administrator: off, and not said to stay so. */
export const waitingDoors = (app: Pick<PlatformApp, "doors">) => (app.doors ?? []).filter((door) => !door.closed && !door.open);

/**
 * The parts of an installed app the administrator opens one by one: those
 * that are off, waiting for them or kept off, and, of an app Leafen's list
 * didn't review, each access and way out that is open, to close again. One kept off isn't asked about again as
 * the app is updated. One that turning on asks people again says how many.
 * `only` names those shown, where not all of them are.
 */
export function PlatformAppDoors({ session, app, only, disabled, onChanged }: { session: Session; app: PlatformApp; only?: readonly string[]; disabled: boolean; onChanged(): void }) {
  const { t } = useTranslation("serverConsole");
  const [busy, setBusy] = useState("");
  const [failed, setFailed] = useState("");
  const change = async (door: PlatformDoor, open: boolean) => {
    setBusy(door.door);
    setFailed("");
    try {
      await setPlatformDoor(session, app.id, door.door, open);
      onChanged();
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setBusy("");
    }
  };
  const button = (door: PlatformDoor, open: boolean, label: string) => (
    <button type="button" className={styles.inlineLink} disabled={disabled || busy !== ""} data-platform-app-door-press={open ? "open" : "close"} onClick={() => void change(door, open)}>{label}</button>
  );
  const on = (app.doors ?? []).filter((door) => door.open);
  return (
    <>
      {(app.doors ?? []).filter((door) => only?.includes(door.door) ?? true).map((door) => {
        const name = boxName(door, t);
        const said = (name ? boxLines(door) : door.lines ?? []).flatMap((line) => askedSentences(line, t));
        const again = door.open ? undefined : asksAgainText("on", door.asksAgain, t);
        return (
          <span key={door.door} className={own.door} data-platform-app-door={door.door} data-state={door.open ? "open" : door.closed ? "closed" : "waiting"}>
            <span>
              {name ?? said.map((each, at) => <span key={at}>{at ? " " : ""}{each}</span>)}
              {" "}<span className={own.stands}>{t(door.open ? "apps.platform.doorOpen" : door.closed ? "apps.platform.doorClosed" : "apps.platform.doorWaiting")}</span>
            </span>
            {door.open ? button(door, false, t("apps.platform.doorTurnOff")) : button(door, true, t("apps.platform.doorTurnOn"))}
            {door.open || door.closed ? null : button(door, false, t("apps.platform.doorKeepOff"))}
            {name && said.length ? <span className={own.doorSays}>{said.map((each, at) => <span key={at} className={own.doorLine}>{each}</span>)}</span> : null}
            {again ? <span className={own.doorSays} data-platform-asks-again={door.asksAgain}>{again}</span> : null}
          </span>
        );
      })}
      {app.source?.reviewed ? null : <PlatformAppSends reads={[...new Set([...readsOfDoors(on.map((door) => door.door)), ...(app.told ? ["apps"] : [])])]} lines={on.flatMap((door) => door.lines ?? [])}
        besides={app.guestsOn === true || (app.endpoints ?? []).length > 0 || app.sendsBy === true} />}
      {failed ? <span className={styles.runError} role="alert">{failed}</span> : null}
    </>
  );
}
