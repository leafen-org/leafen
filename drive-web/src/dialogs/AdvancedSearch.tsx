// The advanced search, as the original's window under the search box: kind,
// owner, words, item name, place, date modified, approvals and who it is
// shared with, written into the search box's operators. Opened on a search,
// it shows what that search asks.
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Kind } from "../format";
import { usePlaceMenu, usePlaceName } from "../files/places";
import { kindIcon } from "../files/SearchChips";
import { dayFromToday, kindName, parseSearch, searchAddress, searchKinds, writeSearch, type Followup, type Search, type Sharer } from "../files/searchQuery";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { LabelSearch } from "../labels/LabelFilter";
import { useLabels } from "../labels/labelsApi";
import { go } from "../router";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { AdvancedPick, type Choice } from "./AdvancedPick";
import { Dialog } from "./Dialog";

const dates = ["", "today", "yesterday", "week", "month", "quarter", "custom"] as const;
/** Where a search looks, marked as the original's window marks them, 24 across: everywhere by the drive's own mark. */
const placeIcons = {
  all: <img className="advanced-mark" src={serviceIconUrl("drive", 24)} srcSet={serviceIconSrcSet("drive", 24)} alt="" width={24} height={24} />,
  folder: <Icon name="move" size={24} />,
};
/** The kinds in the window's order, the original's: pictures, PDFs and the office kinds first, folders and the plain kinds last. */
const windowKinds = ["image", "pdf", "word", "excel", "powerpoint", "hangul", "audio", "video", "archive", "shortcut", "folder", "markdown", "html"];
type DateChoice = (typeof dates)[number];

/** A choice of dates as the days it stands for: from the first on, before the second. */
const days: Record<Exclude<DateChoice, "custom">, () => Pick<Search, "after" | "before">> = {
  "": () => ({ after: undefined, before: undefined }),
  today: () => ({ after: dayFromToday(0), before: undefined }),
  yesterday: () => ({ after: dayFromToday(-1), before: dayFromToday(0) }),
  week: () => ({ after: dayFromToday(-6), before: undefined }),
  month: () => ({ after: dayFromToday(-29), before: undefined }),
  quarter: () => ({ after: dayFromToday(-89), before: undefined }),
};

function chosenDates(search: Search): DateChoice {
  for (const choice of dates) {
    if (choice === "custom") continue;
    const span = days[choice]();
    if (span.after === search.after && span.before === search.before) return choice;
  }
  return "custom";
}

