import type { Held } from "@/bringInWire.generated";
import { ArrowUpRightIcon, CheckIcon, ChevronDown } from "@/icons/leafen";
import { quoted } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { useAskedWords } from "@/lib/useAskedWords";
import { Fragment, memo, useId, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { askedPieces, type AskedWords } from "../../../../shared-web/src/askedWords";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { addressSeen, heldGroups, mayTurnOn, type HeldBunch, type HeldGroup } from "./bringInModel";
import styles from "./BringIn.module.css";
import listStyles from "./HeldList.module.css";

// Up to this many things stand open at once; more come as one line for each place they go to.
const SHOWN_OPEN = 12;

/** An address whole, whose it is in bold, and how it is really spelled where its letters could be taken for others. */
export function AddressLine({ address }: { address: string }) {
  const { t } = useTranslation("bringIn");
  const { before, host, after, spelled } = addressSeen(address);
  return <span className={listStyles.address} dir="ltr">{before}<strong>{host}</strong>{after}{spelled ? <> <em>{t("held.spelled", { host: spelled })}</em></> : null}</span>;
}

/**
 * The things that came in off, in one list: what runs by itself, the buttons
 * that send, others' screens, and what waits for an address. Those of one
 * place stand on one line that opens to each of them, so a hundred
 * automations are a line or two; every address is shown whole. None is chosen
 * at first, and a box over each group chooses all of it.
 */
export function HeldList({ held, may = mayTurnOn, chosen, busy, onChoose }: {
  held: readonly Held[];
  /** Which of them can be chosen: those that may be turned on, or, where they are turned off again, those that are on. */
  may?(thing: Held): boolean;
  chosen: ReadonlySet<string>;
  busy: boolean;
  onChoose(chosen: ReadonlySet<string>): void;
}) {
  const { t } = useTranslation("bringIn");
  const words = useAskedWords();
  const groups = useMemo(() => heldGroups(held), [held]);
  const few = held.length <= SHOWN_OPEN;
  const setAll = (things: readonly Held[], on: boolean) => {
    const next = new Set(chosen);
    for (const thing of things) if (may(thing)) { if (on) next.add(thing.id); else next.delete(thing.id); }
    onChoose(next);
  };
  return (
    <div data-bring-in-held={held.length}>
      {groups.map(({ group, bunches }) => {
        const all = bunches.flatMap((bunch) => bunch.things);
        return (
          <section key={group} className={listStyles.group} data-bring-in-held-group={group}>
            <div className={listStyles.groupHead}>
              <ChooseAll things={all} may={may} chosen={chosen} busy={busy}
                label={t("held.chooseAll", { group: t(`held.groups.${group}`) })} onSet={(on) => setAll(all, on)} />
              <div><h3 className={styles.sectionTitle}>{t(`held.groups.${group}`)}</h3><p className={styles.note}>{t(`held.about.${group}`)}</p></div>
            </div>
            {bunches.map((bunch) => (
              <Bunch key={bunch.key} may={may} bunch={bunch} group={group} open={few || bunch.things.length === 1} chosen={chosen} busy={busy} words={words}
                onSet={(on) => setAll(bunch.things, on)} onChoose={onChoose} />
            ))}
          </section>
        );
      })}
    </div>
  );
}

/** A box for several at once: on, off, or some of them. Nothing where none of them can be chosen. */
function ChooseAll({ things, may, chosen, busy, label, onSet }: {
  things: readonly Held[]; may(thing: Held): boolean; chosen: ReadonlySet<string>; busy: boolean; label: string; onSet(on: boolean): void;
}) {
  const all = things.filter(may), on = all.filter((thing) => chosen.has(thing.id)).length;
  if (!all.length) return <span className={listStyles.noBox} />;
  return <input type="checkbox" aria-label={label} disabled={busy} checked={on === all.length} data-bring-in-held-all=""
    ref={(box) => { if (box) box.indeterminate = on > 0 && on < all.length; }} onChange={(event) => onSet(event.target.checked)} />;
}

function Bunch({ bunch, may, group, open, chosen, busy, words, onSet, onChoose }: {
  bunch: HeldBunch; may(thing: Held): boolean; group: HeldGroup; open: boolean; chosen: ReadonlySet<string>; busy: boolean; words: AskedWords | null;
  onSet(on: boolean): void; onChoose(chosen: ReadonlySet<string>): void;
}) {
  const { t } = useTranslation("bringIn");
  const [shown, setShown] = useState(open);
  const listId = useId();
  const { count, places, things, unsaid } = bunch;
  const said = places.length && group !== "blank"
    ? sentencePlaces({ place: places.map((place, at) => <Fragment key={place}>{at ? ", " : null}<strong dir="ltr">{place}</strong></Fragment>) }, (at) => t(`held.to.${group}`, { count, ...at }))
    : t(unsaid ? "held.unsaidOf" : `held.stays.${group}`, { count });
  const one = things.length === 1;
  return (
    <div className={listStyles.bunch} data-bring-in-held-bunch={places.join(" ")}>
      {one ? null : (
        <div className={listStyles.bunchLine}>
          <ChooseAll things={things} may={may} chosen={chosen} busy={busy} label={t("held.chooseAll", { group: places.join(", ") || t(`held.groups.${group}`) })} onSet={onSet} />
          <button type="button" aria-expanded={shown} aria-controls={listId} onClick={() => setShown((now) => !now)} data-bring-in-held-show="">
            <span>{said}</span><ChevronDown size="small" aria-hidden="true" data-open={shown || undefined} />
          </button>
        </div>
      )}
      {one || shown ? (
        <ul id={listId} className={listStyles.things} data-under={one ? undefined : ""}>
          {things.map((thing) => <HeldThing key={thing.id} thing={thing} may={may(thing)} on={chosen.has(thing.id)} busy={busy} words={words}
            onSet={(on) => { const next = new Set(chosen); if (on) next.add(thing.id); else next.delete(thing.id); onChoose(next); }} />)}
        </ul>
      ) : null}
    </div>
  );
}

const HeldThing = memo(function HeldThing({ thing, may, on, busy, words, onSet }: { thing: Held; may: boolean; on: boolean; busy: boolean; words: AskedWords | null; onSet(on: boolean): void }) {
  const { t } = useTranslation("bringIn");
  const nameId = useId();
  return (
    <li className={listStyles.thing} data-state={thing.state} data-bring-in-held-thing={thing.id}>
      {may ? <input type="checkbox" aria-labelledby={nameId} checked={on} disabled={busy} onChange={(event) => onSet(event.target.checked)} />
        : thing.state === "open" ? <CheckIcon size="small" aria-hidden="true" /> : <span className={listStyles.noBox} />}
      <div>
        <p id={nameId}><strong {...ownWords()}>{thing.name ? quoted(thing.name) : t(`held.groups.${thing.what}`)}</strong>
          {!thing.where ? null : thing.at && thing.state !== "blank" ? (
            <a className={listStyles.where} href={thing.at} target="_blank" rel="noopener noreferrer" aria-label={t("held.openPlace", { where: thing.where })} data-bring-in-held-open={thing.id}>
              <span {...ownWords()}>{thing.where}</span><ArrowUpRightIcon size="micro" aria-hidden="true" /></a>
          ) : <small {...ownWords()}>{thing.where}</small>}
          {thing.same > 1 ? <small>{t("held.same", { count: thing.same })}</small> : null}</p>
        {thing.sends?.map((line, at) => {
          const pieces = askedPieces(line, words);
          return pieces ? <p key={at} className={listStyles.does}>{pieces.map((piece, each) => typeof piece === "string" ? piece : <bdi key={each}>{piece.name}</bdi>)}</p> : null;
        })}
        {thing.to?.length ? <p className={listStyles.toLine}><span>{t(thing.what === "frame" ? "held.fromAddress" : "held.toAddress")}</span>
          {thing.to.map((address) => <AddressLine key={address} address={address} />)}</p> : null}
        {thing.unsaid ? <p className={listStyles.does}>{t("held.unsaid")}</p> : null}
        {thing.state === "barred" ? <p className={styles.warn}>{t("held.barred")}</p> : thing.state === "open" && !may ? <p className={listStyles.isOn}>{t("held.isOn")}</p> : null}
      </div>
      {thing.at && thing.state === "blank" ? <a className={styles.quiet} href={thing.at} target="_blank" rel="noopener noreferrer" data-bring-in-held-write={thing.id}>
        {t("held.write")}<ArrowUpRightIcon size="small" aria-hidden="true" /></a> : null}
    </li>
  );
});
