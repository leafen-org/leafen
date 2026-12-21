// The directory's people, as Slack's: a search over names, titles and
// addresses, filters (a title, and those of 더 보기 — PeopleKinds.tsx), the order, and a card a person — their photo, name,
// whether they are active, and their title; one's own says so and offers to
// edit it. A card opens the person's profile beside the directory.
import { useContext, useMemo, useState } from "react";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import { searchedWords } from "./peopleNames";
import { PresenceMark, StatusEmoji } from "./Presence";
import { usePeopleKinds } from "./PeopleKinds";
import { Pick } from "./Pick";
import { Avatar } from "./ui";
import { PeopleContext, type User } from "./usePeople";
import type { Words } from "./words";

type Sort = "recommended" | "az" | "za";

export const nameOf = (user: User) => user.profile?.display_name || user.profile?.real_name || user.real_name || user.name || user.id;

/** outside keeps to the people of other organizations (the "외부" tab). */
export function DirectoryPeople(props: { t: Words; language: string; me: string; query: string; recent: string[]; outside?: boolean }) {
  const { t, language, me } = props;
  const people = useContext(PeopleContext);
  const [title, setTitle] = useState("");
  const kinds = usePeopleKinds(t, people.users);
  const [sort, setSort] = useState<Sort>("recommended");
  const [open, setOpen] = useState<"title" | "more" | null>(null);
  const narrowed = Boolean(title.trim()) || kinds.count > 0;

  const shown = useMemo(() => {
    const wanted = props.query.trim().toLowerCase();
    const words = title.trim().toLowerCase();
    const recent = new Map(props.recent.map((id, i) => [id, i]));
    // Slack's "most recommended" order is its own; the reader first, then
    // those they last wrote with, is what this directory reads as it.
    const near = (user: User) => (user.id === me ? -1 : (recent.get(user.id) ?? Infinity));
    const byName = (a: User, b: User) => nameOf(a).localeCompare(nameOf(b), language);
    return Object.values(people.users)
      .filter((user) => {
        const profile = user.profile ?? {};
        // What their fields shown in search say finds them too (peopleNames.ts).
        const found = [profile.display_name, profile.real_name, user.real_name, profile.title, profile.email, ...searchedWords(user.id)].some((value) => value?.toLowerCase().includes(wanted));
        return (!props.outside || Boolean(user.is_external)) && (!wanted || found) && (!words || profile.title?.toLowerCase().includes(words)) &&
          kinds.keeps(user);
      })
      .sort((a, b) => (sort === "az" ? byName(a, b) : sort === "za" ? byName(b, a) : Math.sign(near(a) - near(b) || 0) || byName(a, b)));
  }, [people.users, props.query, title, kinds.key, sort, language, me, props.recent, props.outside]);

  return (
    <>
      <div className="m-filters">
        <span className="m-pick">
          <button type="button" className={`m-pick-button${title.trim() ? " m-pressed" : ""}`} aria-expanded={open === "title"} onClick={() => setOpen(open === "title" ? null : "title")}>
            {title.trim() || t("jobTitle")}
            <I.Caret size={14} />
          </button>
          {open === "title" && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setOpen(null)} />
              <div className="m-menu m-pick-menu m-pick-search">
                <label className="m-directory-field">
                  <I.Search size={16} />
                  <input autoFocus value={title} aria-label={t("jobTitle")} placeholder={t("titleExample")} onChange={(event) => setTitle(event.target.value)} />
                </label>
              </div>
            </>
          )}
        </span>
        <span className="m-pick">
          <button
            type="button"
            className={`m-pick-button${kinds.count > 0 ? " m-pressed" : ""}`}
            aria-expanded={open === "more"}
            onClick={() => setOpen(open === "more" ? null : "more")}
          >
            <I.Filter size={14} />
            {t("moreWord")}
            <I.Caret size={14} />
          </button>
          {open === "more" && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setOpen(null)} />
              <div className="m-menu m-pick-menu m-pick-kinds" role="menu">{kinds.rows}</div>
            </>
          )}
        </span>
        {narrowed && (
          <button type="button" className="m-link-button" onClick={() => (setTitle(""), kinds.clear())}>{t("resetFilters")}</button>
        )}
        <span className="m-filters-end">
          <Pick<Sort> right value={sort} onPick={setSort} items={[["recommended", t("sortRecommended")], ["az", t("sortAZ")], ["za", t("sortZA")]]} />
        </span>
      </div>
      {shown.length === 0 && <p className="m-directory-none">{t("noPeopleFound")}</p>}
      <div className="m-people-grid" role="list">
        {shown.map((user) => (
          <div key={user.id} className="m-person-card" role="listitem">
            <button type="button" className="m-person-open" aria-label={nameOf(user)} onClick={() => people.open?.(user.id)}>
              <Avatar name={nameOf(user)} size={182} id={user.id} />
              <strong>
                <span>{nameOf(user)}</span>
                <PresenceMark t={t} id={user.id} />
                <StatusEmoji t={t} language={language} id={user.id} />
              </strong>
              <small>{user.profile?.title || (user.id === me ? t("thatsYou") : user.is_invited_user ? t("invitedMember") : user.deleted ? t("kindDeactivated") : "")}</small>
            </button>
            {user.id === me && (
              <button type="button" className="m-outline m-person-edit" onClick={() => broadcast({ type: "edit_profile" })}><I.Edit size={16} /> {t("edit")}</button>
            )}
          </div>
        ))}
      </div>
    </>
  );
}
