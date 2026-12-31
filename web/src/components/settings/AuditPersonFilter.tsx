import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { listAuditPeople } from "@/lib/accountHistory";
import { withPersonDistinction } from "@/lib/peopleDirectory";
import type { OrganizationAuditEvent, OrganizationAuditPeople } from "@/organizationAuditWire.generated";
import type { OrganizationSettingsMember } from "@/organizationWire.generated";
import { ListNotice } from "./SettingsRowNotice";

/** Someone the person filter offers. */
export type AuditPerson = { userId: string; displayName: string };

export type FindAuditPeople = (words: string, signal: AbortSignal) => Promise<{ people: AuditPerson[]; more: boolean }>;

/** What the server's filter calls everyone who has deleted their account (organization_audit_people.go). */
const DELETED = "deleted";

/** What was found for the words, asked for once they stay a moment; whether asking failed, and asking again. */
function useFound<T>(words: string, find: ((words: string, signal: AbortSignal) => Promise<T>) | undefined) {
  const [found, setFound] = useState<{ words: string; answer: T } | null>(null);
  const [failed, setFailed] = useState<string | null>(null);
  const [again, setAgain] = useState(0);
  useEffect(() => {
    setFailed(null);
    if (!find) {
      setFound(null);
      return;
    }
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      find(words, controller.signal).then((answer) => setFound({ words, answer }), () => { if (!controller.signal.aborted) setFailed(words); });
    }, words ? 250 : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [again, find, words]);
  return { answer: found?.words === words ? found.answer : null, failed: failed === words, retry: () => setAgain((count) => count + 1) };
}

/**
 * The audit log's filter by who did it: the organization's people, then
 * those who left it and the apps the log still has lines by, each under a
 * heading, and "알 수 없는 사용자" for the lines of everyone who has deleted
 * their account. The filter offered only the members and whoever the lines
 * read so far were by, so someone removed a while ago — whom the log is
 * asked about most — was nowhere in it (2026-12-28).
 */
export function AuditPersonFilter({ organizationId, workspaceId, members, membersWhole, findPeople, events, names, value, onChange }: {
  organizationId: string;
  workspaceId: string;
  /** The members in hand: all of them where `membersWhole`, else the settings' first window. */
  members: OrganizationSettingsMember[];
  membersWhole: boolean;
  findPeople?: FindAuditPeople;
  /** The lines read so far, whose people it offers until the server says who else there is. */
  events: OrganizationAuditEvent[];
  names: Readonly<Record<string, string>>;
  value: string;
  onChange(actor: string): void;
}) {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const [words, setWords] = useState("");
  const [chosen, setChosen] = useState<AuditPerson | null>(null);
  // Where the settings hold only the members' first window, the filter's
  // search finds the rest on the server — those in hand that the words find
  // meanwhile; the one chosen keeps its name.
  const searched = useFound(words, membersWhole || !words ? undefined : findPeople);
  const read = useMemo(() => (asked: string, signal: AbortSignal) => listAuditPeople(organizationId, asked, signal, workspaceId), [organizationId, workspaceId]);
  const whole = useFound("", read), more = Boolean(whole.answer?.more);
  const narrowed = useFound(words, more && words ? read : undefined);
  const others: OrganizationAuditPeople | null = narrowed.answer ?? whole.answer;
  const unknown = t("auditUnknownPerson");
  // By name as the members table and the server's search order them: the
  // reader's language, case and accents aside, numbers by their value.
  const byName = new Intl.Collator(i18n.language, { sensitivity: "base", numeric: true });
  const inOrder = (people: AuditPerson[]) => [...people].sort((a, b) =>
    byName.compare(a.displayName, b.displayName) || (a.userId < b.userId ? -1 : a.userId > b.userId ? 1 : 0));
  const holds = (name: string) => name.toLocaleLowerCase().includes(words.toLocaleLowerCase());
  const standing = (kind: string) => inOrder((others?.people ?? []).filter((person) => person.standing === kind && holds(person.name))
    .map((person) => ({ userId: person.userId, displayName: person.name })));
  const left = standing("left"), apps = standing("app"), apart = new Set(others?.people.map((person) => person.userId));
  // The organization's people, and anyone else the lines read name who isn't
  // among those either: a workspace owner's log has no member list.
  const lined = [...new Map(events.flatMap((event) => event.actorId && event.actorId !== "scim" && !apart.has(event.actorId)
    && !members.some((member) => member.userId === event.actorId)
    ? [[event.actorId, { userId: event.actorId, displayName: names[event.actorId] || event.actorName || "" }] as const] : [])).values()]
    .filter((person) => person.displayName);
  const inHand = inOrder([...members.map((member) => ({ userId: member.userId, displayName: member.displayName })), ...lined,
    ...(others?.people ?? []).filter((person) => person.standing === "member").map((person) => ({ userId: person.userId, displayName: person.name }))]);
  const people = searched.answer ? searched.answer.people : words ? inHand.filter((person) => holds(person.displayName)) : inHand;
  const gone = Boolean(others?.deleted) && holds(unknown);
  const offered = new Set([...people, ...left, ...apps].map((person) => person.userId).concat(gone ? [DELETED] : []));
  const finding = Boolean(words) && (!membersWhole && Boolean(findPeople) && !searched.answer && !searched.failed || more && !narrowed.answer && !narrowed.failed);
  const failed = [searched, whole, narrowed].filter((each) => each.failed);
  const option = (person: AuditPerson, group?: string) => (
    <option key={person.userId} value={person.userId} data-group={group}>{withPersonDistinction(person.userId, person.displayName)}</option>
  );
  return (
    <AppSelect value={value} aria-label={t("auditFilterPerson")} data-audit-actor menuFitsWords
      search={{
        ariaLabel: t("searchPeoplePlaceholder"), placeholder: t("searchPeoplePlaceholder"),
        noResultsLabel: failed.length ? undefined : finding ? t("auditPeopleFinding") : t("noSearchResults"),
        match: (each) => offered.has(each.value), onQueryChange: (typed) => setWords(typed.trim()),
        notice: failed.length
          ? <ListNotice role="alert" onRetry={() => failed.forEach((each) => each.retry())} data-audit-people-failed>{t("auditPeopleFindFailed")}</ListNotice>
          : searched.answer?.more || others?.more
            ? <ListNotice tone="notice" data-audit-people-first>{t("auditPeopleFirst", { most: searched.answer?.more ? searched.answer.people.length : others?.people.length })}</ListNotice>
            : undefined,
      }}
      onChange={(event) => {
        const next = [...people, ...left, ...apps].find((person) => person.userId === event.target.value);
        if (next) setChosen(next);
        onChange(event.target.value);
      }}>
      <option value="">{t("auditEveryone")}</option>
      {value && !offered.has(value)
        ? <option value={value}>{value === DELETED ? unknown : names[value] || (chosen?.userId === value ? chosen.displayName : "") || value}</option> : null}
      {people.map((person) => option(person))}
      {left.map((person) => option(person, t("auditPeopleLeft")))}
      {gone ? <option value={DELETED} data-group={t("auditPeopleLeft")}>{unknown}</option> : null}
      {apps.map((person) => option(person, t("auditPeopleApps")))}
    </AppSelect>
  );
}
