// The directory's user groups, as Slack's: found by name or handle, the
// disabled shown when asked, in order of name either way; a row opens the
// group beside the directory.
import { useMemo, useState } from "react";

import { broadcast } from "./liveBus";
import { Pick } from "./Pick";
import { useUsergroups } from "./usergroups";
import type { Words } from "./words";

type Sort = "az" | "za";

export function DirectoryGroups(props: { t: Words; language: string; query: string }) {
  const { t, language } = props;
  const groups = useUsergroups();
  const [withDisabled, setWithDisabled] = useState(false);
  const [sort, setSort] = useState<Sort>("az");
  const shown = useMemo(() => {
    const wanted = props.query.trim().toLowerCase().replace(/^@/, "");
    return Object.values(groups)
      .filter((group) => (withDisabled || !group.date_delete) && (!wanted || [group.name, group.handle, group.description].some((value) => value?.toLowerCase().includes(wanted))))
      .sort((a, b) => a.name.localeCompare(b.name, language) * (sort === "az" ? 1 : -1));
  }, [groups, withDisabled, sort, props.query, language]);
  return (
    <>
      <div className="m-filters">
        <button type="button" className={`m-pick-button${withDisabled ? " m-pressed" : ""}`} aria-pressed={withDisabled} onClick={() => setWithDisabled(!withDisabled)}>
          {t(withDisabled ? "withDisabledGroups" : "withoutDisabledGroups")}
        </button>
        <span className="m-filters-end">
          <Pick<Sort> right value={sort} onPick={setSort} items={[["az", "A–Z"], ["za", "Z–A"]]} />
        </span>
      </div>
      {shown.length === 0 ? (
        <div className="m-directory-none">
          <strong>{t("noResults")}</strong>
          <p>{t("noUsergroups")}</p>
        </div>
      ) : (
        <div className="m-channel-list" role="list">
          {shown.map((group) => (
            <button key={group.id} type="button" role="listitem" className="m-group-item" onClick={() => broadcast({ type: "open_usergroup", usergroup: group.id })}>
              <span>
                <strong>{group.name}</strong> <span className="m-dim">@{group.handle}</span>
              </span>
              <small>
                {t("memberCount", { count: group.users?.length ?? 0 })}
                {group.date_delete ? ` · ${t("kindDeactivated")}` : group.description ? ` · ${group.description}` : ""}
              </small>
            </button>
          ))}
        </div>
      )}
    </>
  );
}
