import { isValidElement, cloneElement, useMemo, type ReactNode } from "react";
import { directoryPeople, personName, withPersonDistinction } from "@/lib/peopleDirectory";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { i18next } from "@/i18n";
import { pageIconSource, usePageNames } from "@/lib/pageNames";
import type { DbProperty, FilterGroup, Page } from "@/lib/types";
import { RELATIVE_SPRINTS, relativeSprintOf, sprintFilterValue, type RelativeSprint } from "@/shared/database/queryFilterPolicy";
import { PageIconGlyph } from "../page/PageIcon";
import { pageNamedTitle, UnseenPageIcon, type PageNamed } from "../page/PageNamed";
import { PersonAvatar } from "../people/PersonAvatar";
import { relativeSprintIds } from "./databaseSprintContext";
import { filterPropertyForComparison } from "./databaseFilterPolicy";
import { databaseViewLabels } from "./databaseViewLabels";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { personLabel } from "./people";
import { FILTER_PAGE_CHIP_ICON, useFilterThisPage, type FilterThisPage } from "./filterThisPage";
import { useDataSourcePages } from "@/lib/dataSourcePages";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { relationSession, relationWorkspace, useRelationRowsInOrder } from "./relationPageOrder";
import { useRelationPagesNamedIn } from "./relationPagesNamed";
import { currentPageFilterValue, currentUserFilterValue, isCurrentPageFilterValue, isCurrentUserFilterValue } from "./query";

// The people or pages a person or relation filter offers, for its pill's
// editor, an advanced rule and a phone's sheet alike. Each list is made once
// for its people or pages, not at every draw, and a pick's picture only
// where one is drawn: a related database's 10,000 pages made 20,000 icons at
// each move of the pointer (2026-12-13).

// The relative values by id: "나", "이 페이지", a sprint relation's places.
const PICK_ME = "__leafen_current_user__", THIS_PAGE = "__leafen_current_page__", SPRINT = "__leafen_sprint:";

export function filterPickId(item: unknown) {
  if (isCurrentUserFilterValue(item)) return PICK_ME;
  if (isCurrentPageFilterValue(item)) return THIS_PAGE;
  const sprint = relativeSprintOf(item);
  if (sprint) return SPRINT + sprint;
  return typeof item === "string" ? item.trim() : "";
}

export function filterPickValue(id: string): unknown {
  if (id === PICK_ME) return currentUserFilterValue();
  if (id === THIS_PAGE) return currentPageFilterValue();
  return id.startsWith(SPRINT) ? sprintFilterValue(id.slice(SPRINT.length) as RelativeSprint) : id;
}

/** The people or pages a filter has chosen, by the ids its list gives them: "나", "이 페이지" and a sprint's places too. */
export function chosenFilterPicks(value: unknown): string[] {
  const items = Array.isArray(value) ? value : value == null || value === "" ? [] : [value];
  return items.map(filterPickId).filter(Boolean);
}

/** Where a pick's picture is drawn: its row in a computer's list, its chip there once chosen, and the same in a phone's sheet. */
export type FilterPickPlace = "row" | "chip" | "sheet" | "sheetChip";

export type FilterPick = {
  id: string; label: string;
  /** Its picture at the size of where it is drawn; none for a choice listed bare. */
  icon?(place: FilterPickPlace): ReactNode;
  /** A page's chip, its name in 500 3px after its icon; a person's keeps 6px. */
  page?: boolean;
  /** A page out of the reader's sight: named as one everywhere (PageNamed.tsx), and no link. */
  unseen?: boolean;
  /** Its mark beside its name, listed and chosen: a template's own page's "이 템플릿" (FilterThisPage `template`). */
  note?: string;
};

export const filterPickLabel = (pick: Pick<FilterPick, "label">) => pick.label;

/** The page a pick is, to open from its chip; none for a person, "이 페이지", a sprint's place or a page out of sight. */
export const filterPickPageId = (pick: FilterPick) => pick.page && !pick.unseen && pick.id !== THIS_PAGE ? pick.id : null;

const NONE: readonly FilterPick[] = [];
const NO_IDS: readonly string[] = [];

