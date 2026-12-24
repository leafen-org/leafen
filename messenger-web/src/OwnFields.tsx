// What a person's profile says in the workspace's own fields, section by
// section, shown and filled in.
import { useContext, useEffect, useState } from "react";

import { callMethod } from "./api";
import { fieldName, sectionID, type Field, type Section } from "./profileLayout";
import * as I from "./icons";
import { PeopleContext } from "./usePeople";
import { ReadFailed } from "./FailedLine";
import { SelectField } from "./SelectField";
import { useLive } from "./liveBus";
import { linkTarget } from "./mrkdwn";
import type { UserEvent } from "./usersWire.generated";
import type { Words } from "./words";

export type Values = Record<string, { value: string; alt?: string }>;

/** The fields there are, and one person's words in them. */
export function useOwnFields(user: string): { fields: Field[]; values: Values; why: string; again: () => void } {
  const [read, setRead] = useState<{ fields: Field[]; values: Values }>({ fields: [], values: {} });
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let alive = true;
    void Promise.all([callMethod("team.profile.get", { visibility: "visible" }), callMethod("users.profile.get", { user })]).then(([team, person]) => {
      if (!alive) return;
      // One that couldn't be read says why, never as no fields.
      if (!team.ok || !person.ok) return setWhy(String(team.ok ? (person as { error?: string }).error : team.error));
      setWhy("");
      setRead({ fields: team.profile.fields, values: person.profile.fields ?? {} });
    });
    return () => {
      alive = false;
    };
  }, [user, turn]);
  useLive((event) => {
    if (event.type === "team_profile_change" || (event.type === "user_change" && (event.user as UserEvent["user"]).id === user)) setTurn((now) => now + 1);
  });
  return { ...read, why, again: () => setTurn((now) => now + 1) };
}

/** Whether a field's section shows (admin › 프로필 turns sections off). */
export const shownSection = (field: Field, off: string[]) => !off.some((one) => sectionID(one as Section) === (field.section_id || "XsABOUTME"));

/** A profile's fields of one section, filled in; on one's own, each empty
 * field one fills in oneself offered as "+ … 추가". */
export function OwnFields({ t, language, user, section = "about", mine, onAdd }: {
  t: Words; language: string; user: string; section?: Section; mine?: boolean; onAdd?: () => void;
}) {
  const { fields, values, why, again } = useOwnFields(user);
  const people = useContext(PeopleContext);
  if (why) return section === "about" ? <ReadFailed t={t} why={why} words={t("ownFieldsFailed")} onRetry={again} /> : null;
  return fields.filter((field) => (field.section_id || "XsABOUTME") === sectionID(section)).map((field) => {
    const said = values[field.id];
    const name = fieldName(t, field);
    if (!said?.value) {
      return mine && onAdd && (field.source ?? "user") === "user" ? (
        <button key={field.id} type="button" className="m-link-button m-profile-add" onClick={onAdd}><I.Plus size={15} />{t("addOwnField", { field: name })}</button>
      ) : null;
    }
    const link = field.type === "link" ? linkTarget(said.value) : null;
    const person = field.type === "user" ? people.users[said.value] : undefined;
    return (
      <p key={field.id} className="m-profile-line m-own-field">
        <small>{name}</small>{" "}
        {link ? <a href={link} target="_blank" rel="noreferrer noopener">{said.alt || said.value}</a>
          : field.type === "date" ? new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(new Date(`${said.value}T00:00`))
          : field.type === "user" ? <button type="button" className="m-link-button" onClick={() => people.open?.(said.value)}>{person?.profile?.display_name || person?.real_name || said.value}</button>
          : said.value}
      </p>
    );
  });
}

/** Whether a section has something to show: a field filled in, or, on one's
 * own profile, one to fill in. */
export function sectionHas(fields: Field[], values: Values, section: Section, mine: boolean) {
  return fields.some((field) => (field.section_id || "XsABOUTME") === sectionID(section) && (values[field.id]?.value || mine && (field.source ?? "user") === "user"));
}

export function OwnFieldInputs({ fields, values, onChange }: { fields: Field[]; values: Values; onChange: (values: Values) => void }) {
  return fields.map((field) => {
    const value = values[field.id]?.value ?? "";
    const set = (next: string) => onChange({ ...values, [field.id]: { ...values[field.id], value: next } });
    return (
      <label key={field.id} className="m-profile-field">
        <span className="m-field-label">{field.label || field.standard}</span>
        {field.type === "options_list" ? (
          <SelectField label={field.label || field.standard || ""} value={value} onChange={set}
            options={[{ value: "", label: "" }, ...(field.possible_values ?? []).map((one) => ({ value: one, label: one }))]} />
        ) : field.type === "long_text" ? (
          <textarea rows={4} maxLength={2000} value={value} onChange={(event) => set(event.target.value)} />
        ) : (
          <input type={field.type === "date" ? "date" : field.type === "link" ? "url" : "text"} maxLength={255} value={value} onChange={(event) => set(event.target.value)} />
        )}
        {field.hint && <span className="m-field-help">{field.hint}</span>}
      </label>
    );
  });
}
