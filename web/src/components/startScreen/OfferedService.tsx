import { useTranslation } from "react-i18next";
import { StartCell } from "./StartCell";
import { isSwitchedService, type SwitchedService } from "./ServiceOffDialog";
import type { StartScreenOffered } from "./startScreenApi";
import { ServicePicture, type StartPlace } from "./startPlaces";
import own from "./OfferedService.module.css";

// A service the server has and never had on: the messenger, the drive and the
// office of a new server, which begins with the pages alone
// (internal/app/account_start_screen_offered.go). Its administrators alone see
// it, among the places where it will stand, as its icon and name drawn pale
// and nothing more. Pressing it says what it is and turns it on for
// everyone (ServiceOnDialog.tsx), and it is a place like any other from then.

/** The place a service offered stands as, for its menu and the search; it opens nothing by itself. */
export const offeredPlace = ({ id, name }: StartScreenOffered & { id: SwitchedService }): StartPlace =>
  ({ id: `offered:${id}`, name, icon: <ServicePicture service={id} className={own.pale} />, path: "" });

/** Those of the services the server offers that this screen has words for. */
export const offeredHere = (offered: readonly StartScreenOffered[] | undefined) =>
  (offered ?? []).filter((each): each is StartScreenOffered & { id: SwitchedService } => isSwitchedService(each.id));

/**
 * Where each place shown and each service offered stands in the grid, by its id, as CSS orders its cells: the places
 * come first in the page's own order, which the grid's carry goes by, and those offered are drawn among them; what
 * comes after them all has no order of its own.
 */
export function standingOrder(shown: readonly StartPlace[], offered: readonly { service: StartScreenOffered; place: StartPlace }[]): ReadonlyMap<string, number> {
  const ids: string[] = [];
  shown.forEach((place, index) => {
    ids.push(...offered.filter(({ service }) => service.at === index).map((each) => each.place.id), place.id);
  });
  ids.push(...offered.filter(({ service }) => service.at >= shown.length).map((each) => each.place.id));
  return new Map(ids.map((id, index) => [id, index - ids.length]));
}

export function OfferedServiceCell({ place, order, chosen, lit, onPress }: {
  place: StartPlace;
  order?: number;
  chosen: boolean;
  lit: Parameters<typeof StartCell>[0]["lit"];
  onPress(): void;
}) {
  const { t } = useTranslation("desktopLanding");
  return (
    <StartCell id={place.id} name={place.name} icon={place.icon} about={t("start.offeredAbout")} quiet order={order} chosen={chosen} lit={lit} onPress={onPress}
      attributes={{ "data-start-offered": place.id.slice("offered:".length) }} />
  );
}
