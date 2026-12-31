import { usePlatformAppInstall } from "@/components/admin/usePlatformAppInstall";
import { formatFileSize } from "@/components/database/files";
import { noted } from "@/lib/sentenceGap";
import { userErrorText } from "@/lib/settingsErrors";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { BringInFrame } from "./BringInFrame";
import { BringInNeeds } from "./BringInNeeds";
import { BringInNowhere } from "./BringInNowhere";
import { needsWaited, partTitle, type BringInRead } from "./bringInModel";
import { SaidLine } from "./SaidLine";
import styles from "./BringIn.module.css";

/** An import on its way: its file coming, each thing in it by how far it is, what the rest waits for. It goes on with the window closed. */
export function BringInProgress({ session, bringIn, administrator, failed, onStop, onAsk, onCame, onOpenApps, onClose, returnFocus }: {
  session: Session;
  bringIn: BringInRead;
  administrator: boolean;
  /** A read of how far it is that failed, "" while they come. */
  failed: string;
  onStop(): Promise<unknown>;
  onAsk(): Promise<unknown>;
  onCame(): void;
  onOpenApps(words: string): void;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("bringIn");
  const [stopping, setStopping] = useState(false);
  const [asked, setAsked] = useState(false);
  const [refused, setRefused] = useState("");
  const tries = (call: () => Promise<unknown>) => {
    setRefused("");
    return call().catch((failure: unknown) => setRefused(userErrorText(failure, t("refused.failed"))));
  };
  const { file, packing, parts, state } = bringIn;
  const undoing = state === "undoing", reading = state === "reading";
  // An app that came is what it waits for itself: an administrator reads and installs it from here, from no list.
  const reads = (part: BringInRead["parts"][number]) => administrator && part.state === "waiting" && part.kind === "apps.app";
  const toRead = parts.filter(reads);
  const needs = needsWaited(parts.filter((part) => part.state === "waiting" && !reads(part)));
  const approval = parts.some((part) => part.state === "waiting" && part.waitsAdministrator && !part.needs.length && !reads(part));
  const apps = usePlatformAppInstall(session, { installed: onCame });
  // Waiting with nothing missing: there is no place for it yet.
  const nowhere = parts.find((part) => part.state === "waiting" && part.placed && !part.needs.length && !part.waitsAdministrator);
  const shown = parts.filter((part) => !["new", "needs", "unknown"].includes(part.state) && (part.state !== "left" || part.failure));
  return (
    <BringInFrame title={t(undoing ? "progress.undoing" : reading ? "reading.title" : state === "waiting" ? "progress.waiting" : "progress.title")} step={undoing ? "undoing" : reading ? "reading" : "progress"}
      onClose={onClose} returnFocus={returnFocus} foot={undoing ? <button type="button" className={styles.primary} onClick={onClose}>{t("progress.closeOnly")}</button> : (
        <>
          <button type="button" className={styles.secondary} disabled={stopping} data-bring-in-stop="" data-icon-tip={reading ? undefined : t("progress.stopAbout")}
            onClick={() => { setStopping(true); void tries(onStop).finally(() => setStopping(false)); }}>{t("progress.stop")}</button>
          {reading ? null : <button type="button" className={styles.primary} onClick={onClose} data-bring-in-close="">{t("progress.closeOnly")}</button>}
        </>
      )}>
      {packing ? <p className={styles.lead} role="status" data-bring-in-packing="">{t("reading.packing")}</p> : reading ? <p className={styles.lead}>{bringIn.from.host ? t("reading.from", { host: bringIn.from.host }) : t("reading.fromFile")}</p> : null}
      {file && file.size > 0 ? (
        <div className={styles.fileWay} data-bring-in-file="">
          <span role="status">{t("progress.file", { got: formatFileSize(file.got), size: formatFileSize(file.size) })}</span>
          <progress max={file.size} value={file.got} />
        </div>
      ) : reading || packing ? <progress className={styles.bar} aria-label={t("reading.title")} /> : null}
      {shown.length ? (
        <ul className={styles.steps}>
          {shown.map((part) => (
            <li key={part.n} data-state={part.state} data-bring-in-step={part.n}>
              <span {...ownWords()}>{partTitle(part)}</span>
              <small>{part.state === "running" && part.total > 0 ? noted(t("progress.state.running"), t("progress.done", { done: part.done, total: part.total })) : t(`progress.state.${part.state}`)}</small>
              {part.state === "running" ? <progress {...(part.total > 0 ? { max: part.total, value: part.done } : {})} aria-label={partTitle(part)} /> : null}
              {part.state === "left" && part.failure ? <small className={styles.failed}><SaidLine said={part.failure} /></small> : null}
            </li>
          ))}
        </ul>
      ) : null}
      {needs.length ? <BringInNeeds session={session} needs={needs} administrator={administrator} asked={asked} waiting onCame={onCame} onOpenApps={onOpenApps}
        onAsk={() => tries(() => onAsk().then(() => setAsked(true)))} /> : null}
      {toRead.map((part) => (
        <p key={part.n} className={styles.need}><span>{sentencePlaces({ name: <bdi>{partTitle(part)}</bdi> }, (at) => t("needs.readApp", at))}</span>
          <button type="button" className={styles.quiet} data-bring-in-read-app={part.n}
            onClick={() => apps.fromLink({ bringIn: bringIn.id, part: part.n, name: partTitle(part) })}>{t("needs.install")}</button></p>
      ))}
      {apps.dialog}
      {nowhere ? <BringInNowhere kind={nowhere.kind} onLook={onCame} /> : null}
      {approval ? <p className={styles.note} data-bring-in-waits-administrator="">{t("needs.administrator")}</p> : null}
      {refused || failed ? <p className={styles.failed} role="alert" data-bring-in-failed="">{refused || failed}</p> : null}
      {reading ? null : <p className={styles.note}>{t("progress.goesOn")}</p>}
    </BringInFrame>
  );
}
