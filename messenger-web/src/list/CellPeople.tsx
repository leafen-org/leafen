// The people in a list's cell, each opening their profile, by their picture and
// name or (a field not showing names) the picture alone; a lock on the picture
// of one who can't open the list.
import { useEffect } from "react";

import "./notInList.css";
import * as I from "../icons";
import { Avatar } from "../ui";
import { useList } from "./Cell";

export function CellPeople({ people, bare }: { people: string[]; bare?: boolean }) {
  const list = useList();
  const { lacking, t } = list;
  const all = people.join(",");
  useEffect(() => lacking.ask(all.split(",")), [all, lacking.ask]);
  return people.map((id) => {
    const name = list.named.users[id] ?? id;
    const shut = lacking.of(id);
    return (
      <button key={id} type="button" className="m-cell-person" aria-label={shut ? `${name}, ${t("notInList")}` : name} title={shut ? t("cannotOpenList", { name }) : bare ? name : undefined}
        onClick={(event) => (event.stopPropagation(), list.openPerson(id))}>
        <span className="m-cell-face"><Avatar name={name} size={20} id={id} />{shut && <span className="m-cell-shut"><I.Lock size={10} /></span>}</span>
        {!bare && <span>{name}</span>}
      </button>
    );
  });
}
