// Someone put in an item who can't open its list: whoever put them there is
// asked whether to share it, and what each may do with it. Shared, they get its
// link in a direct message and hear of the items they were put in; later, they
// hear of neither.
import { useState } from "react";

import { act } from "../act";
import { mayShare } from "../askShare";
import { Confirm } from "../Confirm";
import { listed } from "../namesSaid";
import { SelectField } from "../SelectField";
import { sendLink } from "../sendLink";
import { Avatar } from "../ui";
import { useList } from "./Cell";
import { useListShares } from "./ListHead";
import type { Blind, ListData } from "./useListData";

export function ShareNamed({ blind, data, onClose }: { blind: Blind; data: ListData; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const [levels, setLevels] = useState<Record<string, string>>({});
  // One who may not share it isn't asked: the lock on their picture says it.
  const shares = useListShares(data);
  const called = (id: string) => list.named.users[id] ?? id;
  const share = async () => {
    onClose();
    if (!(await mayShare("canvas", { people: blind.people }))) return;
    for (const level of ["write", "read"]) {
      const to = blind.people.filter((id) => (levels[id] ?? "write") === level);
      if (to.length > 0 && !(await act("slackLists.access.set", { list_id: list.id, access_level: level, user_ids: to.join(","), item_ids: blind.items.join(",") }))) return;
    }
    if (await sendLink(blind.people, list.link)) list.say(t("givenShared"));
  };
  if (!shares) return null;
  return (
    <Confirm t={t} title={t("shareWithNamed", { names: listed(blind.people.map(called)) })} help={t("shareWithNamedHelp")} yes={t("share")} no={t("notNow")}
      className="m-share-named" onClose={onClose} onYes={() => void share()}>
      <ul>
        {blind.people.map((id) => (
          <li key={id}>
            <Avatar name={called(id)} size={36} id={id} />
            <strong>{called(id)}</strong>
            <SelectField small label={t("accessLevel")} value={levels[id] ?? "write"} onChange={(level) => setLevels((now) => ({ ...now, [id]: level }))}
              options={[{ value: "read", label: t("mayView") }, { value: "write", label: t("mayEdit") }]} />
          </li>
        ))}
      </ul>
    </Confirm>
  );
}
