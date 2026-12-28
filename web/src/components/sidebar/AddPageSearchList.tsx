import { forwardRef, useEffect, useImperativeHandle, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ArrowUpRightIcon, DotsHorizontal, FileBlank, ReturnKeyIcon, TableIcon, TemplatesIcon } from "@/icons/leafen";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { databaseStarterLabel as label, databaseStarterTemplates, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import { addWindowSourcePlace } from "@/lib/pagePath";
import { pagesByIdOf } from "@/lib/pageIndex";
import { keysMovedHighlight, pointerTakenRow, pointerTakes } from "@/lib/pointerHover";
import { useProductPages } from "@/components/product/productPagesContext";
import type { DatabaseStarterSourceLoader } from "@/components/database/DatabaseStarterGallery";
import { StarterTemplateIcon } from "@/components/database/DatabaseStarterPreview";
import { DataSourceMark } from "@/components/database/DataSourceMark";
import { dataSourceDisplayTitle } from "@/components/editor/databaseTitles";
import { offeredFor, type FoundFor } from "../../../../shared-web/src/foundFor";
import { PlaceLine } from "../PlaceLine";
import styles from "./AddPageWindow.module.css";

export type AddPageKind = "page" | "database";

/** The arrows and Enter of the window's field, which the list answers. */
export type AddPageSearchListKeys = { move(step: 1 | -1): void; choose(): void };

/** A row; `data` names what it makes, as the cards do (data-starter-source, data-starter-template). */
type Row = { key: string; act(): void; icon: ReactNode; name: string; line?: ReactNode; data?: Record<string, string> };

/**
 * The sources a search finds: the last answer
 * kept until the next one comes, so the rows don't flash away as one types,
 * but for those the words typed since no longer name: Enter makes the first row.
 * Null while none is left of them and the next hasn't come.
 */
function useFoundSources(query: string, load?: DatabaseStarterSourceLoader): DatabaseContainerSource[] | null {
  const [found, setFound] = useState<FoundFor<DatabaseContainerSource> | null>(null);
  useEffect(() => {
    if (!load) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      load(query, undefined, controller.signal).then((result) => {
        if (controller.signal.aborted) return;
        setFound({ words: query, all: [...new Map(result.items.map((source) => [source.id + ":" + source.dataSourceId, source])).values()] });
      }, () => {
        // Not read, it finds what the answer before it still says.
        if (!controller.signal.aborted) setFound((last) => ({ words: query, all: offeredFor(last, query, said) ?? [] }));
      });
    }, 120);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [query, load]);
  return load ? offeredFor(found, query, said) : [];
}

const said = (source: DatabaseContainerSource) => [dataSourceDisplayTitle(source, source.sourceTitles?.length ?? 1)];

/**
 * What the add window shows once something is typed in its field, in place of
 * its cards: "↗ 상위 검색 결과" — the
 * existing sources the search finds, each its mark and name over its place —
 * then "템플릿" — the templates the words name, each its icon and name over its
 * line — then "··· 추가 옵션" — a new page or database named what was typed
 * (the page window's a page first, the database windows' a database alone); a
 * group with nothing in it is left out. The first row is picked; the arrows
 * take the pick through all of them, round past the ends, and Enter makes the
 * picked one. Pressed on the first row before the sources of these words are
 * known, Enter waits for them, so that a database of a name there is isn't
 * made for being quick; a new page is made at once, as what comes after its
 * name is typed on into it. There is no "마켓플레이스에서 더 보기": Leafen has no
 * template marketplace.
 */
