import type { SharedEntry } from "@/bringInWire.generated";
import { ownWords } from "@/lib/textDirection";
import { useTranslation } from "react-i18next";
import { KINDS, NEW_KIND } from "./BringInPartRow";
import { SaidLine } from "./SaidLine";
import { useSharedPicture } from "./sharedList";
import styles from "./SharedList.module.css";

/** The kinds an entry has things of, as small tags. */
export function SharedKinds({ entry }: { entry: SharedEntry }) {
  const { t } = useTranslation("bringIn");
  const names = [...new Set(entry.kinds.map((kind) => (KINDS[kind] ?? NEW_KIND).name))];
  return <span className={styles.kinds}>{names.map((name) => <span key={name}>{t(`kinds.${name}`)}</span>)}</span>;
}

/** One reviewed thing among the others: imported right from here, or looked at first. */
export function SharedCard({ entry, onOpen, onBring }: { entry: SharedEntry; onOpen(): void; onBring(): void }) {
  const { t } = useTranslation("sharedList");
  const picture = useSharedPicture(entry, 1);
  return (
    <li className={styles.card} data-shared-entry={entry.id} data-fits={entry.fits}>
      <button type="button" className={styles.look} aria-label={t("details", { title: entry.title })} onClick={onOpen} data-shared-look="">
        {picture ? <img src={picture} alt="" /> : null}
        <strong className={styles.title} {...ownWords()}>{entry.title}</strong>
        <span className={styles.words} {...ownWords()}>{entry.words}</span>
      </button>
      <SharedKinds entry={entry} />
      <div className={styles.cardFoot}>
        <small {...ownWords()}>{entry.maker}</small>
        {entry.fits ? <button type="button" className={styles.bring} onClick={onBring} data-shared-bring="">{t("bring")}</button> : null}
      </div>
      {!entry.fits && entry.why ? <p className={styles.why} data-shared-why={entry.why.code}><SaidLine said={entry.why} /></p> : null}
    </li>
  );
}