/** The chosen as a list names them, else as `others` do, by their own ID where neither has one; the list gone through once for them all. */
export function useChosenPicks(all: readonly FilterPick[], chosen: readonly string[], others: readonly FilterPick[] = NONE): readonly FilterPick[] {
  const ids = chosen.join("\n");
  return useMemo(() => {
    const listed = new Map<string, FilterPick>(chosen.map((id) => [id, { id, label: id }]));
    for (const pick of others) if (listed.has(pick.id)) listed.set(pick.id, pick);
    if (chosen.length) for (const pick of all) if (listed.has(pick.id)) listed.set(pick.id, pick);
    return chosen.map((id) => listed.get(id)!);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the chosen by their IDs: a new list of them at each draw
  }, [all, ids, others]);
}

const PEOPLE = new Set(["person", "created_by", "last_edited_by"]);

/** Whether a property filters by people. */
export const filtersByPeople = (property: Pick<DbProperty, "type">) => PEOPLE.has(property.type);

/** The database a relation filter's pages are rows of. */
export function relationFilterTarget(property: DbProperty) {
  return property.config?.relationDatabaseId ?? property.databaseId;
}

const PERSON_PICTURE: Record<FilterPickPlace, number> = { row: 20, chip: 16, sheet: 24, sheetChip: 24 };

/**
 * A person filter's people: "나", then everyone with their picture — a
 * pill's editor lists the reader too (`withReader`), a phone's sheet not.
 * `others` are the chosen the list doesn't hold, a guest no row on the screen
 * names or someone gone, asked for and named as everywhere, never by their ID.
 */
export function useFilterPeople(snapshot: DatabaseFilterSnapshot, value: unknown, withReader = true, wanted = true) {
  const revision = usePeopleDirectoryRevision(wanted);
  const { currentUserId, organizationProfiles, workspaceMembers } = snapshot;
  const picks = useMemo(() => !wanted ? NONE : filterPeople({ currentUserId, organizationProfiles, workspaceMembers }, withReader)
    .map(({ id, label }) => personPick(id, label)),
  // eslint-disable-next-line react-hooks/exhaustive-deps -- the directory's people are read again as it changes (`revision`)
  [currentUserId, organizationProfiles, revision, wanted, withReader, workspaceMembers]);
  const me = databaseViewLabels().me, chosen = wanted ? chosenFilterPicks(value).join("\n") : "";
  const others = useMemo(() => chosen.split("\n").filter((id) => id && id !== PICK_ME && !picks.some((pick) => pick.id === id)).map((id) => personPick(id, personLabel(id))),
  // eslint-disable-next-line react-hooks/exhaustive-deps -- named again as the directory changes (`revision`)
  [chosen, picks, revision]);
  return useMemo(() => ({ leads: [{ id: PICK_ME, label: me }] as readonly FilterPick[], picks, others }), [me, others, picks]);
}

const personPick = (id: string, label: string): FilterPick => ({ id, label, icon: (place) => <PersonAvatar userId={id} name={label} size={PERSON_PICTURE[place]} /> });

/**
 * A relation filter's pages with their icons, in the relation picker's order
 * (useRelationRowsInOrder) and named as they are named everywhere now
 * (lib/pageNames.ts), after a sprint relation's "현재", "다음" and "마지막",
 * then "this page" where the relation's pages are of its database
 * (FilterThisPage: a layout tab's "이 페이지", a template by its name marked
 * "이 템플릿"); elsewhere the pages alone, "이 페이지" kept only where a filter
 * already holds it. A
 * related database the filter's screen holds no rows of — another page's,
 * whose pages a button or an automation edits — is read from the server
 * (lib/dataSourcePages.ts). `others` are the chosen pages the list doesn't
 * offer — in the trash, archived, out of the reader's sight — for their
 * chips; `empty`, once it is known there is none to offer.
 */
