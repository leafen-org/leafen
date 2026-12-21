// How a list is ordered, as the original's: the heads of its name and its
// date, each turning the order around or taking it, and the button at the
// end of the head with every way there is.
import { useRef, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { PageMenu, type MenuItem } from "../Menu";
import { useListCommands } from "../shell/keys";
import { SortArrow } from "./SortArrow";
import { sortKeys, type Sort, type SortKey, type Source } from "./listing";

const keyName: Record<SortKey, MessageKey> = {
  name: "sort.name", modifiedTime: "sort.modified", modifiedByMeTime: "sort.modifiedByMe", viewedByMeTime: "sort.opened",
  sharedWithMeTime: "column.sharedDate", trashedTime: "column.trashed", relevance: "sort.relevance",
};

/** The sort a press on a key's head makes. */
export const sortedBy = (sort: Sort, key: SortKey): Sort => ({ ...sort, key, descending: sort.key === key ? !sort.descending : key !== "name" });

/** `named`: the button says what the list goes by, as over tiles; else it is the icon at the end of the head, with its word beside it where the list is wide. */
export function SortButton({ source, sort, onSort, named = false }: { source: Source; sort: Sort; onSort: (sort: Sort) => void; named?: boolean }) {
  const [menu, setMenu] = useState<{ x?: number; end: number; y: number } | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const open = () => {
    const box = button.current?.getBoundingClientRect();
    if (box) setMenu({ x: named ? box.left : undefined, end: box.right, y: box.bottom + 4 });
  };
  useListCommands((command) => command === "sort" && open());
  const keys = sortKeys(source);
  if (!keys.length) return null;
  const dates = sort.key !== "name";
  const items: MenuItem[] = [
    { label: t("sort.by"), heading: true },
    ...keys.map((key) => ({ label: t(keyName[key]), checked: sort.key === key, onSelect: () => onSort({ ...sort, key, descending: sort.key === key ? sort.descending : key !== "name" }) })),
  ];
  if (source.kind !== "search") {
    items.push(
      "separator",
      { label: t("sort.direction"), heading: true },
      { label: t(dates ? "sort.descendingDate" : "sort.ascending"), checked: sort.descending === dates, onSelect: () => onSort({ ...sort, descending: dates }) },
      { label: t(dates ? "sort.ascendingDate" : "sort.descending"), checked: sort.descending !== dates, onSelect: () => onSort({ ...sort, descending: !dates }) },
    );
  }
  // The trash's menu has no choice of where folders go, as the original's.
  if (source.kind !== "search" && source.kind !== "trash") {
    items.push(
      "separator",
      { label: t("sort.folders"), heading: true },
      { label: t("sort.foldersOnTop"), checked: sort.foldersFirst, onSelect: () => onSort({ ...sort, foldersFirst: true }) },
      { label: t("sort.foldersMixed"), checked: !sort.foldersFirst, onSelect: () => onSort({ ...sort, foldersFirst: false }) },
    );
  }
  return (
    <>
      {named ? (
        <button ref={button} className="sort-now" aria-haspopup="menu" aria-label={`${t("sort.options")}: ${t(keyName[sort.key])}`} data-tip={t("sort.options")} onClick={open}>
          {t(keyName[sort.key])}
          {sort.key !== "relevance" && <SortArrow descending={sort.descending} />}
        </button>
      ) : (
        <button ref={button} className="icon-button small sort-button" aria-label={t("sort.options")} aria-haspopup="menu" onClick={open}>
          <Icon name="sortLines" size={18} />
          <span className="sort-word" aria-hidden>{t("sort.button")}</span>
        </button>
      )}
      {menu && <PageMenu items={items} x={menu.x} end={menu.end} y={menu.y} onClose={() => setMenu(null)} className="sort-menu" label={t("sort.options")} />}
    </>
  );
}

/** What the tiles go by, over them, which opens every order too. */
export function SortRow({ source, sort, onSort }: { source: Source; sort: Sort; onSort: (sort: Sort) => void }) {
  if (!sortKeys(source).length) return null;
  return (
    <div className="sort-row">
      <SortButton source={source} sort={sort} onSort={onSort} named />
    </div>
  );
}
