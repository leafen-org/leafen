import { api } from "@/api";
import type { Held, Reviewed } from "@/bringInWire.generated";
import { ReadFailed } from "@/components/ReadFailed";
import { displayDate } from "@/lib/displayDate";
import { quoted } from "@/lib/sentenceGap";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { BringInFrame } from "./BringInFrame";
import { HeldList } from "./HeldList";
import { countOf, isOn } from "./bringInModel";
import { usePress } from "./useHeld";
import styles from "./BringIn.module.css";

type TakenBack = { entries: Reviewed[]; held: readonly Held[]; mine: boolean; brought?: { by: string; at: number } };

/** Whoever brought it in reads their own import; a server administrator what the list says of it, which holds no words of a page. */
async function readTakenBack(session: Session, id: string, administrator: boolean, signal: AbortSignal): Promise<TakenBack> {
  const own = await api.readBringIn(session, id, { signal }).catch((failure: unknown) => {
    if (administrator) return null;
    throw failure;
  });
  if (own) return { mine: own.state === "done", held: (await api.bringInHeld(session, id, { signal })).held,
    // What was withdrawn has no name in the list any more: it goes by its own.
    entries: own.parts.flatMap(({ title, reviewed }) => reviewed?.revoked ? [{ ...reviewed, title }] : []) };
  const items = (await api.listRevoked(session, { signal })).items.filter((item) => item.bringIn === id);
  return {
    mine: false,
    brought: items[0] && { by: items[0].by, at: items[0].broughtAt },
    entries: items.map((item) => ({ ...item.entry, revoked: { why: item.why, at: item.at } })),
    held: items.flatMap((item) => item.held),
  };
}

/**
 * What was imported and Leafen has taken back since, as its notice opens it:
 * why, and what of it is on now with where that sends, to choose and turn off.
 * Nothing was turned off by itself. Taking the import back is its importer's
 * alone; an administrator turns off without reading what it stands in.
 */
export function RevokedWindow({ session, id, onMore, onClose, returnFocus }: {
  session: Session;
  id: string;
  /** Its importer goes on to all that came in. */
  onMore?(): void;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("bringIn");
  const administrator = useServerAdministrator(session);
  const [read, setRead] = useState<TakenBack | null>(null);
  const [failed, setFailed] = useState(false);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const { busy, said, press } = usePress();
  const load = useCallback(() => {
    const controller = new AbortController();
    setFailed(false);
    readTakenBack(session, id, administrator, controller.signal).then(setRead, () => { if (!controller.signal.aborted) setFailed(true); });
    return () => controller.abort();
  }, [administrator, id, session]);
  useEffect(load, [load]);
  const held = read?.held ?? [], on = held.filter(isOn), count = countOf(on.filter((thing) => chosen.has(thing.id)));

  const turnOff = () => press(async () => {
    const asked = on.filter((thing) => chosen.has(thing.id)), ids = new Set(asked.map((thing) => thing.id));
    await api.closeBringInHeld(session, id, [...ids]);
    // Its answer leaves out what stands on a page they can't read, as an administrator's does: how each stands is read where the window reads it.
    // quiet: those turned off are off all the same, and go from the list of what is on.
    const now = await readTakenBack(session, id, administrator, new AbortController().signal).catch(() => null);
    setRead((before) => now ?? (before && { ...before, held: before.held.filter((thing) => !ids.has(thing.id)) }));
    const left = (now?.held ?? []).filter((thing) => ids.has(thing.id) && isOn(thing));
    setChosen(new Set(left.map((thing) => thing.id)));
    return left.length ? { text: t("revoked.someOn", { count: countOf(left) }), failed: true }
      : { text: t("revoked.turnedOff", { count: countOf(asked) }), failed: false };
  }, t("revoked.offFailed"));
  const undo = () => press(async () => {
    await api.undoBringIn(session, id);
    setRead((before) => before && { ...before, mine: false, held: [] });
    return { text: t("revoked.undone"), failed: false };
  }, t("brought.undoFailed"));
  return (
    <BringInFrame title={t("revoked.title")} step="revoked" wide={on.length > 0} onClose={onClose} returnFocus={returnFocus} foot={
      <>
        {said ? <p className={said.failed ? styles.failed : styles.said} role={said.failed ? "alert" : "status"} data-bring-in-said="">{said.text}</p> : null}
        <button type="button" className={on.length ? styles.secondary : styles.primary} onClick={onClose}>{t("close")}</button>
        {on.length ? <button type="button" className={styles.primary} disabled={busy || !count} onClick={() => void turnOff()} data-bring-in-turn-off={chosen.size}>
          {count ? t("revoked.turnOff", { count }) : t("revoked.turnOffNone")}</button> : null}
      </>
    }>
      {failed ? <ReadFailed message={t("revoked.readFailed")} onRetry={() => void load()} /> : !read ? <progress className={styles.bar} aria-label={t("revoked.title")} /> : (
        <>
          {read.entries.map((entry, at) => (
            <div key={at} className={styles.toldFirst} data-bring-in-revoked={entry.id}>
              <strong {...ownWords()}>{quoted(entry.title)}</strong>
              <p {...ownWords()}>{entry.revoked?.why}</p>
            </div>
          ))}
          {read.brought ? <p className={styles.note} data-bring-in-by={read.brought.by}>
            {read.brought.by ? t("revoked.by", { name: read.brought.by, date: displayDate(read.brought.at) }) : t("revoked.byGone", { date: displayDate(read.brought.at) })}</p> : null}
          {!read.entries.length ? <p className={styles.lead}>{t("revoked.noMore")}</p> : null}
          {on.length ? (
            <section className={styles.section} data-bring-in-on={countOf(on)}>
              <h3 className={`${styles.sectionTitle} ${styles.heldTitle}`}>{t("revoked.on")}</h3>
              <p className={styles.note}>{t("revoked.lead")}</p>
              <HeldList held={on} may={isOn} chosen={chosen} busy={busy} onChoose={setChosen} />
            </section>
          ) : read.entries.length ? <p className={styles.lead} data-bring-in-none-on="">{t("revoked.noneOn")}</p> : null}
          {read.mine ? (
            <div className={styles.undo}>
              <button type="button" className={styles.quiet} disabled={busy} onClick={() => void undo()} data-bring-in-undo="">{t("brought.undo")}</button>
              <small>{t("brought.undoAbout")}</small>
            </div>
          ) : null}
          {onMore && read.mine ? <button type="button" className={styles.inline} onClick={onMore} data-bring-in-all="">{t("revoked.all")}</button> : null}
        </>
      )}
    </BringInFrame>
  );
}
