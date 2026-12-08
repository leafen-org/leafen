import type { ReactNode } from "react";
import type { GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import { databaseStarterLabel as label, databaseStarterProperties, type DatabaseStarterAuthor, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import { formatDateForProperty, formatTimestampForProperty } from "./dateUtils";
import { formatNumberForProperty } from "./numberFormat";
import { databaseStarterPreviewModel } from "./databaseStarterPreviewModel";
import { tableColumnSettings } from "./tablePropertyMenuModel";
import { projectVisibleProperties, tableColumnWidth } from "./tableViewModel";
import { compareTableGroups, tableGrouper } from "./tableGrouping";
import { chipStyle } from "./colors";
import { PropertyIcon } from "./PropertyIcon";
import { propertyDescription } from "./propertyDescription";
import { InfoIcon } from "../icons";
import sheet from "./databaseSheet";
import { statusGroupTitle } from "./StatusGroupLabel";
import titleStyles from "./CardRowTitle.module.css";
import { CardTitleIcon } from "./CardTitleIcon";
import styles from "./DatabaseStarterGallery.module.css";
import { EmojiGlyph, PageIconGlyph } from "@/components/page/PageIcon";
import { displayDate } from "@/lib/displayDate";
import { AvatarIconGlyph } from "@/components/people/PersonAvatar";
import type { AvatarIconName } from "@/avatarIcons.generated";

type Option = { id: string; name: string; color?: string; colorFromGroup?: boolean };
function options(property: GraphProperty): Option[] {
  return Array.isArray(property.config.options) ? property.config.options as Option[] : [];
}
/** A table sketch's sample rows, which its three rows show from its card's place on (firstSample). */
const SKETCH_SAMPLES = 3;
/**
 * A sketch's sample people's faces, one for each sample row: three of the
 * pictures a person may take instead of a photo (AccountAvatarPicker), as
 * Notion's sketch draws three different sample faces, the first sample's the
 * first (seen 2026-12-08 in Chrome at 1440, dark, two tabs).
 */
const SKETCH_FACES: readonly AvatarIconName[] = ["cat", "dog", "rabbit"];
/**
 * A board sketch's cards under its columns, as Notion's (seen 2026-12-08 in
 * Chrome at 1440, dark, dpr 2, the projects card and its suggestion's tip,
 * two tabs, the same at either place): two under the first column — a bar
 * of 60%, then one of 80% in a card 30 tall — two under the second — bars
 * of 100% and 60%, then one of 60% — and one of 60% under the third, at
 * every card's place alike. A board of more columns (Leafen's own CRM, of
 * which Notion has no template) takes them again from the fourth on.
 */
const BOARD_SKETCH_CARDS: readonly (readonly { bars: readonly number[]; tall?: true }[])[] = [
  [{ bars: [60] }, { bars: [80], tall: true }],
  [{ bars: [100, 60] }, { bars: [60] }],
  [{ bars: [60] }],
];
/**
 * An option's pill. The customizer's preview draws the made view's own (the
 * table's chip, a status's round with its dot), as Notion's preview is its
 * view (seen 2026-11-28 in Chrome at 1440, two tabs): its table cells and its
 * board's group heads alike. A thumbnail draws it small in the chip's
 * colours, a status's with its dot, as Notion's sketch in a suggestion's tip
 * (seen the same day).
 */
function OptionPill({ option, status, small, format }: { option: Option; status: boolean; small: boolean; format: (text: string) => string }) {
  if (small) return <span className={styles.tag} style={chipStyle(option.color)} data-status={status || undefined}>
    {status ? <i className={styles.statusDot} aria-hidden="true" /> : null}{format(option.name)}</span>;
  return <span className={sheet.chip} style={chipStyle(option.color)} data-status-chip={status ? "" : undefined}>
    <span className={sheet.chipText}>{format(option.name)}</span></span>;
}
function value(property: GraphProperty, format: (text: string) => string, small: boolean, row?: GraphRow, sample = 0,
  model?: ReturnType<typeof databaseStarterPreviewModel>, author?: DatabaseStarterAuthor, related?: ReadonlyMap<string, string>) {
  const raw = row?.values[property.id]?.value;
  // A relation names the example rows it relates to, of its template's other source.
  if (row && property.type === "relation") {
    const names = (Array.isArray(raw) ? raw : []).flatMap(id => related?.get(String(id)) ?? []);
    return names.length ? names.map(format).join(", ") : null;
  }
  if (row && (property.type === "select" || property.type === "status")) {
    const option = options(property).find(o => o.id === raw);
    return option ? <OptionPill option={option} status={property.type === "status"} small={small} format={format} /> : null;
  }
  if (row && property.type === "multi_select") {
    const ids = Array.isArray(raw) ? raw : [];
    if (!options(property).some(o => ids.includes(o.id))) return null;
    return <span className={styles.pills}>{options(property).filter(o => ids.includes(o.id)).map(o => <OptionPill key={o.id} option={o} status={false} small={small} format={format} />)}</span>;
  }
  if (row && property.type === "formula") return model?.formula(property, row);
  if (row && property.type === "button") return <span className={styles.tag}>{format(String((property.config.button as {label?: string})?.label ?? property.name))}</span>;
  if (row && property.type.endsWith("_by")) return <span><span className={styles.avatar} />{author?.name}</span>;
  if (row && (property.type === "created_time" || property.type === "last_edited_time")) return formatTimestampForProperty(property.type === "created_time" ? row.createdAt : row.updatedAt, property);
  if (!row) return sketchValue(property, format, small, sample);
  // A number in its property's format, as the made view shows it ("₩8,000").
  if (property.type === "number" && typeof raw === "number") return formatNumberForProperty(raw, property);
  if (typeof raw === "string" || typeof raw === "number") return format(String(raw));
  if (property.type === "date") return formatDateForProperty(raw, property);
  return null;
}

/**
 * A sketch's cell, which reads no row, as Notion's (seen 2026-12-08 in
 * Chrome at 1440, dark, dpr 2, the add window's cards and a suggestion's
 * tip, two tabs): its sample row's option of a select, status or
 * multi-select — the sample's place in the property's options, so a
 * source's sketch shows its options, never its rows' values (a source whose
 * rows held 보통·작게·작게 drew 작게·보통·크게) — the sample's face (SKETCH_FACES)
 * before a bar for a person or who made a row, a bar for a date or a time,
 * and a bar for its title, as for any other kind. A bar's width is its sample row's
 * (DatabaseStarterGallery.module.css), a date's always its own.
 */
function sketchValue(property: GraphProperty, format: (text: string) => string, small: boolean, sample: number) {
  if (property.type === "select" || property.type === "status" || property.type === "multi_select") {
    const choices = options(property), option = choices[sample % (choices.length || 1)];
    return option ? <OptionPill option={option} status={property.type === "status"} small={small} format={format} /> : null;
  }
  if (property.type === "person" || property.type.endsWith("_by"))
    return <span className={styles.person}><span className={styles.avatar} data-face>
      <AvatarIconGlyph name={SKETCH_FACES[sample % SKETCH_FACES.length]} size={12} /></span><span className={styles.skeleton} /></span>;
  return <span className={styles.skeleton} data-date={property.type === "date" || property.type.endsWith("_time") || undefined} />;
}

/** Metadata thumbnails never fetch rows. The customizer uses the exported examples. */
export function DatabaseStarterPreview({ title, icon, mark, properties, rows, view, thumbnail = false, heading = true, titled = false, localize = true, own = false,
  author, related, firstSample = 0 }: {
  title: string; icon?: string; properties: readonly GraphProperty[]; rows?: readonly GraphRow[]; view?: GraphView; thumbnail?: boolean; heading?: boolean;
  /**
   * A sketch's first sample row: its card's place in its list, as Notion's
   * (seen 2026-12-08, two tabs: the add window's sources and templates each
   * start their three sample rows one further along than the card before,
   * the fourth as the first; a suggestion's tip at the first).
   */
  firstSample?: number;
  /** The template's example rows' titles by their IDs, which its relations name. */
  related?: ReadonlyMap<string, string>;
  /** A sketch with its title line over it: its template's icon (or `mark`) and name, as the add window's card's and a suggestion's tip's. */
  titled?: boolean;
  /** The title line's mark in place of a template's icon: an existing source's (SketchSourceMark). */
  mark?: ReactNode;
  localize?: boolean;
  /** A template of Leafen's own, whose words are its own first (databaseStarterLabel). */
  own?: boolean;
  author?: DatabaseStarterAuthor;
}) {
  const format = localize ? (text: string) => label(text, own) : (text: string) => text;
  const shown = thumbnail ? properties.slice(0, 3) : projectVisibleProperties({properties, ...tableColumnSettings(view?.config ?? {})});
  const model = databaseStarterPreviewModel(properties, rows ?? [], view, author?.id);
  const examples: (GraphRow | undefined)[] = rows ? model.rows : Array.from({ length: 3 }, () => undefined);
  const display = (p: GraphProperty, row?: GraphRow, i = 0) => value(p, format, thumbnail, row, i, model, author, related);
  const name = properties.find(p => p.type === "title");
  const titleNode = thumbnail ? titled ? <div className={styles.sketchTitle}>{mark ?? <StarterTemplateIcon icon={icon} size={12} box={14.4} />}<span>{title}</span></div> : null
    : heading ? <strong><StarterTemplateIcon icon={icon} size={20} /> {title}</strong> : null;
  if (!thumbnail && view?.type === "list") {
    const status = properties.find(p => p.id === view.config.statusCheckboxPropertyId);
    return <div className={styles.preview}>{titleNode}{examples.map((row, i) => <div className={styles.listRow} key={row?.id ?? i}>
      {status ? <span className={styles.completion} aria-hidden="true">
      {row?.values[status.id]?.value === options(status).at(-1)?.id ? "✓" :
        row?.values[status.id]?.value === options(status)[1]?.id ? "−" : ""}
      </span> :
        null}
      {name ? display(name, row, i) : null}
    </div>)}</div>;
  }
  if (!thumbnail && view?.type === "timeline") {
    const start = properties.find(p => p.id === view.config.timelineBy), end = properties.find(p => p.id === view.config.timelineEndBy);
    const date = (p: GraphProperty | undefined, row?: GraphRow) => { const v = p && row?.values[p.id]?.value; return v && typeof v === "object" && "start" in v ? Date.parse(String(v.start)) : NaN; };
    const dates = examples.flatMap(row => [date(start, row), date(end, row)]).filter(Number.isFinite);
    const first = dates.length ? Math.min(...dates) : 0, last = dates.length ? Math.max(...dates) : 1, span = Math.max(last-first, 86400000);
    const group = properties.find(p => p.id === view.config.groupBy);
    const groups = group ? options(group).map(option => ({option, rows: examples.filter(row => row?.values[group.id]?.value === option.id)})) : [{option: undefined, rows: examples}];
    return <div className={styles.preview}>{titleNode}<div className={styles.timelineHeader}>{displayDate(dates.length ? first : Date.now())}<span>{dates.length ? displayDate(last) : ""}</span></div>
      {groups.map(({option, rows: groupedRows}) => <div key={option?.id ?? "all"}>{option ? <span className={styles.tag} data-color={option.color}>{format(option.name)}</span> : null}
      {groupedRows.map((row, i) => <div className={styles.timelineRow} key={row?.id ?? i}><span>{name ? display(name, row, i) : null}</span><div>
        {Number.isFinite(date(start,row)) ? <i style={{left: ((date(start,row)-first)/span*80)+"%",width:Math.max(5,Number.isFinite(date(end,row)) ? (date(end,row)-date(start,row))/span*80 : 5)+"%"}} /> : null}
      </div></div>)}</div>)}</div>;
  }
  if (view?.type === "board" && !thumbnail) {
    // The customizer's board is drawn as the made board, as Notion's preview
    // is its board (seen 2026-11-28 in Chrome at 1440, dark, dpr 2, two tabs):
    // its columns, heads and cards in the board's own parts, each card its
    // title with its page's icon over the view's shown properties that hold
    // a value, the grouping one left out as the board leaves it.
    const group = properties.find(p => p.id === view.config.groupBy);
    const cardProps = shown.filter(p => p.type !== "title" && p.id !== group?.id);
    return <div className={styles.preview} data-board>
      {titleNode}
      <div className={sheet.board} data-column-colors="true">{(group ? options(group) : [{ id: "", name: "" } as Option]).map(option => <section key={option.id}
        className={sheet.boardCol} data-group-color={option.colorFromGroup ? "default" : option.color}>
        <header className={sheet.boardColHead}><span className={sheet.boardGroupBtn}>{group?.type === "status"
          ? statusGroupTitle({ statusOption: true, color: option.color }, format(option.name))
          : <OptionPill option={option} status={false} small={false} format={format} />}</span></header>
        <div className={sheet.boardCards}>{examples.filter(row => !group || row?.values[group.id]?.value === option.id).map((row, i) => <div key={row?.id ?? i} className={sheet.boardCardSlot}>
          <article className={sheet.card} data-size="medium" data-starter-card>
            <span className={`${sheet.cardTitle} ${titleStyles.title}`} data-row-title="">{row ? <CardTitleIcon show size={18} className={sheet.cardTitleIcon}
              row={{ icon: row.icon ?? "", iconType: row.iconType, workspaceId: "", kind: "page", hasContent: false } as Parameters<typeof CardTitleIcon>[0]["row"]} /> : null}
              <span data-search-text>{name ? display(name, row, i) : null}</span></span>
            <div className={sheet.cardMeta}>{cardProps.map(p => <div key={p.id} className={sheet.cardLine}>{display(p, row, i)}</div>)}</div>
          </article></div>)}</div>
      </section>)}</div>
    </div>;
  }
  if (view?.type === "board") {
    const group = properties.find(p => p.id === view.config.groupBy);
    return <div className={styles.preview} data-board data-thumbnail>
      {titleNode}
      {/* A sketch's column: its group's pill (a status's with its dot) on a line of the place's words, over its cards (BOARD_SKETCH_CARDS). */}
      <div className={styles.board}>{(group ? options(group) : [{ id: "", name: "" }]).map((option, column) => <div key={option.id} data-color={option.color}>
        <div className={styles.boardHead}><OptionPill option={option} status={group?.type === "status"} small format={format} /></div>
        <div className={styles.boardCards}>{BOARD_SKETCH_CARDS[column % BOARD_SKETCH_CARDS.length].map((card, index) =>
          <div key={index} className={styles.boardCard} data-tall={card.tall}>
            {card.bars.map((bar, line) => <span key={line} className={styles.skeleton} style={{ inlineSize: `${bar}%` }} />)}</div>)}</div>
      </div>)}</div>
    </div>;
  }
  const groupProperty = !thumbnail && view?.type === "table" ? properties.find(p => p.id === view.config.groupBy) : undefined;
  const grouper = groupProperty ? tableGrouper({ ...groupProperty, name: format(groupProperty.name) }, { config: view?.config ?? {} }) : undefined;
  const groups = new Map<string, { descriptor: ReturnType<NonNullable<typeof grouper>>; rows: typeof examples }>();
  if (grouper && groupProperty) for (const row of examples) {
    const descriptor = grouper(row?.values[groupProperty.id]?.value);
    const group = groups.get(descriptor.key) ?? { descriptor, rows: [] };
    group.rows.push(row); groups.set(descriptor.key, group);
  }
  // A thumbnail's table is a sketch, its cells flowing in three columns
  // (DatabaseStarterGallery.module.css); the customizer's is drawn as the made
  // table (sheetTable): each column its view's width, each head its
  // property's mark, name and a described one's "i", the title in 500.
  const widths = shown.map(p => tableColumnWidth(view?.config ?? {}, p.id, p.type));
  const table = (entries: typeof examples) => thumbnail
    ? <table><thead><tr>{shown.map(p => <th key={p.id}><span>{format(p.name)}</span></th>)}</tr></thead>
      <tbody>{entries.map((row, i) => { const sample = (i + firstSample) % SKETCH_SAMPLES; return <tr key={row?.id ?? i} data-sample={sample}>
        {shown.map(p => <td key={p.id}>{display(p, row, sample)}</td>)}</tr>; })}</tbody></table>
    : <table className={styles.sheetTable} style={{ width: widths.reduce((sum, width) => sum + width, 0) }}>
      <colgroup>{shown.map((p, i) => <col key={p.id} style={{ width: widths[i] }} />)}</colgroup>
      <thead><tr>{shown.map(p => <th key={p.id}><span className={styles.sheetHead}>
        <span className={sheet.headGlyph}><span className={sheet.headGlyphIcon}><PropertyIcon property={p} size="regular" /></span></span>
        <span className={sheet.headName}>{format(p.name)}</span>
        {propertyDescription(p) ? <span className={sheet.headInfo}><InfoIcon size="tiny" /></span> : null}</span></th>)}</tr></thead>
      <tbody>{entries.map((row, i) => <tr key={row?.id ?? i}>{shown.map(p => <td key={p.id} data-title={p.type === "title" || undefined}>{display(p, row, i)}</td>)}</tr>)}</tbody></table>;
  return <div className={styles.preview} data-thumbnail={thumbnail || undefined}>
    {titleNode}
    <div className={styles.previewScroll}>
      {grouper ? [...groups.values()].sort((a, b) => compareTableGroups(a.descriptor, b.descriptor)).map(group => <div key={group.descriptor.key} data-starter-preview-group={group.descriptor.key}>
        <span className={styles.tag} data-color={group.descriptor.color}>{format(group.descriptor.label)}</span>{table(group.rows)}
      </div>) : table(examples)}
    </div>
  </div>;
}

/**
 * A template's sketch: its title line over its first view with no rows over
 * the properties its card names, the add window's card's and a suggestion's
 * tip (useStarterTip) alike.
 */
export function StarterSketch({ template, firstSample }: { template: DatabaseStarterTemplate; firstSample?: number }) {
  const properties = template.previewPropertyIds
    ? template.previewPropertyIds.flatMap(id => template.properties.find(p => p.id === id) ?? [])
    : databaseStarterProperties(template, template.features.filter(f => f.defaultOn).map(f => f.key));
  return <DatabaseStarterPreview title={label(template.name)} icon={template.icon} view={template.views[0]} properties={properties} thumbnail titled
    own={template.own} firstSample={firstSample} />;
}

/**
 * A template's icon before its name, as Notion's record icon is drawn there:
 * the icon fills `box`, its record icon's box, held in the place's `size`
 * with the box centred on it — a built-in icon drawn the box's size, an
 * emoji as a page's emoji icon (EmojiGlyph) — so the name stands where it
 * does whichever the icon. Notion's boxes there are the place's size and a
 * fifth more (seen 2026-12-08 in Chrome at 1440, dark, dpr 1 and 2, two
 * tabs): its template window's heading a 28px place holding 33.6, the
 * checkmark's ring 25.2 across; a sketch's title line a 12px place holding
 * 14.4. Notion's own templates have no emoji icon; the rule is its record
 * icon's.
 */
export function StarterTemplateIcon({ icon, size, box = size }: { icon?: string; size: number; box?: number }) {
  if (!icon) return null;
  return <span className={styles.templateIcon} style={{ inlineSize: size, blockSize: size }}>
    {/^[a-z0-9-]+:[a-z]+$/.test(icon) ? <PageIconGlyph page={{ icon, iconType: "icon" }} size={box} /> : <EmojiGlyph emoji={icon} box={box} />}
  </span>;
}
