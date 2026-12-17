import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { usePeopleSearch, type PeopleSearch } from "@/components/people/PeopleSearchFailed";
import { withPersonDistinction } from "@/lib/peopleDirectory";
import type { Session, Workspace } from "../../types";
import type { SearchPerson } from "./searchFilterModel";

/** How many people a "생성자" list shows for what is typed. */
const PEOPLE_SHOWN = 8;

/**
 * The people a search's "생성자" offers while its list is open (`on`): those
 * of the workspace's organization whose names hold `query`, read as it is
 * typed, the reader first as "나" while nothing is typed. A guest doesn't
 * look through the organization's people and is offered themself alone.
 * The search window's filter (SearchFilterBar) and a phone's (SearchPhoneFilters).
 * `search` says whether they could be searched (PeopleSearchFailed).
 */
export function useSearchPeople(on: boolean, query: string, session: Session, workspace: Workspace): { people: SearchPerson[]; search: PeopleSearch } {
  const { t } = useTranslation(["searchDialog"]);
  const [people, setPeople] = useState<SearchPerson[]>([]);
  const search = usePeopleSearch(query.trim());
  useEffect(() => {
    if (!on) return;
    const me: SearchPerson = { userId: session.user.id, label: t("searchDialog:filters.me") };
    if (!workspace.organizationId || workspace.guest) {
      setPeople([me]);
      return;
    }
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      // People only, not the accounts apps act as.
      api.searchOrganizationPeople(session, {
        organizationId: workspace.organizationId!, query: query.trim(), limit: PEOPLE_SHOWN, peopleOnly: true, workspaceId: workspace.id,
      }, { signal: controller.signal }).then((result) => {
        const found = result.people.flatMap((person) => person.userId
          ? [{ userId: person.userId, label: withPersonDistinction(person.userId, person.displayName || person.email || person.userId) }] : []);
        // The reader first.
        const mine = found.filter((person) => person.userId === me.userId);
        const others = found.filter((person) => person.userId !== me.userId);
        setPeople(mine.length || query.trim() ? [...mine, ...others] : [me, ...others]);
        search.settled(false);
      }, () => { if (!controller.signal.aborted) { setPeople([me]); search.settled(true); } });
    }, 150);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [on, query, search.settled, search.turn, session, t, workspace.guest, workspace.id, workspace.organizationId]);
  return { people, search };
}
