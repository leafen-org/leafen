// Units and groups chosen one after another, each a chip with a way to take
// it off: where a data protection rule holds, and whom a file may be shared with.
import { t } from "../../i18n";
import { Icon } from "../../icons";
import { bareId, unitName, unitTree, type AdminData } from "../useAdmin";
import { labelled } from "../../i18n/joined";

export function Places({ data, label, units, groups, change }: { data: AdminData; label: string; units: string[]; groups: string[]; change: (units: string[], groups: string[]) => void }) {
  const unitOf = (id: string) => data.units.find((unit) => bareId(unit) === id);
  const chip = (key: string, name: string, off: () => void) => (
    <span key={key} className="ac-filter">{name}
      <button type="button" className="ac-filter-off" aria-label={t("admin.audiences.takeOff", { name })} onClick={off}><Icon name="close" size={14} /></button>
    </span>
  );
  const tree = unitTree(data).filter(({ unit }) => !units.includes(bareId(unit)));
  const left = data.groups.filter((group) => !groups.includes(group.id));
  return (
    <fieldset className="ac-field">
      <legend>{label}</legend>
      <div className="ac-chosen">
        {units.map((id) => chip(id, unitOf(id) ? unitName(data, unitOf(id)!) : t("dlp.unitGone"), () => change(units.filter((each) => each !== id), groups)))}
        {groups.map((id) => chip(id, data.groups.find((group) => group.id === id)?.name ?? t("dlp.groupGone"), () => change(units, groups.filter((each) => each !== id))))}
      </div>
      <div className="dlp-adds">
        <select value="" aria-label={labelled(label, t("dlp.addUnit"))} onChange={(event) => change([...units, event.target.value], groups)}>
          <option value="" disabled>{t("dlp.addUnit")}</option>
          {tree.map(({ unit, depth }) => <option key={unit.orgUnitId} value={bareId(unit)}>{" ".repeat(depth * 3) + unitName(data, unit)}</option>)}
        </select>
        {left.length > 0 && (
          <select value="" aria-label={labelled(label, t("dlp.addGroup"))} onChange={(event) => change(units, [...groups, event.target.value])}>
            <option value="" disabled>{t("dlp.addGroup")}</option>
            {left.map((group) => <option key={group.id} value={group.id}>{group.name}</option>)}
          </select>
        )}
      </div>
    </fieldset>
  );
}
