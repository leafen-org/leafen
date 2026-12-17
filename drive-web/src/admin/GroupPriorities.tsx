// The groups a setting is set on, the one that wins first, to put in another
// order: someone in several goes by the first of theirs. A service's status
// has no order — any of a person's groups with it on is enough.
import { t } from "../i18n";
import { Icon } from "../icons";
import { adminApi } from "./adminApi";
import type { Group } from "./schema";
import type { Target } from "./SideCard";
import { policiesOnGroups, type AdminData } from "./useAdmin";

export function GroupPriorities({ data, group, run, choose }: {
  data: AdminData; group: Group; run: (change: () => Promise<unknown>, word: string) => Promise<void>; choose: (target: Target) => void;
}) {
  const set = policiesOnGroups(data, group.type);
  if (!set.length) return null;
  const move = (from: number, to: number) => {
    const ids = set.map((each) => each.group.id);
    ids.splice(to, 0, ...ids.splice(from, 1));
    void run(() => adminApi.placeGroups(group.type, ids), t("admin.saved"));
  };
  return (
    <div className="ac-priorities">
      <h4>{t(group.onlyOn ? "admin.priorities.on" : "admin.priorities.title")}</h4>
      {!group.onlyOn && set.length > 1 && <p className="ac-choice-body">{t("admin.priorities.body")}</p>}
      <ol>
        {set.map(({ group: each }, at) => (
          <li key={each.id}>
            {!group.onlyOn && <span className="muted">{at + 1}</span>}
            <button className="ac-link grow" onClick={() => choose({ kind: "group", group: each })}>{each.name}</button>
            {!group.onlyOn && set.length > 1 && (
              <>
                <button className="icon-button small" disabled={at === 0} aria-label={t("admin.priorities.up", { group: each.name })} onClick={() => move(at, at - 1)}><Icon name="up" size={16} /></button>
                <button className="icon-button small" disabled={at === set.length - 1} aria-label={t("admin.priorities.down", { group: each.name })} onClick={() => move(at, at + 1)}><Icon name="down" size={16} /></button>
              </>
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}