export function AdvancedSearch({ initial, from }: { initial: string; from?: Search & { rest?: string[] } }) {
  // The labels line is there as they are read, and goes once they are read as none (labels/labelsApi.ts).
  const labels = useLabels();
  const { about, closeDialog, openDialog } = useDrive();
  const root = about.rootFolderId;
  const [search, setSearch] = useState<Search & { rest?: string[] }>(() => from ?? parseSearch(initial, root));
  const [date, setDate] = useState<DateChoice>(() => chosenDates(search));
  // One owner and one it is shared with are asked here; more than those, from the chips, stay as they are.
  const owner = search.people?.find(({ as }) => as === "owner");
  const shared = search.people?.find(({ as }) => as === "shared");
  const [person, setPerson] = useState(typeof owner?.who === "object");
  const change = (patch: Partial<Search>) => setSearch((now) => ({ ...now, ...patch }));
  const put = (was: Sharer | undefined, who: Sharer["who"] | undefined, as: Sharer["as"]) =>
    change({ notMine: as === "owner" ? undefined : search.notMine, people: [...(search.people ?? []).filter((one) => one !== was), ...(who ? [{ who, as }] : [])] });
  const place = usePlaceName(search.place);
  // A folder is picked in a dialog of its own, which takes this one's place: it comes back with the folder.
  const places = usePlaceMenu(search.place, (picked) => (typeof picked === "object" ? openDialog(<AdvancedSearch initial={initial} from={{ ...search, place: picked }} />) : change({ place: picked })));
  // The place picked is its menu's checked line; a folder picked, which no line names, shows by its name.
  const placeChoices = places.flatMap((item, index): Choice[] =>
    item === "separator" || "swatches" in item || !item.onSelect
      ? []
      : [{
          value: item.checked ? "picked" : String(index),
          label: item.label,
          icon: index === 0 ? placeIcons.all : typeof item.icon === "string" ? <Icon name={item.icon} size={24} /> : item.icon,
          onSelect: item.onSelect,
        }],
  );
  const placeValue = placeChoices.some(({ value }) => value === "picked") ? "picked" : "";
  // The head is tinted while the fields under it are scrolled, as the original's.
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    const body = form.current?.parentElement;
    const dialog = body?.parentElement;
    if (!body || !dialog) return;
    const tint = () => dialog.classList.toggle("scrolled", body.scrollTop > 0);
    body.addEventListener("scroll", tint, { passive: true });
    return () => body.removeEventListener("scroll", tint);
  }, []);
  const submit = () => {
    const text = writeSearch({ ...search, people: search.people?.filter(({ who }) => typeof who !== "object" || who.id.trim()) }, root);
    closeDialog();
    if (text) go(searchAddress(text));
  };
  const field = (label: MessageKey, control: ReactNode) => (
    <div className="advanced-row" role="group" aria-label={t(label)}>
      <span className="advanced-name">{t(label)}</span>
      {control}
    </div>
  );
  const select = (label: MessageKey, value: string, options: [string, string][] | Choice[], onChange: (value: string) => void) => (
    <AdvancedPick
      label={t(label)}
      value={value}
      choices={options.map((option) => (Array.isArray(option) ? { value: option[0], label: option[1] } : option))}
      onChange={onChange}
    />
  );
  const check = (label: MessageKey, on: boolean | undefined, set: (on: boolean | undefined) => void) => (
    <label className="choice">
      <input type="checkbox" checked={on === true} onChange={(event) => set(event.target.checked || undefined)} />
      {t(label)}
    </label>
  );
  // A kind typed that isn't offered stays, as itself.
  const offered: string[] = search.type && !(searchKinds as readonly string[]).includes(search.type) ? [...windowKinds, search.type] : windowKinds;
  const kinds: Choice[] = [
    { value: "", label: t("advanced.any") },
    // Each kind 22 across, as the original's, in its list and in the field.
    ...offered.map((kind): Choice => ({ value: kind, label: kindName(kind), icon: <KindIcon kind={kindIcon[kind] ?? (kind as Kind)} size={22} /> })),
  ];
  const owned = person ? "person" : owner?.who === "me" ? "me" : search.notMine ? "notMe" : "";
  return (
    <Dialog
      title={
        <span className="advanced-head">
          <span className="grow">{t("search.advanced")}</span>
          {/* The window opens on its close button, as the original's: what is typed goes nowhere until a field is picked. */}
          <button className="icon-button" aria-label={t("dialog.close")} onClick={closeDialog} autoFocus>
            <Icon name="close" size={24} />
          </button>
        </span>
      }
      wide="search"
      actions={
        <>
          {/* The original's way to its help, at the foot's start. */}
          <a className="text-button advanced-help" href={guideUrl("finding-your-files")} target="_blank" rel="noreferrer">
            {t("share.learnMore")}
          </a>
          <button className="text-button" onClick={() => (setSearch({ words: "" }), setDate(""), setPerson(false))}>
            {t("advanced.reset")}
          </button>
          <button className="text-button primary" onClick={submit}>
            {t("advanced.search")}
          </button>
        </>
      }
    >
      <form
        ref={form}
        className="advanced-grid"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        {field(
          "advanced.type",
          select("advanced.type", search.type ?? "", kinds, (value) => change({ type: value || undefined })),
        )}
        {field(
          "advanced.owner",
          <span className="advanced-owner">
            {select(
              "advanced.owner",
              owned,
              [["", t("advanced.anyone")], ["me", t("advanced.ownedByMe")], ["notMe", t("advanced.notMe")], ["person", t("advanced.specificPerson")]],
              (value) => {
                setPerson(value === "person");
                if (value === "notMe") change({ notMine: true, people: search.people?.filter((one) => one !== owner) });
                else put(owner, value === "me" ? "me" : value === "person" ? { id: "" } : undefined, "owner");
              },
            )}
            {person && (
              <input
                className="text-field"
                type="email"
                autoFocus
                aria-label={t("advanced.specificPerson")}
                placeholder={t("advanced.sharedToHint")}
                value={typeof owner?.who === "object" ? owner.who.id : ""}
                onChange={(event) => put(owner, { id: event.target.value }, "owner")}
              />
            )}
          </span>,
        )}
        {field("advanced.words", <input className="text-field" aria-label={t("advanced.words")} placeholder={t("advanced.wordsHint")} value={search.words} onChange={(event) => change({ words: event.target.value })} />)}
        {field("advanced.name", <input className="text-field" aria-label={t("advanced.name")} placeholder={t("advanced.nameHint")} value={search.title ?? ""} onChange={(event) => change({ title: event.target.value || undefined })} />)}
        {field(
          "advanced.location",
          <span className="advanced-place">
            <AdvancedPick label={t("advanced.location")} value={placeValue} shown={place} shownIcon={placeIcons.folder} choices={placeChoices} />
            <span className="advanced-checks">
              {check("advanced.inTrash", search.trashed, (trashed) => change({ trashed }))}
              {check("advanced.starred", search.starred, (starred) => change({ starred }))}
            </span>
          </span>,
        )}
        {field(
          "advanced.modified",
          <span className="advanced-owner">
            {select("advanced.modified", date, dates.map((choice): [string, string] => [choice, t(choice ? (`advanced.date.${choice}` as MessageKey) : "advanced.anyTime")]), (value) => {
              setDate(value as DateChoice);
              if (value !== "custom") change(days[value as Exclude<DateChoice, "custom">]());
            })}
            {date === "custom" && (
              <>
                <input className="text-field advanced-day" type="date" aria-label={t("advanced.after")} value={search.after ?? ""} onChange={(event) => change({ after: event.target.value || undefined })} />
                <input className="text-field advanced-day" type="date" aria-label={t("advanced.before")} value={search.before ?? ""} onChange={(event) => change({ before: event.target.value || undefined })} />
              </>
            )}
          </span>,
        )}
        {(labels === null || labels.length > 0) && field("labels.title", <LabelSearch asked={search.labels ?? []} onChange={(labels) => change({ labels: labels.length ? labels : undefined })} />)}
        {field(
          "advanced.approvals",
          <span className="advanced-checks">
            {check("advanced.awaiting", search.awaiting, (awaiting) => change({ awaiting }))}
            {check("advanced.requested", search.requested, (requested) => change({ requested }))}
          </span>,
        )}
        {field(
          "advanced.sharedTo",
          <input
            className="text-field"
            type="text"
            aria-label={t("advanced.sharedTo")}
            placeholder={t("advanced.sharedToHint")}
            value={typeof shared?.who === "object" ? shared.who.id : (shared?.who ?? "")}
            onChange={({ target: { value } }) => put(shared, value === "me" ? value : value ? { id: value } : undefined, "shared")}
          />,
        )}
        {field(
          "advanced.tasks",
          select(
            "advanced.tasks",
            search.followup ?? "",
            [["", "–"], ["any", t("advanced.any")], ["suggestions", t("advanced.followup.suggestions")], ["actionitems", t("advanced.assigned")]],
            (value) => change({ followup: (value || undefined) as Followup | undefined }),
          ),
        )}
        <button type="submit" hidden />
      </form>
    </Dialog>
  );
}
