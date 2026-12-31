import { ArrowUpRightIcon } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { useTranslation } from "react-i18next";
import { BringInFrame } from "./BringInFrame";
import { RevokedTold, UnsaidTold } from "./BringInTold";
import { HeldFoot, HeldSection } from "./HeldSection";
import { LeftOutList } from "./LeftOutList";
import { mayComeAgain, mayTurnOn, partsFailed, partsIn, partTitle, stillOff, type BringInRead } from "./bringInModel";
import { SaidLine } from "./SaidLine";
import { useHeld } from "./useHeld";
import styles from "./BringIn.module.css";

/**
 * What an import brought: each thing with the way to it, what didn't come and
 * why, and, in the same window, all that came in off — chosen and turned on
 * here at once, or later. Taking the import back is here too. A Leafen file
 * put in from the settings, often one's own from another server, has one press
 * for all of them; what a link brought has none.
 */
export function BroughtWindow({ session, bringIn, onAgain, onUndo, onClose, returnFocus }: {
  session: Session;
  bringIn: BringInRead;
  /** Asks for one part again that didn't come. */
  onAgain(part: number): Promise<unknown>;
  onUndo(): Promise<unknown>;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("bringIn");
  const things = useHeld(session, bringIn.id);
  const { held, list, busy, press, turnOn } = things;

  // A Leafen file is no share: one shared by a link, or put in as its file, has its own ID.
  const own = bringIn.from.file && !bringIn.about?.share;
  const brought = partsIn(bringIn), missed = partsFailed(bringIn);
  const leftOut = bringIn.parts.flatMap((part) => part.leftOut);
  const off = held ? stillOff(held) : bringIn.shut;
  const act = (call: () => Promise<unknown>, failure: string) => press(async () => { await call(); return null; }, failure);
  return (
    <BringInFrame title={t(!brought.length ? "failed.title" : missed.length ? "brought.titlePartly" : "brought.title")} step="brought" wide={list.length > 0} onClose={onClose} returnFocus={returnFocus} foot={
      <HeldFoot things={things} off={off} onClose={onClose} />
    }>
      <RevokedTold parts={brought} />
      <UnsaidTold parts={brought} />
      {brought.length ? (
        <ul className={styles.brought}>
          {brought.map((part) => (
            <li key={part.n}><strong {...ownWords()}>{partTitle(part)}</strong>
              {part.opens ? <a className={styles.quiet} href={part.opens} data-bring-in-opens={part.n}>{t("brought.open")}<ArrowUpRightIcon size="small" aria-hidden="true" /></a> : null}</li>
          ))}
        </ul>
      ) : null}
      {held && !list.length && !leftOut.length && brought.length === bringIn.parts.length && !brought.some((part) => part.unsaid) ? <p className={styles.lead}>{t("brought.allIn")}</p> : null}
      {missed.length || leftOut.length ? (
        <section className={styles.section} data-bring-in-left-out="">
          <h3 className={styles.sectionTitle}>{t("brought.leftOut")}</h3>
          <LeftOutList items={leftOut}>
            {missed.map((part) => (
              <li key={`part-${part.n}`}><span><strong {...ownWords()}>{partTitle(part)}</strong> {part.failure ? <SaidLine said={part.failure} /> : null}</span>
                {mayComeAgain(part) ? <button type="button" className={styles.quiet} disabled={busy} onClick={() => void act(() => onAgain(part.n), t("refused.failed"))} data-bring-in-again={part.n}>{t("brought.again")}</button> : null}</li>
            ))}
          </LeftOutList>
        </section>
      ) : null}
      <HeldSection things={things} off={off} title={t("held.title")}>
        {own && off ? (
          <p className={styles.own}>{t("held.own")}{" "}
            <button type="button" className={styles.quiet} disabled={busy} onClick={() => void turnOn(list.filter(mayTurnOn).map((thing) => thing.id))} data-bring-in-all-on="">{t("held.ownOn")}</button></p>
        ) : null}
      </HeldSection>
      {brought.length ? (
        <div className={styles.undo}>
          <button type="button" className={styles.quiet} disabled={busy} onClick={() => void act(onUndo, t("brought.undoFailed"))} data-bring-in-undo="">{t("brought.undo")}</button>
          <small>{t("brought.undoAbout")}</small>
        </div>
      ) : null}
    </BringInFrame>
  );
}