export function useFilterPages(property: DbProperty, snapshot: DatabaseFilterSnapshot, value: unknown, wanted = true) {
  const names = usePageNames(), thisPage = useFilterThisPage(), target = relationFilterTarget(property);
  const session = useProductPagesSelect(relationSession), here = snapshot.rowsByDatabase[target];
  const productWorkspaceId = useProductPagesSelect(relationWorkspace), workspaceId = snapshot.workspaceId ?? productWorkspaceId;
  const read = useDataSourcePages(session, workspaceId, wanted && !here ? target : undefined);
  const rows = useRelationRowsInOrder(here ?? read?.pages, workspaceId, wanted);
  const picks = useMemo(() => !wanted ? NONE : rows.map((page) => pagePick(page, names)), [names, rows, wanted]);
  const sprints = wanted && relativeSprintIds(target, "current") !== undefined;
  const own = wanted && thisPage?.dataSourceId === target ? thisPage : null;
  const held = wanted && chosenFilterPicks(value).includes(THIS_PAGE);
  const leads = useMemo((): readonly FilterPick[] => !sprints && !own && !held ? NONE
    : [...(sprints ? RELATIVE_SPRINTS.map(sprintPick) : NONE), ...(own || held ? [thisPagePick(own)] : NONE)], [held, own, sprints]);
  const named = useFilterPagesNamed([{ property: wanted ? property : undefined, value }], snapshot);
  const chosen = wanted ? chosenPageIds(value) : NO_IDS, ids = chosen.join("\n");
  const others = useMemo(() => {
    const listed = new Set(ids ? picks.map((pick) => pick.id) : NO_IDS);
    return chosen.filter((id) => !listed.has(id)).map((id) => namedPagePick(id, named(id), names));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the chosen by their IDs: a new list of them at each draw
  }, [ids, named, names, picks]);
  const empty = wanted && Boolean(here ?? read) && !leads.length && !picks.length;
  return useMemo(() => ({ leads, picks, others, empty }), [empty, leads, others, picks]);
}

/** The pages a relation filter names by ID, without "이 페이지" and a sprint's places. */
const chosenPageIds = (value: unknown) => chosenFilterPicks(value).filter((id) => id !== THIS_PAGE && !id.startsWith(SPRINT));

type FilterValue = { property: DbProperty | undefined; value: unknown };

/**
 * The pages relation filters name, each found by its ID: the screen's own,
 * else as the server names it to the reader (useRelationPagesNamedIn).
 */
export function useFilterPagesNamed(filters: readonly FilterValue[], snapshot: DatabaseFilterSnapshot): (id: string) => PageNamed {
  const { pagesById } = snapshot;
  const elsewhere = JSON.stringify(filters.flatMap(({ property, value }) => property?.type !== "relation" ? []
    : chosenPageIds(value).filter((id) => !pagesById[id]).map((id) => [id, relationFilterTarget(property)])));
  const { databaseOf, asked } = useMemo(() => {
    const databaseOf = new Map(JSON.parse(elsewhere) as [string, string][]), asked: Record<string, string[]> = {};
    for (const [id, database] of databaseOf) (asked[database] ??= []).push(id);
    return { databaseOf, asked };
  }, [elsewhere]);
  const named = useRelationPagesNamedIn(null, asked, snapshot.workspaceId);
  return useMemo(() => (id) => pagesById[id] ?? named(databaseOf.get(id), id), [databaseOf, named, pagesById]);
}

/** What the pages relation filters name are called, for their words in a line (filterValueText), which is said again as the people the others name are named. */
export function useFilterPageNames(filters: readonly FilterValue[], snapshot: DatabaseFilterSnapshot): (id: string) => string {
  const names = usePageNames(), named = useFilterPagesNamed(filters, snapshot);
  usePeopleDirectoryRevision(filters.some(({ property }) => property && filtersByPeople(property)));
  return (id) => pageNamedTitle(named(id), names);
}

/** Every rule in a group and the groups under it, with the property its value is read as: what a line of its rules names (useFilterPageNames). */
export function groupFilterValues(group: FilterGroup | null | undefined, properties: DbProperty[]): FilterValue[] {
  if (!group) return [];
  return [...group.filters.map((filter) => {
    const property = properties.find(({ id }) => id === filter.propertyId);
    return { property: property && filterPropertyForComparison(property, properties), value: filter.value };
  }), ...(group.groups ?? []).flatMap((child) => groupFilterValues(child, properties))];
}

/** A page a filter names as its chip draws it, one out of sight by its own mark and words. */
function namedPagePick(id: string, page: PageNamed, names: ReturnType<typeof usePageNames>): FilterPick {
  if (typeof page === "object") return pagePick(page, names);
  const label = pageNamedTitle(page, names);
  return page !== "unseen" ? { id, label } : {
    id, label, page: true, unseen: true,
    // Beside a page's icon in the same place: the box that icon stands in (pagePick).
    icon: (place) => <UnseenPageIcon box={place === "chip" ? 16 : place === "row" ? 20 : 22} />,
  };
}

