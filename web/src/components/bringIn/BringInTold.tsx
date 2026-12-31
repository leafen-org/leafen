import { fromTo } from "../../../../shared-web/src/fromTo";
import { listed, quoted } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { useTranslation } from "react-i18next";
import { bringInChanges, type BringInChange } from "./bringInChanges";
import { partTitle, unsaidOf, type BringInRead } from "./bringInModel";
import { COUNTED, useHoldsWords } from "./BringInPartRow";
import styles from "./BringIn.module.css";

/**
 * What its reader has to hear of what is shared before anything else: that it
 * changed since the window showed it, and how; that Leafen took a part of it
 * back, and why; and that it isn't what Leafen reviewed under the number it
 * goes by, with the way to that one. Whoever made either isn't said: anyone
 * can write a number.
 */
export function BringInTold({ bringIn, onReviewed }: { bringIn: BringInRead; onReviewed(listed: string): void }) {
  const { t } = useTranslation("bringIn");
  const { about, before, parts, reviewedInstead } = bringIn;
  const changes = before && about ? bringInChanges(before, { ...about, roles: bringIn.roles, parts: about.parts.map((part) => {
    const here = parts.find((each) => each.n === part.n);
    return here ? { ...part, title: partTitle(here) } : part;
  }) }) : null;
  const counted = (of: string, count: number) => {
    const [kind, name] = of.split(".") as ["counts" | "what", string];
    return kind === "what" ? t(`what.${name as "risky"}`, { count }) : t(`counts.${(COUNTED.has(name) ? name : "other") as "other"}`, { count });
  };
  const line = (change: BringInChange) => change.what === "count" ? fromTo(counted(change.of, change.before), counted(change.of, change.after))
    : t(`changed.${change.what}`, { name: quoted(change.name) });
  return (
    <>
      {changes ? (
        <div className={styles.toldFirst} role="alert" data-bring-in-changed={changes.length}>
          <strong>{t("changed.title")}</strong>
          {changes.length ? <ul>{changes.map((change, at) => <li key={at}>{line(change)}</li>)}</ul> : null}
          <p>{t("changed.again")}</p>
        </div>
      ) : null}
      <RevokedTold parts={parts} />
      {reviewedInstead && !reviewedInstead.revoked ? (
        <div className={styles.toldFirst} data-bring-in-reviewed-instead={reviewedInstead.id}>
          <p>{t("reviewed.instead")} <span {...ownWords()}>{quoted(reviewedInstead.title)}</span></p>
          <button type="button" className={styles.quiet} onClick={() => onReviewed(reviewedInstead.id)}>{t("reviewed.bringInstead")}</button>
        </div>
      ) : null}
    </>
  );
}

/** What came past what the file said of itself: told apart and first, since a file that doesn't say what it holds hides it. */
export function UnsaidTold({ parts }: { parts: BringInRead["parts"] }) {
  const { t } = useTranslation("bringIn");
  const holds = useHoldsWords(), { shut, on, came, risky } = unsaidOf(parts);
  const names = (counts: typeof shut) => counts.map(({ what, n }) => t(`what.${what}`, { count: n }));
  const lines = ([
    ["unsaidOff", listed(names(shut))], ["unsaidIn", listed([holds(came), ...names(on)].filter(Boolean))], ["unsaidOut", risky ? t("what.risky", { count: risky }) : ""],
  ] as const).filter(([, list]) => list);
  return lines.length ? (
    <div className={styles.toldFirst} role="alert" data-bring-in-unsaid="">
      <strong>{t("brought.unsaid")}</strong>
      <ul>{lines.map(([name, list]) => <li key={name} data-bring-in-unsaid-what={name}>{t(`brought.${name}`, { list })}</li>)}</ul>
    </div>
  ) : null;
}

/** What of these Leafen took back, and why: said first, before a part is brought in and wherever what came of it is turned on. */
export function RevokedTold({ parts }: { parts: BringInRead["parts"] }) {
  const { t } = useTranslation("bringIn");
  return <>{parts.filter((part) => part.reviewed?.revoked).map((part) => (
    <div key={part.n} className={styles.toldFirst} role="alert" data-bring-in-revoked={part.n}>
      <strong>{t("reviewed.revoked")}</strong>
      <p>{parts.length > 1 ? <><span {...ownWords()}>{quoted(part.title)}</span> </> : null}<span {...ownWords()}>{part.reviewed!.revoked!.why}</span></p>
    </div>
  ))}</>;
}
