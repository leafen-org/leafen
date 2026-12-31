import { titleWithClosedMentions } from "@/lib/closedMentions";
import { useTranslation } from "react-i18next";
import { ChevronRight, DoubleChevronRight } from "@/icons/leafen";
import type { PageUpdateRelation } from "@/lib/pageUpdateRecord";
import type { RichTextParts } from "@/lib/richTextSummary";
import { ownWords } from "@/lib/textDirection";
import type { TextSpan } from "@/lib/types";
import { PersonValueLookArea } from "../database/PersonBadge";
import { RichTextLine } from "../database/RichTextCellText";
import { HistoryValue, PAGE_HISTORY_PEOPLE_TYPES, type PageHistoryProperty } from "../PageHistoryProperties";
import styles from "./UpdatePropertyValue.module.css";

/**
 * A database page's property value in an update, the one part the page's
 * updates tab and the workspace's updates draw it with: a text by its words, those the update added
 * marked; any other as its cell shows it — an option as its 18px chip in
 * 12px type, a number in its format — after the one it replaced and a
 * faint 14px "›", 6px either side; one that had none after "비어 있음 ›" in 12px type, a box that was unchecked none. Several
 * options sit 4px apart and several people 8px apart, each their 18px face and
 * 12px name as a card's, with nothing between them ("Alpha Beta"). A cleared
 * value is its old one, which the caller strikes. A relation's change names
 * its pages, each on a 21px line: those it gained — marked as added words
 * are where it held pages before — then those it lost, struck and faded; one
 * that names none its reader can open says "비어 있음" where it held one
 * they can open before, in the 12px faint words on an 18px line, and
 * nothing where it held none (pageUpdateRelation). A page's updates show a
 * first value alone (`firstAlone`), with nothing said of there having been none.
 * Changed more than once since the value it had (`again`), a "»" stands between
 * for the ones it had meanwhile.
 */
export function UpdatePropertyValue({ property, value, was, words, spans, relation, firstAlone = false, again = false }: {
  property: PageHistoryProperty;
  /** The value shown, as stored: the new one, or the old one where it was cleared. */
  value: unknown;
  /** The value it replaced, as stored, for a kind other than words: empty where it had none, left out where none shows. */
  was?: unknown;
  /** A text's words split around what the update added to them, and its spans so. */
  words?: RichTextParts<string>;
  spans?: RichTextParts<TextSpan[]>;
  /** A relation's change, its pages by name (pageUpdateRelation). */
  relation?: PageUpdateRelation;
  firstAlone?: boolean;
  again?: boolean;
}) {
  const { t } = useTranslation("updatesPanel");
  if (relation) return (
    <span className={styles.pages} data-update-relation>
      {relation.added.map(({ id, title }) => (
        <span key={id} className={styles.page} {...ownWords()}>{relation.marked ? <span data-added>{titleWithClosedMentions(title)}</span> : titleWithClosedMentions(title)}</span>
      ))}
      {relation.removed.map(({ id, title }) => (
        <span key={`removed:${id}`} className={styles.page} data-removed {...ownWords()}><span className={styles.removed}>{titleWithClosedMentions(title)}</span></span>
      ))}
      {relation.marked && !relation.added.length && !relation.removed.length
        ? <span className={styles.noPage} data-update-none>{t("rows.emptyLine")}</span> : null}
    </span>
  );
  if (words) return (
    <>
      <RichTextLine text={words.before} spans={spans?.before} />
      {words.added ? <span data-added><RichTextLine text={words.added} spans={spans?.added} /></span> : null}
      <RichTextLine text={words.after} spans={spans?.after} />
    </>
  );
  // A box unchecked held nothing to replace.
  const replaced = !(was === null || was === undefined || was === "" || was === false || (Array.isArray(was) && was.length === 0));
  // Given as empty (not left out, as a cleared value's is): it had none.
  const none = !firstAlone && !replaced && was !== undefined && was !== false && property.type !== "checkbox";
  const people = PAGE_HISTORY_PEOPLE_TYPES.has(property.type), Between = again ? DoubleChevronRight : ChevronRight;
  const part = (shown: unknown) => (
    <span className={styles.part} data-update-people={people ? "" : undefined}><HistoryValue property={property} value={shown} /></span>
  );
  return (
    <PersonValueLookArea look="card">
      <span className={styles.value}>
        {replaced ? <>{part(was)}<Between size="tiny" aria-hidden="true" /></>
          : none ? <><span className={styles.none} data-update-none>{t("rows.emptyLine")}</span>
            <Between size="tiny" aria-hidden="true" /></> : null}
        {part(value)}
      </span>
    </PersonValueLookArea>
  );
}
