// Which target audiences people are offered as they share, in the order
// they are: the first is the one new items' general access is given to.
import { t } from "../i18n";
import { Icon } from "../icons";
import { ConsoleLink } from "./parts";
import type { AdminData } from "./useAdmin";

/** The most a setting offers, as the original's. */
const most = 5;

/** The audiences of a setting's value, by their IDs. */
export const audiencesOf = (value: unknown): string[] => (Array.isArray(value) ? value.filter((id): id is string => typeof id === "string") : []);

export const audienceNamed = (data: AdminData, id: string) => data.audiences.find((audience) => audience.id === id)?.name ?? t("admin.audiences.gone");

export function AudienceList({ data, value, off, change }: { data: AdminData; value: string[]; off?: boolean; change: (ids: string[]) => void }) {
  const left = data.audiences.filter((audience) => !value.includes(audience.id));
  const move = (from: number, to: number) => {
    const ids = [...value];
    ids.splice(to, 0, ...ids.splice(from, 1));
    change(ids);
  };
  return (
    <div className="ac-priorities">
      <ol>
        {value.map((id, at) => {
          const name = audienceNamed(data, id);
          return (
            <li key={id}>
              <span className="muted">{at + 1}</span>
              <span className="grow">{name}{at === 0 && <span className="muted"> · {t("admin.audiences.primary")}</span>}</span>
              <button className="icon-button small" disabled={off || at === 0} aria-label={t("admin.priorities.up", { group: name })} onClick={() => move(at, at - 1)}><Icon name="up" size={16} /></button>
              <button className="icon-button small" disabled={off || at === value.length - 1} aria-label={t("admin.priorities.down", { group: name })} onClick={() => move(at, at + 1)}><Icon name="down" size={16} /></button>
              <button className="icon-button small" disabled={off || value.length === 1} aria-label={t("admin.audiences.takeOff", { name })} onClick={() => change(value.filter((each) => each !== id))}><Icon name="close" size={16} /></button>
            </li>
          );
        })}
      </ol>
      {value.length < most && left.length > 0 && (
        <select value="" disabled={off} aria-label={t("admin.audiences.add")} onChange={(event) => change([...value, event.target.value])}>
          <option value="" disabled>{t("admin.audiences.add")}</option>
          {left.map((audience) => <option key={audience.id} value={audience.id}>{audience.name}</option>)}
        </select>
      )}
      <p><ConsoleLink path="targetaudiences">{t("admin.audiences.manage")}</ConsoleLink></p>
    </div>
  );
}
