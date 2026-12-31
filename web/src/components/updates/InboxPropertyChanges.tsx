import type { NotificationPropertyChange } from "@/commentWire.generated";
import { pageUpdateRecordDiff, type PageUpdateRecordProperty } from "@/lib/pageUpdateRecord";
import { ownWords } from "@/lib/textDirection";
import { PropertyIcon } from "../database/PropertyIcon";
import { PropertyTypeIcon } from "../database/PropertyTypeIcon";
import { UpdatePropertyValue } from "./UpdatePropertyValue";
import styles from "./InboxPropertyChanges.module.css";

type RecordValues = Record<string, { type: string; value: unknown; spans?: unknown[] }>;

/** A title property's words, its value as a version keeps it. */
function titleWords(value: unknown) {
  return typeof value === "string" ? value.trim() : "";
}

/**
 * What a followed database row's change did, under its notice's sentence:
 * each property's icon and name, and under it its value as its cell shows it,
 * the words the change added to a text marked — the property updates of the
 * page's updates tab (pageUpdateRecordDiff), said once for the window the
 * notice stands for, from its first value to its last; a relation's pages
 * by the names the notice gives them. A title's change is its words under
 * its property's name.
 */
export function InboxPropertyChanges({ changes }: { changes: readonly NotificationPropertyChange[] }) {
  const properties: PageUpdateRecordProperty[] = [];
  const before: RecordValues = {}, after: RecordValues = {};
  const names: Record<string, string> = {}, again = new Set<string>();
  let title: NotificationPropertyChange | undefined;
  for (const change of changes) {
    Object.assign(names, change.relationTitles);
    if (change.again) again.add(change.property.id);
    if (change.property.type === "title") {
      title = change;
      continue;
    }
    properties.push(change.property);
    before[change.property.id] = { type: change.before.type, value: change.before.value, spans: change.before.spans };
    after[change.property.id] = { type: change.after.type, value: change.after.value, spans: change.after.spans };
  }
  const diff = pageUpdateRecordDiff({ title: titleWords(title?.before.value), values: before, relationRowTitles: names },
    { title: titleWords(title?.after.value), values: after, relationRowTitles: names }, properties);
  return (
    <span className={styles.changes} data-inbox-property-changes>
      {(diff.properties ?? []).map(({ property, before: was, after: now, words, spans, cleared, relation }) => (
        <span key={property.id} className={styles.change} data-inbox-property-change={property.id}>
          <span className={styles.name}>
            <PropertyIcon property={property} />
            <span {...ownWords()}>{property.name}</span>
          </span>
          <span className={styles.value} data-change={cleared ? "cleared" : undefined}>
            <UpdatePropertyValue property={property} value={cleared ? was : now} was={cleared ? undefined : was} words={words} spans={spans}
              relation={relation} again={again.has(property.id)} />
          </span>
        </span>
      ))}
      {title && diff.title ? (
        <span className={styles.change} data-inbox-property-change={title.property.id}>
          <span className={styles.name}>
            <PropertyTypeIcon type="title" />
            <span {...ownWords()}>{title.property.name}</span>
          </span>
          <span className={styles.value}>
            {diff.titleParts ? <>{diff.titleParts.before}
              {diff.titleParts.added ? <span data-added>{diff.titleParts.added}</span> : null}
              {diff.titleParts.after}</> : diff.title}
          </span>
        </span>
      ) : null}
    </span>
  );
}
