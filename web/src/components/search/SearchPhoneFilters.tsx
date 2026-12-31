import { useState } from "react";
import { useTranslation } from "react-i18next";
import { FilterIcon, SortIcon, TitlePropertyIcon, UserIcon } from "@/icons/leafen";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow, PhoneSheetSwitch, usePhoneSheetHead } from "@/components/shell/PhoneSheet";
import { PhoneSheetSearch } from "@/components/shell/PhoneSheetSearch";
import { PhoneSheetTick } from "@/components/database/TablePropertyPhoneSheet";
import { PeopleSearchFailed } from "@/components/people/PeopleSearchFailed";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SelfMark } from "@/components/people/SelfMark";
import type { Session, Workspace } from "../../types";
import { SEARCH_SORTS, type SearchFilters } from "./searchFilterModel";
import { useSearchPeople } from "./useSearchPeople";
import styles from "./SearchPhoneApp.module.css";

/**
 * A phone search's filter mark at the end of its field, after the words' ⓧ:
 * pressed, it opens the filters' sheet (SearchPhoneFilterSheet), the
 * keyboard going down as the field gives up its focus.
 */
export function SearchPhoneFilterButton({ onOpen }: { onOpen(): void }) {
  const { t } = useTranslation(["searchDialog"]);
  return (
    <button type="button" className={styles.filter} aria-label={t("searchDialog:filters.show")} data-search-phone-filters onClick={onOpen}>
      <FilterIcon size="regular" aria-hidden="true" />
    </button>
  );
}

/**
 * A phone search's filters, in a sheet over the search: "필터" at its head,
 * then "정렬 ›", "제목만" with its switch and "생성자 ›". "정렬" turns the
 * sheet to its orders, "정렬 기준" at its head with "‹", the chosen one
 * ticked; "생성자" to the people, searched as they are typed, each one
 * chosen ticked. A choice changes the results under the sheet at once.
 */
export function SearchPhoneFilterSheet({ session, workspace, filters, onChange, onClose }: {
  session: Session;
  workspace: Workspace;
  filters: SearchFilters;
  onChange(next: SearchFilters): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["searchDialog"]);
  const [screen, setScreen] = useState<"sort" | "createdBy" | null>(null);
  return (
    <PhoneSheet size="fit" title={t("searchDialog:filters.sheet")} onClose={onClose} data={{ "data-search-phone-filter-sheet": "" }}>
      {screen === "sort" ? <SortScreen filters={filters} onChange={onChange} onBack={() => setScreen(null)} />
        : screen === "createdBy" ? <PeopleScreen session={session} workspace={workspace} filters={filters} onChange={onChange} onBack={() => setScreen(null)} />
        : (
          <PhoneSheetGroup>
            <PhoneSheetRow icon={<SortIcon size="regular" />} label={t("searchDialog:filters.sort")} onPress={() => setScreen("sort")}
              data={{ "data-search-phone-filter": "sort" }} />
            <PhoneSheetRow icon={<TitlePropertyIcon size="regular" />} label={t("searchDialog:filters.titleOnly")} more={false}
              value={<PhoneSheetSwitch on={filters.titleOnly} />} onPress={() => onChange({ ...filters, titleOnly: !filters.titleOnly })}
              data={{ "data-search-phone-filter": "titleOnly", "data-on": filters.titleOnly ? "true" : undefined }} />
            <PhoneSheetRow icon={<UserIcon size="regular" />} label={t("searchDialog:filters.createdBy")} onPress={() => setScreen("createdBy")}
              data={{ "data-search-phone-filter": "createdBy", "data-active": filters.createdBy.length ? "true" : undefined }} />
          </PhoneSheetGroup>
        )}
    </PhoneSheet>
  );
}

function SortScreen({ filters, onChange, onBack }: { filters: SearchFilters; onChange(next: SearchFilters): void; onBack(): void }) {
  const { t } = useTranslation(["searchDialog"]);
  usePhoneSheetHead({ title: t("searchDialog:filters.sortBy"), onBack });
  return (
    <PhoneSheetGroup>
      {SEARCH_SORTS.map((sort) => (
        <PhoneSheetRow key={sort} label={t(`searchDialog:sort.${sort}`)} more={false}
          value={sort === filters.sort ? <PhoneSheetTick /> : undefined} onPress={() => onChange({ ...filters, sort })}
          data={{ "data-search-phone-sort": sort, "data-chosen": sort === filters.sort ? "true" : undefined }} />
      ))}
    </PhoneSheetGroup>
  );
}

function PeopleScreen({ session, workspace, filters, onChange, onBack }: {
  session: Session; workspace: Workspace; filters: SearchFilters; onChange(next: SearchFilters): void; onBack(): void;
}) {
  const { t } = useTranslation(["searchDialog"]);
  usePhoneSheetHead({ title: t("searchDialog:filters.createdBy"), onBack });
  const [query, setQuery] = useState("");
  const { people, search } = useSearchPeople(true, query, session, workspace);
  // The people chosen first, then the others found for what is typed.
  const shown = [...filters.createdBy, ...people.filter((person) => !filters.createdBy.some((chosen) => chosen.userId === person.userId))];
  return (<>
    <PhoneSheetSearch value={query} onValueChange={setQuery} placeholder={t("searchDialog:filters.searchPeople")}
      aria-label={t("searchDialog:filters.searchPeople")} />
    <PhoneSheetGroup>
      {shown.map((person) => {
        const chosen = filters.createdBy.some((one) => one.userId === person.userId);
        return (
          <PhoneSheetRow key={person.userId} icon={<PersonAvatar userId={person.userId} name={person.label} size={24} />}
            // The reader named, "(나)" after the name, as the search window's list has it.
            label={<>{person.label}{person.userId === session.user.id && person.label !== t("searchDialog:filters.me") ? <SelfMark /> : null}</>}
            more={false} value={chosen ? <PhoneSheetTick /> : undefined}
            onPress={() => {
              onChange({ ...filters, createdBy: chosen ? filters.createdBy.filter((one) => one.userId !== person.userId) : [...filters.createdBy, person] });
              // One chosen, the letters that found it go, and the list is whole again for the next.
              if (!chosen) setQuery("");
            }}
            data={{ "data-search-phone-person": person.userId, "data-chosen": chosen ? "true" : undefined }} />
        );
      })}
      <PeopleSearchFailed search={search} />
    </PhoneSheetGroup>
  </>);
}
