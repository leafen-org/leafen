import type { SharedEntry as Entry } from "@/bringInWire.generated";
import { formatFileSize } from "@/components/database/files";
import { ShieldCheckIcon } from "@/icons/leafen";
import { activeDateLocale } from "@/lib/i18n";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useHoldsWords } from "./BringInPartRow";
import { SaidLine } from "./SaidLine";
import { SharedKinds } from "./SharedCard";
import { useSharedPicture } from "./sharedList";
import styles from "./SharedList.module.css";

function Picture({ entry, n }: { entry: Entry; n: number }) {
  const shown = useSharedPicture(entry, n);
  return shown ? <img src={shown} alt="" data-shared-picture={n} /> : null;
}

const SERVICES = new Set(["pages", "messenger", "drive", "office", "platform"]);

/** A reviewed thing by itself: its pictures, what it is and has in it, whose it is, and what it asks of this Leafen. All of it is the list's word, none the file's. */
export function SharedEntry({ entry }: { entry: Entry }) {
  const { t } = useTranslation("sharedList");
  const words = useTranslation("bringIn").t;
  const holds = useHoldsWords()(entry.holds);
  const needs = listed([
    ...new Set(entry.needs.map(({ service, app, plugin }) => (service ? SERVICES.has(service) ? t(`services.${service}`) : service : (app ?? plugin)?.name ?? "")).filter(Boolean)),
    ...(entry.why?.code === "needs_leafen" && entry.needsLeafen ? [t("facts.leafen", { version: entry.needsLeafen })] : []),
  ]);
  const updated = new Date(`${entry.updated}T00:00:00`);
  const facts: [string, ReactNode][] = [
    ["holds", holds], ["needs", needs], ["maker", <span key="maker" {...ownWords()}>{entry.maker}</span>], ["version", entry.version],
    ["updated", Number.isNaN(updated.getTime()) ? entry.updated : new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "medium" }).format(updated)],
    ["license", entry.license], ["size", formatFileSize(entry.bytes)],
  ];
  return (
    <div className={styles.entry} data-shared-open={entry.id}>
      {entry.pictures.length ? (
        <div className={styles.pictures} role="group" aria-label={t("pictures")}>{entry.pictures.map((picture, at) => <Picture key={picture} entry={entry} n={at + 1} />)}</div>
      ) : null}
      <h3 {...ownWords()}>{entry.title}</h3>
      <p className={styles.reviewed}><ShieldCheckIcon size="small" aria-hidden="true" />{words("reviewed.mark")}</p>
      <p className={styles.entryWords} {...ownWords()}>{entry.words}</p>
      <SharedKinds entry={entry} />
      {!entry.fits && entry.why ? <p className={styles.why} data-shared-why={entry.why.code}><SaidLine said={entry.why} /></p> : null}
      <dl className={styles.facts}>{facts.filter(([, value]) => value).map(([name, value]) => <div key={name}><dt>{t(`facts.${name}`)}</dt><dd>{value}</dd></div>)}</dl>
      <p className={styles.note}>{words("reviewed.about")}{" "}
        <a href={`https://github.com/${entry.repo}`} target="_blank" rel="noopener noreferrer">{t("repository")}</a></p>
    </div>
  );
}
