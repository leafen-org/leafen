// What a search asks, as chips, over what it found, over every list and under
// the search box: its kind, its people, when its items changed; over what a
// search found also where it looks, names alone, tasks — and each other
// condition the window set, which goes when it is let go.
import { useRef } from "react";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import type { Kind } from "../format";
import { LabelFilter } from "../labels/LabelFilter";
import type { MenuItem } from "../Menu";
import { kindsInParts, parted } from "../menuOrder";
import { useListCommands } from "../shell/keys";
import { ChipRow } from "./ChipRow";
import { FilterChip, ModifiedChip } from "./FilterChips";
import { PeopleChip } from "./PeopleChip";
import { useChipPlaces } from "./places";
import { asksMore, kindName, searchKinds, titleWords, wordsOf, type Search } from "./searchQuery";

type ChipsProps = { search: Search; onChange: (patch: Partial<Search>) => void; people?: boolean; /** The shared drives what was found is in. */ drives?: string[] };

export const kindIcon: Partial<Record<string, Kind>> = { markdown: "text", html: "text" };

/** The three chips every list has. */
export function ListChips({ search, onChange, people = true }: ChipsProps) {
  return (
    <>
      <FilterChip
        label={t("chip.type")}
        chosen={search.type && kindName(search.type)}
        items={parted(kindsInParts(searchKinds).map((part) => part.map((kind) => ({
          label: kindName(kind), icon: <KindIcon kind={kindIcon[kind] ?? (kind as Kind)} size={18} />,
          checked: search.type === kind, onSelect: () => onChange({ type: search.type === kind ? undefined : kind }),
        }))))}
        onClear={() => onChange({ type: undefined })}
      />
      {people && <PeopleChip picked={search.people ?? []} notMine={search.notMine} onPick={(picked, notMine) => onChange({ people: picked.length ? picked : undefined, notMine: notMine || undefined })} />}
      <ModifiedChip picked={{ after: search.after, before: search.before }} onPick={({ after, before }) => onChange({ after, before })} />
    </>
  );
}

/** What a search has beside them. */
function MoreChips({ search, onChange, drives = [] }: ChipsProps) {
  // Where it looks, the starred and the trashed among them, in one chip.
  const places = useChipPlaces(search, drives, onChange);
  // Names alone: with words beside those, it isn't the title only.
  const inTitle = Boolean(search.title) && !search.words.trim();
  return (
    <>
      <FilterChip label={t("advanced.location")} chosen={places.chosen} items={places.items} onClear={() => onChange({ place: undefined, starred: undefined, trashed: undefined })} />
      <button
        type="button"
        className={`chip plain${inTitle ? " on" : ""}`}
        aria-pressed={inTitle}
        disabled={!inTitle && !search.words.trim()}
        onClick={() => onChange(inTitle ? { title: undefined, words: wordsOf(search).words } : { title: titleWords(wordsOf(search).words), words: "" })}
      >
        {inTitle && <Icon name="check" size={16} />} {t("chip.titleOnly")}
      </button>
      <LabelFilter
        key={JSON.stringify(search.labels ?? [])}
        asked={(search.labels ?? []).filter((ask) => ask.chip)}
        onChange={(picked) => {
          // What the advanced search asked stays, the chip's own beside it.
          const labels = [...(search.labels ?? []).filter((ask) => !ask.chip), ...picked.map((ask) => ({ ...ask, chip: true }))];
          onChange({ labels: labels.length ? labels : undefined });
        }}
      />
      <TasksChip search={search} onChange={onChange} />
    </>
  );
}

/** What waits for the person, the To do chip: approvals, follow-ups and ownership, under their heads, one at a time. */
function TasksChip({ search, onChange }: Pick<ChipsProps, "search" | "onChange">) {
  const none: Partial<Search> = { awaiting: undefined, requested: undefined, followup: undefined, pending: undefined };
  const rows: { label: string; on: boolean; set: Partial<Search> }[] = [
    { label: t("chip.tasks.awaiting"), on: Boolean(search.awaiting), set: { awaiting: true } },
    { label: t("advanced.requested"), on: Boolean(search.requested), set: { requested: true } },
    { label: t("chip.tasks.suggestions"), on: search.followup === "suggestions", set: { followup: "suggestions" } },
    { label: t("chip.tasks.assigned"), on: search.followup === "actionitems" || search.followup === "assignedcomments", set: { followup: "assignedcomments" } },
    { label: t("chip.tasks.pending"), on: Boolean(search.pending), set: { pending: true } },
  ];
  const item = ({ label, on, set }: (typeof rows)[number]): MenuItem => ({ label, checked: on, onSelect: () => onChange({ ...none, ...(on ? {} : set) }) });
  // Any follow-up, which the advanced search asks, no line says: it stays in the search box as it is written.
  const chosen = rows.find(({ on }) => on)?.label;
  return (
    <FilterChip
      label={t("chip.tasks")}
      chosen={chosen}
      items={[
        { label: t("chip.tasks.approvals"), heading: true }, item(rows[0]), item(rows[1]),
        { label: t("advanced.tasks"), heading: true }, item(rows[2]), item(rows[3]),
        { label: t("chip.tasks.ownership"), heading: true }, item(rows[4]),
      ]}
      onClear={() => onChange(none)}
    />
  );
}

/** The bar over a list; `found`: over what a search found. */
export function ChipBar({ search, onChange, people = true, found = false, drives }: {
  search: Search; onChange: (search: Search) => void; people?: boolean; found?: boolean; /** The shared drives what was found is in. */ drives?: string[];
}) {
  const bar = useRef<HTMLDivElement>(null);
  // ⇧⌘F opens the filter bar: the keyboard goes to its first chip.
  useListCommands((command) => command === "filters" && bar.current?.querySelector<HTMLElement>(".chip button, button.chip")?.focus());
  const change = (patch: Partial<Search>) => onChange({ ...search, ...patch });
  return (
    <ChipRow
      bar={bar}
      after={asksMore(search) && (
        <button className="text-button chip-clear" onClick={() => onChange(wordsOf(search))}>
          {t("chip.clear")}
        </button>
      )}
    >
      <ListChips search={search} onChange={change} people={people} />
      {found && <MoreChips search={search} onChange={change} drives={drives} />}
    </ChipRow>
  );
}