export const AddPageSearchList = forwardRef<AddPageSearchListKeys, {
  query: string; kinds: readonly AddPageKind[]; busy: boolean; loadSources?: DatabaseStarterSourceLoader;
  onKind(kind: AddPageKind): void; onSource(source: DatabaseContainerSource): void; onTemplate(template: DatabaseStarterTemplate): void;
}>(function AddPageSearchList({ query, kinds, busy, loadSources, onKind, onSource, onTemplate }, ref) {
  const { t } = useTranslation("sidebar");
  const listRef = useRef<HTMLDivElement>(null);
  const pagesById = pagesByIdOf(useProductPages()?.pages ?? []);
  const found = useFoundSources(query, loadSources), sources = found ?? [];
  const needle = query.toLocaleLowerCase();
  const templates = databaseStarterTemplates.filter((template) => label(template.name).toLocaleLowerCase().includes(needle));
  const groups: { key: string; head: ReactNode; rows: Row[] }[] = [];
  if (sources.length) groups.push({ key: "sources", head: <><ArrowUpRightIcon size="small" aria-hidden="true" />{t("addWindow.topResults")}</>,
    rows: sources.map((source) => {
      const place = addWindowSourcePlace(source, pagesById, "row");
      return { key: "source:" + source.id + ":" + source.dataSourceId, act: () => onSource(source),
        icon: <DataSourceMark source={source} size="page" />, name: dataSourceDisplayTitle(source, source.sourceTitles?.length ?? 1),
        line: place.length ? <PlaceLine place={place} /> : undefined, data: { "data-starter-source": source.dataSourceId } };
    }) });
  if (templates.length) groups.push({ key: "templates", head: <><TemplatesIcon size="small" aria-hidden="true" />{t("addWindow.templates")}</>,
    rows: templates.map((template) => ({ key: "template:" + template.key, act: () => onTemplate(template),
      icon: <StarterTemplateIcon icon={template.icon} size={18} box={21.6} />, name: label(template.name),
      line: label(template.description), data: { "data-starter-template": template.key } })) });
  groups.push({ key: "options", head: <><DotsHorizontal size="small" aria-hidden="true" />{t("addWindow.moreOptions")}</>,
    rows: kinds.map((kind) => ({ key: kind, act: () => onKind(kind),
      icon: kind === "page" ? <FileBlank size="regular" aria-hidden="true" /> : <TableIcon size="regular" aria-hidden="true" />,
      name: t(kind === "page" ? "addWindow.newPage" : "addWindow.newDatabase", { title: query }) })) });
  const rows = groups.flatMap((group) => group.rows);
  // The row picked, by its key: it stays that one as the sources come in over it. Null the first.
  const [picked, setPicked] = useState<string | null>(null), [entered, setEntered] = useState(false);
  useEffect(() => { setPicked(null); setEntered(false); }, [query]);
  const pickedRow = Math.max(0, rows.findIndex((row) => row.key === picked));
  useEffect(() => {
    if (!entered || !found) return;
    setEntered(false);
    if (!busy) rows[pickedRow]?.act();
  });
  useImperativeHandle(ref, () => ({
    move(step) {
      // Round past the ends, the pointer taking the pick back only as it
      // moves into another row (`pointerHover`).
      keysMovedHighlight(listRef.current);
      setEntered(false);
      setPicked(rows[(pickedRow + step + rows.length) % rows.length].key);
    },
    choose() {
      if (!found && picked === null && rows[0].key !== "page") setEntered(true);
      else if (!busy) rows[pickedRow]?.act();
    },
  }), [rows, picked, pickedRow, found, busy]);
  return (
    <div ref={listRef} className={styles.options} role="menu" aria-label={t("addWindow.search")}
      {...pointerTakes((event) => { const key = pointerTakenRow(event); if (key !== null) setPicked(key); })}>
      {groups.map((group) => <div key={group.key} role="group" className={styles.optionsGroup}>
        <div className={styles.optionsHead}>{group.head}</div>
        {group.rows.map((row) => {
          const isPicked = !entered && rows[pickedRow] === row;
          return <button key={row.key} type="button" role="menuitem" className={styles.option} data-picked={isPicked ? "true" : undefined}
            data-key={row.key} data-add-page-option={row.key} data-two-lines={row.line ? "" : undefined} {...row.data} disabled={busy} onClick={row.act}>
            <span className={styles.optionIcon}>{row.icon}</span>
            <span className={styles.optionText}><span className={styles.optionLabel}>{row.name}</span>
              {row.line ? <span className={styles.optionLine}>{row.line}</span> : null}</span>
            {isPicked ? <ReturnKeyIcon size="regular" className={styles.optionEnter} aria-hidden="true" /> : null}
          </button>;
        })}
      </div>)}
    </div>
  );
});
