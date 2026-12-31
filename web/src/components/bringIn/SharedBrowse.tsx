import { api } from "@/api";
import type { SharedEntry as Entry } from "@/bringInWire.generated";
import { touchScreen } from "@/lib/screenKind";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { BringInFrame } from "./BringInFrame";
import { SharedCard } from "./SharedCard";
import { SharedEntry } from "./SharedEntry";
import { SHARED_USES, shelvesOf, type SharedShelf, type SharedUse } from "./sharedList";
import frame from "./BringIn.module.css";
import styles from "./SharedList.module.css";

/** How many of a shelf stand on it before "See all". */
const ON_SHELF = 4;
/** A pause in typing, before what is typed is looked for. */
const TYPED_MS = 250;

/** One list of entries, a window at a time: of a use, or with words in what they say. */
type Listed = { use?: SharedUse; words?: string; entries: Entry[]; next: string };

/**
 * What Leafen reviewed among what people shared, looked through by what it is
 * for, with no link at hand. Choosing one leads to the window a link does.
 */
export function SharedBrowse({ session, onBring, onBack, onClose, returnFocus }: {
  session: Session;
  onBring(entry: Entry): void;
  onBack(): void;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("sharedList");
  const [shelves, setShelves] = useState<SharedShelf[] | null>(null);
  const [stale, setStale] = useState(false);
  const [listed, setListed] = useState<Listed | null>(null);
  const [open, setOpen] = useState<Entry | null>(null);
  const [typed, setTyped] = useState("");
  const [failed, setFailed] = useState("");
  const [busy, setBusy] = useState(false);
  const live = useRef(new AbortController());
  useEffect(() => () => live.current.abort(), []);

  const readShelves = useCallback(() => {
    setFailed("");
    void Promise.all([...SHARED_USES, "other" as const].map(async (use) => [use, await api.listShared(session, { use }, { signal: live.current.signal })] as const)).then((found) => {
      setStale(found.some(([, answer]) => answer.stale));
      setShelves(shelvesOf(new Map(found.map(([use, answer]) => [use, { entries: answer.entries, more: Boolean(answer.nextCursor) }]))));
    }, (failure: unknown) => { if (!live.current.signal.aborted) setFailed(userErrorText(failure, t("failed"))); });
  }, [session, t]);
  useEffect(readShelves, [readShelves]);

  // The last thing asked for is what is shown.
  const asked = useRef(0);
  const read = async (of: { use?: SharedUse; words?: string }, before?: Listed) => {
    const mine = (asked.current += 1);
    setBusy(true);
    setFailed("");
    try {
      const answer = await api.listShared(session, { ...of, cursor: before?.next }, { signal: live.current.signal });
      if (mine === asked.current) setListed({ ...of, entries: [...(before?.entries ?? []), ...answer.entries], next: answer.nextCursor });
    } catch (failure) {
      if (mine === asked.current && !live.current.signal.aborted) setFailed(userErrorText(failure, t("failed")));
    }
    if (mine === asked.current) setBusy(false);
  };
  const words = typed.trim(), waiting = useRef(0);
  const type = (next: string) => {
    setTyped(next);
    window.clearTimeout(waiting.current);
    if (next.trim()) waiting.current = window.setTimeout(() => void read({ words: next.trim() }), TYPED_MS);
    else {
      asked.current += 1;
      setBusy(false);
      setListed(null);
    }
  };
  useEffect(() => () => window.clearTimeout(waiting.current), []);

  if (open) return (
    <BringInFrame title={t("title")} step={`shared ${open.id}`} wide onClose={onClose} returnFocus={returnFocus} foot={
      <>
        <button type="button" className={frame.secondary} onClick={() => setOpen(null)} data-shared-back="">{t("back")}</button>
        {open.fits ? <button type="button" className={frame.primary} onClick={() => onBring(open)} data-shared-bring="">{t("bring")}</button> : null}
      </>
    }><SharedEntry entry={open} /></BringInFrame>
  );
  const cards = (entries: readonly Entry[]) => (
    <ul className={styles.cards}>{entries.map((entry) => <SharedCard key={entry.id} entry={entry} onOpen={() => setOpen(entry)} onBring={() => onBring(entry)} />)}</ul>
  );
  const all = listed ? null : shelves;
  return (
    <BringInFrame title={t("title")} step="browse" wide onClose={onClose} returnFocus={returnFocus} foot={
      <button type="button" className={frame.secondary} onClick={() => { if (listed?.use) setListed(null); else onBack(); }} data-shared-back="">{t("back")}</button>
    }>
      <div className={styles.browse} data-shared-browse="">
        <p className={styles.lead}>{t("lead")}</p>
        {stale ? <p className={frame.warn} role="status" data-shared-stale="">{t("stale")}</p> : (
          <input type="search" className={frame.field} value={typed} placeholder={t("find")} aria-label={t("find")} autoFocus={!touchScreen()} autoComplete="off" dir="auto"
            onChange={(event) => type(event.target.value)} data-shared-find="" />
        )}
        {listed ? (
          <section className={styles.shelf} aria-busy={busy || undefined}>
            {listed.use ? <h3>{t(`uses.${listed.use}`)}</h3> : null}
            {listed.entries.length ? cards(listed.entries) : <p className={styles.note} role="status">{t("noneFound")}</p>}
            {listed.next ? <button type="button" className={frame.quiet} disabled={busy} onClick={() => void read({ use: listed.use, words: listed.words }, listed)} data-shared-more="">{t("more")}</button> : null}
          </section>
        ) : null}
        {all?.map((shelf) => (
          <section key={shelf.use} className={styles.shelf} data-shared-use={shelf.use}>
            <div className={styles.shelfHead}>
              <h3>{t(`uses.${shelf.use}`)}</h3>
              {/* What is together under "others" is several uses' few: it stands whole. */}
              {shelf.use !== "other" && (shelf.more || shelf.entries.length > ON_SHELF) ? (
                <button type="button" className={frame.inline} onClick={() => void read({ use: shelf.use })} data-shared-all="">{t("all")}</button>
              ) : null}
            </div>
            {cards(shelf.use === "other" ? shelf.entries : shelf.entries.slice(0, ON_SHELF))}
          </section>
        ))}
        {all && !all.length && !stale ? <p className={styles.note} role="status" data-shared-none="">{t("none")}</p> : null}
        {!shelves && !failed && !words ? <progress className={frame.bar} aria-label={t("reading")} /> : null}
        {failed ? <p className={frame.failed} role="alert">{failed} <button type="button" className={frame.inline} onClick={() => (words ? void read({ words }) : readShelves())}>{t("again")}</button></p> : null}
      </div>
    </BringInFrame>
  );
}
