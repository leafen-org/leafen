import { forwardRef, useEffect, useImperativeHandle, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ArrowUpRightIcon, DotsHorizontal, FileBlank, ReturnKeyIcon, TableIcon, TemplatesIcon } from "@/icons/leafen";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { databaseStarterLabel as label, databaseStarterTemplates, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import { foundDatabaseSourcePlace } from "@/lib/pagePath";
import { pagesByIdOf } from "@/lib/pageIndex";
import { keysMovedHighlight, pointerTakenRow } from "@/lib/pointerHover";
import { useProductPages } from "@/components/product/productPagesContext";
import type { DatabaseStarterSourceLoader } from "@/components/database/DatabaseStarterGallery";
import { StarterTemplateIcon } from "@/components/database/DatabaseStarterPreview";
import { DataSourceMark } from "@/components/database/DataSourceMark";
import { dataSourceDisplayTitle } from "@/components/editor/databaseTitles";
import { PlaceLine } from "../PlaceLine";
import styles from "./AddPageWindow.module.css";

export type AddPageKind = "page" | "database";

/** The arrows and Enter of the window's field, which the list answers. */
export type AddPageSearchListKeys = { move(step: 1 | -1): void; choose(): void };

/** A row; `data` names what it makes, as the cards do (data-starter-source, data-starter-template). */
type Row = { key: string; act(): void; icon: ReactNode; name: string; line?: ReactNode; data?: Record<string, string> };

/**
 * The sources a search finds, as Notion's list shows them: the last answer
 * kept until the next one comes, so the rows don't flash away as one types.
 */
function useFoundSources(query: string, load?: DatabaseStarterSourceLoader) {
  const [found, setFound] = useState<readonly DatabaseContainerSource[]>([]);
  useEffect(() => {
    if (!load) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      load(query, undefined, controller.signal).then((result) => {
        if (controller.signal.aborted) return;
        setFound([...new Map(result.items.map((source) => [source.id + ":" + source.dataSourceId, source])).values()]);
      }, () => undefined);
    }, 120);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [query, load]);
  return load ? found : [];
}

/**
 * What the add window shows once something is typed in its field, in place of
 * its cards, as Notion's (seen 2026-12-08 in Chrome at 1440, dark, dpr 2, two
 * tabs, "작업", "트래커", "s232" and "프로젝트" typed): "↗ 상위 검색 결과" — the
 * existing sources the search finds, each its mark and name over its place —
 * then "템플릿" — the templates the words name, each its icon and name over its
 * line — then "··· 추가 옵션" — a new page or database named what was typed; a
 * group with nothing in it is left out. The first row is picked; the arrows
 * take the pick through all of them, round past the ends, and Enter makes the
 * picked one. Notion's "마켓플레이스에서 더 보기" is left out: Leafen has no
 * template marketplace.
 *
 * That is the database window's (`starters`). The page window lists "추가
 * 옵션" alone, its first row a new page, Enter making a page named what was
 * typed as Notion's does there (seen 2026-11-12), the starter gallery staying
 * under it.
 */
export const AddPageSearchList = forwardRef<AddPageSearchListKeys, {
  query: string; kinds: readonly AddPageKind[]; busy: boolean; starters: boolean; loadSources?: DatabaseStarterSourceLoader;
  onKind(kind: AddPageKind): void; onSource(source: DatabaseContainerSource): void; onTemplate(template: DatabaseStarterTemplate): void;
}>(function AddPageSearchList({ query, kinds, busy, starters, loadSources, onKind, onSource, onTemplate }, ref) {
  const { t } = useTranslation("sidebar");
  const listRef = useRef<HTMLDivElement>(null);
  const pagesById = pagesByIdOf(useProductPages()?.pages ?? []);
  const sources = useFoundSources(query, starters ? loadSources : undefined);
  const needle = query.toLocaleLowerCase();
  const templates = starters ? databaseStarterTemplates.filter((template) => label(template.name).toLocaleLowerCase().includes(needle)) : [];
  const groups: { key: string; head: ReactNode; rows: Row[] }[] = [];
  if (sources.length) groups.push({ key: "sources", head: <><ArrowUpRightIcon size="small" aria-hidden="true" />{t("addWindow.topResults")}</>,
    rows: sources.map((source) => {
      const place = foundDatabaseSourcePlace(source, pagesById);
      return { key: "source:" + source.id + ":" + source.dataSourceId, act: () => onSource(source),
        icon: <DataSourceMark source={source} size="page" />, name: dataSourceDisplayTitle(source.title, source.sourceTitles?.length ?? 1),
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
  const [picked, setPicked] = useState(0);
  useEffect(() => setPicked(0), [query]);
  const pickedRow = Math.min(picked, rows.length - 1);
  useImperativeHandle(ref, () => ({
    move(step) {
      // Round past the ends, the pointer taking the pick back only as it
      // moves into another row (`pointerHover`), as Notion's (seen 2026-11-14).
      keysMovedHighlight(listRef.current);
      setPicked((index) => (Math.min(index, rows.length - 1) + step + rows.length) % rows.length);
    },
    choose() { if (!busy) rows[pickedRow]?.act(); },
  }), [rows, pickedRow, busy]);
  return (
    <div ref={listRef} className={styles.options} role="menu" aria-label={t(starters ? "addWindow.search" : "addWindow.moreOptions")}
      onPointerMove={(event) => { const key = pointerTakenRow(event); if (key !== null) setPicked(rows.findIndex((row) => row.key === key)); }}>
      {groups.map((group) => <div key={group.key} role="group" className={styles.optionsGroup}>
        <div className={styles.optionsHead}>{group.head}</div>
        {group.rows.map((row) => {
          const isPicked = rows[pickedRow] === row;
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
