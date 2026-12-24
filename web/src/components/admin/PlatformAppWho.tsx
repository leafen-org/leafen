import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppGroup, AppTenancy } from "@/appPlatformWire.generated";
import { listed } from "@/lib/sentenceGap";
import type { Session } from "@/types";
import { AppGrantPeopleDialog } from "./AppGrantPeopleDialog";
import { findPlatformPeople, readPlatformApps, type PlatformGroup } from "./platformAppsApi";
import type { PlatformPerson, PlatformWho } from "./platformAskedApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppReview.module.css";

/** Who a review leaves the app to: as it was before ("kept"), everyone, the administrator alone, or those chosen. */
export type PlatformWhoChoice = { of: "kept" | "everyone" | "me" } | { of: "some"; people: PlatformPerson[]; groups: PlatformGroup[] };

/** How many of the people chosen are named; the rest are counted. */
const NAMED = 3;

/** The people and the groups an app is given to, in a line. */
export function chosenText(people: readonly PlatformPerson[], groups: readonly string[], t: (key: string, values?: Record<string, unknown>) => string): string {
  const names = people.map((person) => person.name || person.email);
  return listed([...names.slice(0, NAMED), names.length > NAMED && t("apps.platform.whoMore", { count: names.length - NAMED }),
    ...groups.slice(0, NAMED).map((name) => t("apps.platform.whoGroup", { name })), groups.length > NAMED && t("apps.platform.whoMoreGroups", { count: groups.length - NAMED })]);
}

/** The server as the picker's one place to choose from: its accounts, and the company's groups. */
const SERVER: AppTenancy = { key: "server", name: "" } as AppTenancy;
const asGroup = (group: PlatformGroup) => ({ id: group.ID, name: group.Name, members: group.Members } as AppGroup);

/**
 * Choosing the people and the company groups an app is given to, in the
 * window page plugins' people are chosen in. At least one is, so a choice
 * never opens the app to everyone.
 */
export function PlatformAppPeopleDialog({ session, name, people, groups, known, onSave, onClose }: {
  session: Session;
  name: string;
  people: readonly PlatformPerson[];
  /** The ids of the groups chosen, and the groups there are, read as it opens where they aren't here yet. */
  groups: readonly string[];
  known?: readonly PlatformGroup[];
  onSave(chosen: { people: PlatformPerson[]; groups: PlatformGroup[] }): Promise<void> | void;
  onClose(): void;
}) {
  const { t } = useTranslation("serverConsole");
  // Those listed as they were found: whoever is chosen was, or was chosen before.
  const [found] = useState(() => new Map(people.map((person) => [person.userId, person])));
  const [there] = useState(() => new Map((known ?? []).map((group) => [group.ID, group])));
  const [load] = useState(() => ({
    people: async (of: Session, _: string, query: string) => {
      const answer = await findPlatformPeople(of, query);
      for (const person of answer.people) found.set(person.userId, person);
      return answer;
    },
    groups: async (of: Session) => {
      const all = known ?? (await readPlatformApps(of)).groups;
      for (const group of all) there.set(group.ID, group);
      return all.map(asGroup);
    },
  }));
  return (
    <AppGrantPeopleDialog session={session} tenancy={SERVER} name={name} lead={t("apps.platform.whoLead")} guests={t("apps.platform.whoGuests")} needsOne={t("apps.platform.whoPickFirst")}
      current={{ tenancyKey: SERVER.key, everyone: false, userIds: people.map((person) => person.userId), groupIds: [...groups] }}
      loadPeople={load.people} loadGroups={load.groups} onClose={onClose}
      onSave={(grant) => onSave({
        people: (grant.userIds ?? []).flatMap((id) => found.get(id) ?? []), groups: (grant.groupIds ?? []).flatMap((id) => there.get(id) ?? []),
      })} />
  );
}

/**
 * Who may use an app as it is installed for the first time: every account
 * but guests, the administrator alone to try it first, or those chosen. An
 * app removed before, whose data is kept, starts with those who could use it.
 */
export function PlatformAppWho({ session, name, before, choice, busy, onChoose }: {
  session: Session;
  name: string;
  /** Who may use it unless something else is chosen. */
  before: PlatformWho;
  choice: PlatformWhoChoice;
  busy: boolean;
  onChoose(choice: PlatformWhoChoice): void;
}) {
  const { t } = useTranslation("serverConsole");
  const group = useId();
  const [choosing, setChoosing] = useState(false);
  const [chosen, setChosen] = useState<Extract<PlatformWhoChoice, { of: "some" }>>({ of: "some", people: before.people ?? [], groups: [] });
  const option = (of: PlatformWhoChoice["of"], label: string, hint?: string, press?: () => void) => (
    <label className={own.choice} data-platform-app-review-who={of}>
      <input type="radio" name={group} checked={choice.of === of} disabled={busy} onChange={() => onChoose(of === "some" ? chosen : { of })}
        // A press of the pointer's opens the window it is chosen in at once; the keys that move among the choices don't.
        onClick={(event) => { if (press && event.detail > 0) press(); }} />
      <span>{label}{hint ? <span>{hint}</span> : null}</span>
    </label>
  );
  const nobody = choice.of === "some" && !choice.people.length && !choice.groups.length;
  return (
    <fieldset className={own.who} data-platform-app-review-reach>
      <legend>{t("apps.review.whoTitle")}</legend>
      {before.of === "everyone" ? null : option("kept", t("apps.platform.whoKept"), before.of === "guests" ? t("apps.platform.everyoneAndGuests")
        : before.nobody ? t("apps.platform.whoNobody") : listed([chosenText(before.people ?? [], [], t), !!before.groups?.length && t("apps.people.groupsCount", { count: before.groups.length })]))}
      {option("everyone", t("apps.platform.everyone"))}
      {option("me", t("apps.platform.whoMe"), t("apps.platform.whoMeNote"))}
      {option("some", t("apps.platform.whoSome"), undefined, () => setChoosing(true))}
      {choice.of === "some" ? (
        <div className={own.chosen}>
          {nobody ? null : <span data-platform-app-review-who-chosen>{chosenText(choice.people, choice.groups.map((each) => each.Name), t)}{" "}</span>}
          <button type="button" className={styles.inlineLink} disabled={busy} data-platform-app-review-who-choose onClick={() => setChoosing(true)}>
            {t(nobody ? "apps.platform.whoPick" : "apps.platform.whoChange")}</button>
        </div>
      ) : null}
      {choosing ? (
        <PlatformAppPeopleDialog session={session} name={name} people={chosen.people} groups={chosen.groups.map((each) => each.ID)}
          onClose={() => setChoosing(false)} onSave={(picked) => {
            const next = { of: "some" as const, ...picked };
            setChosen(next);
            onChoose(next);
            setChoosing(false);
          }} />
      ) : null}
    </fieldset>
  );
}
