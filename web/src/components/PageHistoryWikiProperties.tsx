import type { CSSProperties } from "react";
import { useTranslation } from "react-i18next";
import type { PageHistorySnapshotResponse } from "@/pageHistoryWire.generated";
import sheet from "./database/databaseSheet";
import { PropertyIcon } from "./database/PropertyIcon";
import { PinnedStrip } from "./database/RowPagePinnedProperties";
import { WikiMore } from "./database/RowPageWikiProperties";
import { WIKI_BAR_ROOMY, wikiBarProperties, wikiBarWidth } from "./database/wikiBar";
import barStyles from "./database/RowPageWikiProperties.module.css";
import { PageHistoryCellValue } from "./PageHistoryCellValue";
import changeMarks from "./PageHistoryChangeMarks.module.css";
import { PageHistoryProperties, pageHistoryShowsNothing, pageHistoryValueEmpty, usePageHistoryFormulaText, type HistoryVersion,
  type PageHistoryProperty } from "./PageHistoryProperties";
import styles from "./PageHistoryWikiProperties.module.css";
import type { PageHistoryWikiBar } from "./usePageHistoryProperties";
import { ownWords } from "@/lib/textDirection";

type HistoryValues = NonNullable<PageHistorySnapshotResponse["values"]>;

// A box and a relation's pages stand in the cell's own box, which the pinned
// values' rules set in the bar as the page's (.rowPinnedValue .cellCheck,
// .relationChips); the others in the box a page's typed value stands in.
const CELL_BOXED: ReadonlySet<string> = new Set(["checkbox", "relation"]);

/**
 * A wiki page version's properties as its page shows them, as Notion's
 * version preview draws them (seen 2026-11-18 at 1416, the same places and
 * sizes as the page's): the wiki's bar — the properties its pages show by
 * the version's values (measured 2026-11-30: one empty then stays under
 * "⋯", a formula or rollup showing nothing and a box unticked as the page
 * reads them), side by side, each its icon and name over its value in the
 * version, an empty one "비어 있음" — drawn as the page's
 * (RowPageWikiProperties), its value under the pinned values' rules, and
 * "⋯" opening its other properties, each name beside its value then, without
 * "속성 추가". A value the version changed is marked as a change, there and
 * under "⋯" alike (PageHistoryChangeMarks.module.css).
 */
export function PageHistoryWikiProperties({ wiki, properties, values, pageId, title, changed, changeColor }: {
  wiki: PageHistoryWikiBar;
  properties: readonly PageHistoryProperty[];
  values: HistoryValues;
  pageId: string;
  title: string;
  changed?: ReadonlySet<string>;
  changeColor?: string;
}) {
  const { t } = useTranslation("rowProperties");
  const version: HistoryVersion = { id: pageId, title, values, properties };
  const formulaText = usePageHistoryFormulaText();
  const { bar, more } = pageHistoryWikiBar(wiki, version, formulaText);
  const others = new Set(more.map(({ id }) => id));
  const line = <>
    {bar.map((property) => {
      const width = wikiBarWidth(property.type, bar.length);
      return (
        <div key={property.id} className={barStyles.property} data-row-wiki-property={property.id}
          data-width={width === "line" ? "line" : undefined} style={width === "line" ? undefined : { maxWidth: width }}>
          <div className={barStyles.label}>
            <PropertyIcon property={property} size="small" />
            <span {...ownWords()}>{property.name}</span>
          </div>
          <div className={`${barStyles.value} ${sheet.rowPinnedValue} ${changeMarks.value}`} data-history-changed={changed?.has(property.id) ? "true" : undefined}
            style={changed?.has(property.id) && changeColor ? { "--history-change-color": changeColor } as CSSProperties : undefined}>
            {pageHistoryValueEmpty(property, values[property.id]?.value)
              ? <span className={styles.empty}>{t("empty")}</span>
              : CELL_BOXED.has(property.type) ? <PageHistoryCellValue property={property} cell={values[property.id]} version={version} pinned />
              : <span className={styles.text} data-row-property-typed-value data-type={property.type}>
                <PageHistoryCellValue property={property} cell={values[property.id]} version={version} pinned />
              </span>}
          </div>
        </div>
      );
    })}
    {others.size > 0 ? (
      <WikiMore label={t("wikiMore")} count={others.size}>
        <PageHistoryProperties only={others} properties={[...more, ...properties.filter(({ id }) => !others.has(id))]} values={values}
          pageId={pageId} title={title} changed={changed} changeColor={changeColor} />
      </WikiMore>
    ) : null}
  </>;
  return (
    <div className={`${barStyles.bar} ${styles.bar}`} data-page-history-wiki-properties>
      {bar.length > WIKI_BAR_ROOMY ? <PinnedStrip labels preview={false} wiki={barStyles.strip}>{line}</PinnedStrip> : line}
    </div>
  );
}

/** A wiki page version's bar and "⋯", by what the version's values show (wikiBarProperties, pageHistoryShowsNothing). */
function pageHistoryWikiBar(wiki: PageHistoryWikiBar, version: HistoryVersion,
  formulaText: (property: PageHistoryProperty, version: HistoryVersion) => string) {
  return wikiBarProperties(version.properties, wiki.hidden,
    (property) => pageHistoryShowsNothing(property, version.values[property.id]?.value, () => formulaText(property, version)));
}

/**
 * The values under a wiki page's "⋯" the version changed, one change on the
 * title however many, as Notion's preview steps through them (measured
 * 2026-11-30 at 1440, dark, in two tabs at different times: a version that
 * changed one value or two under "⋯" reads "1 / 1" with the title outlined;
 * one that changed them with the title "1 / 1" too, the title's own change;
 * one that changed them with a bar value "1 / 2", the title first; the "⋯"
 * stays unmarked). Over the title's box, outlined as the title's change
 * while the stepper is on it; the pointer on the title names no author, as
 * Notion's (seen once).
 */
export function PageHistoryWikiOtherChanges({ wiki, properties, values, pageId = "", title = "", changed }: {
  wiki?: PageHistoryWikiBar;
  properties?: readonly PageHistoryProperty[];
  values?: HistoryValues;
  pageId?: string;
  title?: string;
  changed?: ReadonlySet<string>;
}) {
  const formulaText = usePageHistoryFormulaText();
  if (!wiki || !properties || !values || !changed?.size) return null;
  const others = new Set(pageHistoryWikiBar(wiki, { id: pageId, title, values, properties }, formulaText).more.map(({ id }) => id));
  if (![...changed].some((id) => others.has(id))) return null;
  return <span className={changeMarks.otherValues} aria-hidden="true" data-history-changed="true" data-history-other-values />;
}
