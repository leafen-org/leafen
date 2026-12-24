import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppGroup, AppTenancy } from "@/appPlatformWire.generated";
import type { Session } from "@/types";
import { AppGrantPeopleDialog } from "./AppGrantPeopleDialog";
import type { PlatformPerson } from "./platformAskedApi";
import { findPlatformPeople, type PlatformApp } from "./platformAppsApi";
import { setPlatformManagers, type PlatformManagers } from "./platformManagersApi";
import { platformRefusalText } from "./platformRefusals";

/** The server as the picker's one place to choose from; no group manages an app. */
const SERVER: AppTenancy = { key: "server", name: "" } as AppTenancy;
const noGroups = async (): Promise<AppGroup[]> => [];

/** Finds people by the start of a name or an address. */
export type FindPeople = (session: Session, find: string) => Promise<{ people: PlatformPerson[]; more: boolean }>;

/**
 * Choosing who manages an app, in the window the people who may use one are
 * chosen in: those who do now stand first in it, who can't log in said so.
 */
export function PlatformManagersPicker({ session, name, title, lead, notes, people = [], off, except, single, saveLabel, hint, find = findPlatformPeople, onSave, onClose }: {
  session: Session;
  name: string;
  title: string;
  lead: string;
  notes?: readonly string[];
  /** Those chosen as it opens, and which of them can't log in. */
  people?: readonly PlatformPerson[];
  off?: ReadonlySet<string>;
  /** Someone who isn't offered: whoever leaves. */
  except?: string;
  single?: boolean;
  saveLabel?: string;
  hint?(chosen: number): string;
  /** Where they are found: among the server's accounts, for its administrators, or those the reader finds. */
  find?: FindPeople;
  onSave(people: PlatformPerson[]): Promise<void> | void;
  onClose(): void;
}) {
  const { t } = useTranslation("serverConsole");
  const [found] = useState(() => new Map(people.map((person) => [person.userId, person])));
  const [load] = useState(() => async (of: Session, _: string, query: string) => {
    const answer = await find(of, query);
    const others = answer.people.filter((person) => person.userId !== except);
    for (const person of others) if (!found.has(person.userId)) found.set(person.userId, person);
    if (query) return { people: others, more: answer.more };
    const now = people.map((person) => off?.has(person.userId) ? { ...person, name: t("apps.platform.managers.off", { name: person.name || person.email }) } : person);
    return { people: [...now, ...others.filter((person) => !people.some((each) => each.userId === person.userId))], more: answer.more };
  });
  return (
    <AppGrantPeopleDialog session={session} tenancy={SERVER} name={name} title={title} lead={lead} notes={notes} guests={t("apps.platform.managers.pickGuests")} needsOne={t("apps.platform.managers.handNone")}
      single={single} saveLabel={saveLabel} hint={hint} failed={(failure) => platformRefusalText(failure, t, t("apps.platform.managers.failed"))}
      current={{ tenancyKey: SERVER.key, everyone: false, userIds: people.map((person) => person.userId), groupIds: [] }}
      loadPeople={load} loadGroups={noGroups} onClose={onClose}
      onSave={(grant) => onSave((grant.userIds ?? []).flatMap((id) => found.get(id) ?? []))} />
  );
}

/**
 * Passing an app on to people who manage it in the administrators' place, or
 * changing who of them do. It says first what that means — who sees its files
 * from then on, what stays the administrators', and what it doesn't hold back
 * — and asks for two people, so that one leaving leaves someone.
 */
export function PlatformAppHandDialog({ session, app, onDone, onClose }: {
  session: Session;
  app: Pick<PlatformApp, "id" | "name"> & { managers?: PlatformManagers };
  onDone(managers: PlatformManagers): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const now = app.managers?.people ?? [];
  return (
    <PlatformManagersPicker session={session} name={app.name} title={t("apps.platform.managers.handTitle", { name: app.name })}
      lead={t("apps.platform.managers.handLead")} notes={[t("apps.platform.managers.handStays"), t("apps.platform.managers.handDisk")]}
      people={now.map(({ userId, name, email }) => ({ userId, name, email }))} off={new Set(now.filter((person) => person.off).map((person) => person.userId))}
      saveLabel={t(app.managers?.handed ? "common:actions.save" : "apps.platform.managers.handSave")}
      hint={(chosen) => chosen < 2 ? t("apps.platform.managers.handTwo") : ""} onClose={onClose}
      onSave={async (people) => onDone((await setPlatformManagers(session, app.id, people.map((person) => person.userId))).managers)} />
  );
}