function pagePick(page: Page, names: ReturnType<typeof usePageNames>): FilterPick {
  return {
    id: page.id, label: names.title(page), page: true,
    // In its chip a page's icon is as tall as the chip's line, in a 16px box; a phone's is 22px.
    icon: (place) => <PageIconGlyph page={pageIconSource(page)} emojiBox={place === "chip" ? 16 : 20}
      size={place === "chip" ? FILTER_PAGE_CHIP_ICON : place === "row" ? 20 : 22} />,
  };
}

const sprintPick = (place: RelativeSprint): FilterPick => ({ id: SPRINT + place, label: i18next.t(`databaseView:relativeSprints.${place}`) });

function thisPagePick(own: FilterThisPage | null): FilterPick {
  return {
    id: THIS_PAGE, label: own?.name || databaseViewLabels().layoutTabThisPage, page: Boolean(own?.chipIcon),
    note: own?.template ? i18next.t("databaseView:filterThisTemplate") : undefined,
    icon: own?.icon ? (place) => place === "chip" ? own.chipIcon : place === "row" ? own.icon : atSheetSize(own.icon) : undefined,
  };
}

/**
 * The people or pages a filter has chosen, in the order chosen, named and
 * drawn as its list does; its pages are found by their IDs, the list of them
 * all left unmade until it opens.
 */
export function useChosenFilterPicks(property: DbProperty, snapshot: DatabaseFilterSnapshot, value: unknown): readonly FilterPick[] {
  const byPeople = filtersByPeople(property), chosen = byPeople || property.type === "relation" ? chosenFilterPicks(value) : [];
  const { leads, picks, others } = useFilterPeople(snapshot, value, true, byPeople && chosen.length > 0);
  const people = useChosenPicks(useMemo(() => [...leads, ...picks], [leads, picks]), byPeople ? chosen : [], others);
  const names = usePageNames(), thisPage = useFilterThisPage();
  const named = useFilterPagesNamed([{ property: byPeople ? undefined : property, value }], snapshot);
  if (byPeople) return people;
  return chosen.map((id) => {
    if (id === THIS_PAGE) return thisPagePick(thisPage?.dataSourceId === relationFilterTarget(property) ? thisPage : null);
    if (id.startsWith(SPRINT)) return sprintPick(id.slice(SPRINT.length) as RelativeSprint);
    return namedPagePick(id, named(id), names);
  });
}

/** A page's icon a computer's list draws, at the phone's 22px. */
function atSheetSize(icon: ReactNode) {
  return isValidElement<{ size?: number }>(icon) && icon.type === PageIconGlyph ? cloneElement(icon, { size: 22 }) : icon;
}

type PeopleOf = Pick<DatabaseFilterSnapshot, "currentUserId" | "organizationProfiles" | "workspaceMembers">;

/** The people a person filter offers after "나": everyone else; its pill editor lists the reader too. */
function filterPeople({ currentUserId: reader, organizationProfiles, workspaceMembers }: PeopleOf, withReader: boolean) {
  const currentUserId = reader || "local-user";
  const people = new Map<string, string>();
  const add = (id: string | null | undefined, label?: string | null, email?: string | null) => {
    const userId = id?.trim();
    if (!userId || people.has(userId)) return;
    people.set(userId, withPersonDistinction(userId, label?.trim() || email?.trim() || personLabel(userId, currentUserId)));
  };
  const currentMember = workspaceMembers.find((member) => member.userId === currentUserId);
  const currentProfile = organizationProfiles.find((profile) => profile.userId === currentUserId);
  add(
    currentUserId,
    // The reader by their name alone, with no "(나)" after it.
    currentMember?.displayName ?? currentProfile?.displayName ?? personName(currentUserId),
    currentMember?.email ?? currentProfile?.email,
  );
  for (const member of workspaceMembers) add(member.userId, member.displayName, member.email);
  for (const profile of organizationProfiles) add(profile.userId, profile.displayName, profile.email);
  // Everyone the workspace's people directory knows, as its person property's picker offers them.
  for (const person of directoryPeople()) add(person.userId, person.displayName);
  if (!withReader) people.delete(currentUserId);
  return [...people].map(([id, label]) => ({ id, label: String(label) }));
}
