// The people a search finds: cards with their photo, name — the searched words
// lit —, whether they are active, their title, the time where they are and, an
// owner's, that they are one; kept by title, by kind of account and by what is
// celebrated, in an order. Pressed, a card opens their profile beside the
// results.
import { useMemo, useState } from "react";

import { calledName as nameOf } from "../personName";
import { usePeopleKinds } from "../PeopleKinds";
import * as I from "../icons";
import { calledBy } from "../peopleNames";
import { PresenceMark, StatusEmoji } from "../Presence";
import { localTime } from "../ProfilePane";
import { Avatar } from "../ui";
import type { User } from "../usePeople";
import { formatNumber, type Word, type Words } from "../words";
import { Dropping } from "./Filters";
import { lit } from "./SearchCard";
import { Counted, NoResults, Sorting } from "./Sorting";
import { noted } from "../namesSaid";

type Order = "relevant" | "az" | "za";
const ORDERS: readonly (readonly [Order, Word])[] = [["relevant", "mostRelevant"], ["az", "sortAZ"], ["za", "sortZA"]];

/** The people found by what is searched, by any name of theirs. */
export const foundPeople = (users: Record<string, User>, wanted: string) =>
  Object.values(users).filter((user) => !user.is_bot && !user.deleted && calledBy({ id: user.id, name: nameOf(user) }, wanted));

// users and openPerson come from the app itself, whose hook this is: what it
// gives its screens (PeopleHere) is not there to read yet.
export function usePeopleResults(o: { t: Words; language: string; me: string; users: Record<string, User>; openPerson: (id: string) => void; wanted: string; words: string[]; on: boolean }) {
  const { t, language, me, users } = o;
  const [title, setTitle] = useState("");
  const [order, setOrder] = useState<Order>("relevant");
  const kinds = usePeopleKinds(t, users);
  const shown = useMemo(() => {
    if (!o.on) return [];
    const words = title.trim().toLowerCase();
    const byName = (a: User, b: User) => nameOf(a).localeCompare(nameOf(b), language);
    const starts = (user: User) => (nameOf(user).toLowerCase().startsWith(o.wanted) ? 0 : 1);
    return (kinds.left ? Object.values(users).filter((user) => user.deleted && !user.is_bot && calledBy({ id: user.id, name: nameOf(user) }, o.wanted)) : foundPeople(users, o.wanted))
      .filter((user) => (!words || user.profile?.title?.toLowerCase().includes(words)) && kinds.keeps(user))
      .sort((a, b) => (order === "az" ? byName(a, b) : order === "za" ? byName(b, a) : starts(a) - starts(b) || Number(a.id === me) - Number(b.id === me) || byName(a, b)));
  }, [o.on, users, o.wanted, title, kinds.key, order, language, me]);
  const behind = kinds.count;
  const filters = (
    <>
      <Dropping label={title.trim() || t("jobTitle")} mark={null} on={Boolean(title.trim())} name={t("jobTitle")}>
        {() => (
          <div className="m-search-find m-search-title">
            <I.Search size={16} />
            <input autoFocus value={title} placeholder={t("titleExample")} aria-label={t("jobTitle")} onChange={(event) => setTitle(event.target.value)} />
          </div>
        )}
      </Dropping>
      <Dropping label={behind > 0 ? noted(t("moreWord"), formatNumber(behind)) : t("moreWord")} mark={<I.Filter size={14} />} on={behind > 0} name={t("searchMoreFilters")}>
        {() => kinds.rows}
      </Dropping>
      {(title.trim() || behind > 0) && <button type="button" className="m-link-button" onClick={() => (setTitle(""), kinds.clear())}>{t("resetFilters")}</button>}
    </>
  );
  const list = (
    <>
      <Sorting t={t} orders={ORDERS} order={order} onOrder={setOrder} />
      <Counted t={t} total={shown.length} />
      <div className="m-search-people" role="list">
        {shown.map((user) => (
          <div key={user.id} role="listitem">
            <button type="button" className="m-search-person" onClick={() => o.openPerson(user.id)}>
              <span className="m-search-who">
                <Avatar name={nameOf(user)} size={72} id={user.id} />
                <span>
                  <strong>{lit(nameOf(user), o.words)}{user.id === me && noted("", t("meWord"))} <PresenceMark t={t} id={user.id} /> <StatusEmoji t={t} language={language} id={user.id} /></strong>
                  {user.profile?.title && <small>{lit(user.profile.title, o.words)}</small>}
                </span>
              </span>
              <span className="m-search-time"><I.Clock size={20} /> {t("localTime", { time: localTime({ language }, user) })}</span>
              {(user.is_primary_owner || user.is_owner) && <span className="m-search-role">{t("workspaceOwner")}</span>}
            </button>
          </div>
        ))}
      </div>
      {shown.length === 0 && <NoResults t={t} />}
    </>
  );
  return { filters, list };
}
