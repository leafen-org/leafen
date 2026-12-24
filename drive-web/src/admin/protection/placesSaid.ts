// Units and groups in words, as the rules' lists and reviews say them.
import { t } from "../../i18n";
import { bareId, unitName, type AdminData } from "../useAdmin";
import { listed } from "../../i18n/joined";

/** Whom some units and groups are, in a line. */
export function placesSaid(data: AdminData, units: string[], groups: string[], more: string[] = []): string {
  const unit = (id: string) => data.units.find((each) => bareId(each) === id);
  return listed([...units.map((id) => (unit(id) ? unitName(data, unit(id)!) : t("dlp.unitGone"))), ...groups.map((id) => data.groups.find((each) => each.id === id)?.name ?? t("dlp.groupGone")), ...more]);
}
