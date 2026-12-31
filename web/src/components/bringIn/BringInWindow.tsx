import type { BringInStartRequest } from "@/bringInWire.generated";
import { displayDate } from "@/lib/displayDate";
import { labelled, listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { useId, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { BringInFrame } from "./BringInFrame";
import { BringInNeeds } from "./BringInNeeds";
import { BringInNowhere } from "./BringInNowhere";
import { BringInPartRow } from "./BringInPartRow";
import { BringInPlace } from "./BringInPlace";
import { BringInRoles } from "./BringInRoles";
import { BringInTold } from "./BringInTold";
import { choicesFirst, isReviewed, mayTakePart, partTitle, shutCounts, type BringInChoices, type BringInChosen, type BringInRead } from "./bringInModel";
import styles from "./BringIn.module.css";

/**
 * What was shared, before any of it comes in: where it is from, what is in it,
 * where it goes and who takes its roles. It says what comes in off and what
 * is left out, and asks nothing that isn't needed: with one thing in it and a
 * place it may go, one press brings it in.
 */
export function BringInWindow({ session, bringIn, administrator, busy, failed, kept, onStart, onReviewed, onCancel, onOpenEarlier, onCame, onOpenApps, onUpdate, onClose, returnFocus }: {
  session: Session;
  bringIn: BringInRead;
  administrator: boolean;
  busy: boolean;
  /** Why the last press didn't start it, "" for nothing. */
  failed: string;
  /** What was chosen before what is shared changed, null for a first look. */
  kept: BringInChosen | null;
  onStart(asks: BringInStartRequest, chosen: BringInChoices): void;
  /** Goes on to what Leafen reviewed under the number this goes by, by its ID there. */
  onReviewed(listed: string): void;
  /** Lets go of it; the window closed another way leaves it to be answered later. */
  onCancel(): void;
  onOpenEarlier(id: string): void;
  onCame(): void;
  onOpenApps(words: string): void;
  /** Goes to the server's update, for one made with a newer Leafen. */
  onUpdate(): void;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("bringIn");
  const { about, from, parts } = bringIn;
  const [first] = useState(() => choicesFirst(bringIn, kept));
  const [chosen, setChosen] = useState(first.chosen);
  const [places, setPlaces] = useState(first.places);
  const [taken, setTaken] = useState(first.taken);
  const [takers, setTakers] = useState(first.takers);
  // The only thing in it has nothing to choose, but one Leafen took back, which comes only as it is chosen.
  const alone = parts.length === 1 && !parts[0]?.reviewed?.revoked;
  const coming = useMemo(() => parts.filter((part) => chosen.has(part.n) && mayTakePart(part)), [chosen, parts]);
  const placeOf = (part: BringInRead["parts"][number]) => places[part.n] ?? part.place;
  const nowhere = coming.some((part) => part.placed && part.state === "new" && !placeOf(part));
  const reviewed = parts.filter(isReviewed);
  const off = shutCounts(coming), on = shutCounts(coming, true);
  const offCount = off.reduce((sum, { n }) => sum + n, 0), onCount = on.reduce((sum, { n }) => sum + n, 0);
  const names = (counts: typeof off) => listed(counts.map(({ what, n }) => t(`what.${what}`, { count: n })));
  const earlier = bringIn.earlier[0];
  const unknown = parts.some((part) => part.state === "unknown");
  const sharersId = useId();
  // Beside anything reviewed only the list's words tell of it.
  const sharers = bringIn.reviewedTitle ? null : { title: about?.title ?? "", words: reviewed.length ? "" : about?.words ?? "" };
  const start = () => onStart({
    parts: coming.map((part) => {
      const place = placeOf(part), take = [...(taken[part.n] ?? [])];
      return { n: part.n, ...(part.placed && place ? { place: place.id } : {}), ...(take.length ? { take } : {}) };
    }),
    ...(Object.keys(takers).length ? { people: Object.fromEntries(Object.entries(takers).map(([role, person]) => [role, person.id])) } : {}),
  }, { chosen, places, taken, takers });
  return (
    <BringInFrame title={t("ask.title")} step="ask" onClose={onClose} returnFocus={returnFocus} foot={
      <>
        {failed ? <p className={styles.failed} role="alert">{failed}</p> : null}
        <button type="button" className={styles.secondary} disabled={busy} onClick={onCancel} data-bring-in-cancel="">{t("cancel")}</button>
        <button type="button" className={styles.primary} disabled={busy || !coming.length || nowhere} onClick={start} data-bring-in-start="">
          {alone || coming.length === parts.length || !coming.length ? t("ask.bring") : t("ask.bringSome", { count: coming.length })}</button>
      </>
    }>
      <BringInTold bringIn={bringIn} onReviewed={onReviewed} />
      <div className={styles.what}>
        {/* Whose address it is stands large: the name of what is shared is its sharer's to choose. */}
        <p className={styles.fromHost} data-bring-in-from="">{from.listed ? t("from.listed") : from.host ? t("from.host", { host: from.host }) : t("from.file")}</p>
        {from.host && !from.secure && !from.listed ? <p className={styles.warn} data-bring-in-not-secure="">{t("from.notSecure")}</p> : null}
        {/* What Leafen says of it comes first, before a word of the file's. */}
        {!reviewed.length ? parts.some((part) => !part.reviewed) ? <p className={styles.reviewLine} data-bring-in-none-reviewed="">{t("reviewed.none")}</p> : null
          : alone ? null : <p className={styles.reviewLine} data-bring-in-some-reviewed="">{t("reviewed.some", { count: reviewed.length, total: parts.length })}</p>}
        {!sharers ? <h3 {...ownWords()} data-bring-in-title="">{bringIn.reviewedTitle}</h3> : sharers.title || sharers.words ? (
          // Its title may say that Leafen reviewed it, or anything else: it stands apart from the window's own words, and is said to be its sharer's.
          <div className={styles.sharers} role="group" aria-labelledby={sharersId} data-bring-in-sharers="">
            <small id={sharersId}>{t("from.sharers")}</small>
            {sharers.title ? <h3 {...ownWords()} data-bring-in-title="">{sharers.title}</h3> : null}
            {sharers.words ? <p className={styles.words} {...ownWords("lines")}>{sharers.words}</p> : null}
          </div>
        ) : null}
        <p className={styles.note}>{[about?.made ? t("from.made", { date: displayDate(about.made) }) : "", about?.shapeOnly ? t("from.shapeOnly") : ""].filter(Boolean).join(" · ")}</p>
      </div>
      {earlier ? (
        <p className={styles.earlier} data-bring-in-earlier="">{t("ask.earlier", { date: displayDate(earlier.at) })}{" "}
          <button type="button" className={styles.inline} onClick={() => onOpenEarlier(earlier.id)}>{t("ask.openEarlier")}</button></p>
      ) : null}
      <section className={styles.section}>
        <h3 className={styles.sectionTitle}>{t(alone ? "ask.contains" : "ask.choose")}</h3>
        <ul className={styles.parts}>
          {parts.map((part) => (
            <BringInPartRow key={part.n} part={part} alone={alone} chosen={chosen.has(part.n)} taken={taken[part.n] ?? NONE}
              onChoose={(on) => setChosen((now) => { const next = new Set(now); if (on) next.add(part.n); else next.delete(part.n); return next; })}
              onTake={(files) => setTaken((now) => ({ ...now, [part.n]: files }))}>
              {part.placed && part.state === "new" && !placeOf(part) ? <BringInNowhere kind={part.kind} onLook={onCame} /> : part.placed && part.state === "new" ? (
                <div className={styles.placeRow}><span>{t("ask.place")}</span>
                  <BringInPlace session={session} id={bringIn.id} part={part.n} place={placeOf(part)} label={labelled(partTitle(part), t("ask.placeLabel"))}
                    onChoose={(place) => setPlaces((now) => ({ ...now, [part.n]: place }))} /></div>
              ) : null}
              {part.state === "needs" ? <BringInNeeds session={session} needs={part.needs} administrator={administrator} asked={false} waiting={false}
                onAsk={() => Promise.resolve()} onCame={onCame} onOpenApps={onOpenApps} />
                : part.waitsAdministrator && !administrator ? <p className={styles.note} data-bring-in-waits-administrator="">{t("needs.administrator")}</p> : null}
            </BringInPartRow>
          ))}
        </ul>
        {unknown && administrator ? <button type="button" className={styles.quiet} onClick={onUpdate} data-bring-in-update="">{t("ask.updateServer")}</button> : null}
      </section>
      {bringIn.partly && !unknown ? <p className={styles.note}>{t("ask.partly")}</p> : null}
      {bringIn.roles.length ? <BringInRoles session={session} roles={bringIn.roles} takers={takers} onTake={setTakers} /> : null}
      <ul className={styles.told}>
        {offCount ? <li data-bring-in-shut={offCount}>{t("ask.shut", { count: offCount, list: names(off) })}</li> : null}
        {onCount ? <li data-bring-in-comes-on={onCount}>{t("ask.comesOn", { count: onCount, list: names(on) })}</li> : null}
        <li>{t("ask.noPassword")}</li>
      </ul>
    </BringInFrame>
  );
}

const NONE: ReadonlySet<string> = new Set();
