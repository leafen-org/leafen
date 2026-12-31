import type { ReactNode } from "react";
import { confirmAction, confirmActions } from "@/components/ConfirmActionDialog";
import type { Held, HeldOnPage } from "@/bringInWire.generated";
import { i18next } from "@/i18n";
import { LockIcon } from "@/icons/leafen/lockIcons";
import { broughtWindow } from "@/lib/broughtWindow";
import { turnOnPageHeld } from "@/lib/heldThings";
import { useAskedWords } from "@/lib/useAskedWords";
import type { Session } from "@/types";
import { askedPieces, askedText } from "../../../../shared-web/src/askedWords";
import { addressShown, addressSite, nameTold } from "./addressSite";
import styles from "./HeldAsk.module.css";

const text = (key: string, options?: Record<string, unknown>) => i18next.t(`heldThings:${key}`, options);

/** An address whole, the site it goes to in bold. */
export function HeldAddress({ address: given }: { address: string }) {
  const address = addressShown(given), site = addressSite(address);
  return <bdi className={styles.address} dir="ltr" translate="no">
    {site ? <>{address.slice(0, site.start)}<strong>{address.slice(site.start, site.end)}</strong>{address.slice(site.end)}</> : address}
    {site?.plain ? <span className={styles.plain}> ({site.plain})</span> : null}
  </bdi>;
}

/** Where a thing goes and what it sends there, as the question before it is turned on lists them. */
export function HeldLines({ things }: { things: readonly Held[] }) {
  const words = useAskedWords();
  return <ul className={styles.lines}>
    {things.map((thing) => <li key={thing.id}>
      {thing.sends?.map((line, index) => <div key={index} className={styles.sends}>{askedText(askedPieces(line, words) ?? [])}</div>)}
      {thing.to?.map((address) => <HeldAddress key={address} address={address} />)}
    </li>)}
  </ul>;
}

/** What another site's thing on a page is, as its place and the question before it opens name it. */
export type HeldShown = "screen" | "picture" | "video" | "audio" | "pdf" | "file" | "html" | "app";
type HeldKind = "button" | "automation" | "frame" | "html" | "app";

function kindOf(things: readonly HeldOnPage[]): HeldKind {
  const [first] = things;
  if (things.some(({ thing }) => thing.what === "automation")) return "automation";
  if (things.some(({ thing }) => thing.what === "sends")) return "button";
  return first && !first.thing.to?.length ? "html" : "frame";
}

/** What came of asking: turned on, its settings to be given first, or left as it was. */
export type HeldAnswer = "on" | "settings" | "left";

/**
 * Asks, as something that came in turned off is pressed for the first time,
 * whether to turn it on: where it goes and what it sends there, whole. Turned
 * on, it is on for everyone and never asked about again. One that has nowhere
 * to send yet leads to its settings, and to someone who may not change it the
 * question says who may.
 */
export async function askHeld(session: Session, pageId: string, things: readonly HeldOnPage[], given: { name?: string; kind?: HeldKind; shown?: HeldShown } = {}): Promise<HeldAnswer> {
  const waiting = things.filter(({ thing }) => thing.state !== "open");
  if (!waiting.length) return "on";
  const kind = given.kind ?? (given.shown === "html" || given.shown === "app" ? given.shown : kindOf(waiting)), named = nameTold(given.name?.trim() || waiting[0].thing.name || "");
  const told = (message: string, detail?: ReactNode) => confirmAction({ message, detail, confirmLabel: text("understood"), cancelLabel: null, icon: <LockIcon size="empty" />, roomy: true });
  if (waiting.some(({ thing }) => thing.state === "gone")) { await told(text("gone")); return "left"; }
  if (waiting.some(({ thing }) => thing.state === "barred")) { await told(text("barred")); return "left"; }
  if (waiting.some(({ mayOpen }) => !mayOpen)) { await told(text("stillOff"), text("whoTurnsOn")); return "left"; }
  if (waiting.some(({ thing }) => thing.state === "blank")) {
    const answer = await confirmAction({ message: text("blank"), detail: text(kind === "automation" ? "automation.blankDetail" : "blankDetail"), confirmLabel: text("openSettings"),
      icon: <LockIcon size="empty" />, roomy: true });
    return answer ? "settings" : "left";
  }
  const others = broughtWindow(waiting[0].bringIn), asked = kind === "frame" ? `frame.${given.shown ?? "screen"}` : kind;
  const answer = await confirmActions({
    message: named && kind !== "frame" ? text(`${asked}.titleNamed`, { name: named }) : text(`${asked}.title`),
    detail: text(`${asked}.detail`), icon: <LockIcon size="empty" />, roomy: true,
    box: waiting.some(({ thing }) => thing.to?.length || thing.sends?.length) ? <HeldLines things={waiting.map(({ thing }) => thing)} /> : undefined,
    actions: [{ value: "on", label: text(kind === "frame" || kind === "html" ? "open" : "turnOn") }, ...(others ? [{ value: "others", label: text("others") }] : [])],
  });
  if (answer === "others") { others?.(); return "left"; }
  if (answer !== "on") return "left";
  try {
    await turnOnPageHeld(session, pageId, waiting.map(({ thing }) => thing.id));
    return "on";
  } catch {
    await told(text("failed"));
    return "left";
  }
}
