import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { askedSentences, readsText } from "./PlatformAppAsks";
import { Named, sentenceWith } from "./PlatformAppNamed";
import type { PlatformAskedBox, PlatformAskedItem, PlatformAskedLine } from "./platformAskedApi";
import reviewStyles from "./AppPackageReviewDialog.module.css";
import own from "./PlatformAppReview.module.css";

/** The names of the ways out that reach anyone, by what the lines of the part say; one that reaches less, or another part, goes by its lines. */
const NAMES: Record<string, (items: readonly PlatformAskedItem[]) => string | false | undefined> = {
  "network.web": () => "network_web",
  "network.webHttp": () => "network_webHttp",
  "network.hooks": () => "network_hooks",
  "network.mail": (items) => items.some((item) => item.address) && "network_mail",
  "network.outside": (items) => items.some((item) => item.key === "*") && "network_outside",
  "network.relay": (items) => items.some((item) => item.setting) && "network_relay",
  "network.sockets": (items) => (items.some((item) => item.mails) ? "network_sockets_mail" : items.some((item) => item.setting) && "network_sockets"),
  "realtime.webrtc": () => "realtime_webrtc",
};

/** What opening a part that has a name of its own lets the app do. */
export function boxName(part: { door: string; lines?: readonly PlatformAskedLine[] }, t: (key: string) => string) {
  const name = NAMES[part.door]?.((part.lines ?? []).flatMap((line) => line.items));
  return name ? t(`apps.platform.box.${name}`) : undefined;
}

/**
 * The boxes of one kind in an app's review. The wide ones are the ways out
 * of the server that reach anyone, in an app Leafen's list didn't review that
 * reads what is in Leafen: each starts empty, and left so is closed while the
 * app is installed all the same. The spare ones are what the app says it goes
 * without, ticked.
 */
export function PlatformAppBoxes({ boxes, kind, reads, reviewed = false, ticked, busy, onTick }: {
  boxes: readonly PlatformAskedBox[];
  kind: PlatformAskedBox["kind"];
  /** What the app reads of Leafen's. */
  reads: readonly string[];
  /** Leafen's list reviewed it. */
  reviewed?: boolean;
  ticked: ReadonlySet<string>;
  busy: boolean;
  onTick(door: string, on: boolean): void;
}) {
  const { t } = useTranslation("serverConsole");
  const of = boxes.filter((box) => box.kind === kind);
  if (!of.length) return null;
  const wide = kind === "wide";
  // An app that reads nothing itself, or that Leafen reviewed, asks for its links with one that does alone.
  const theirs = wide && of.every((box) => box.door === "links") && (reviewed || !reads.length);
  return (
    <section className={own.boxes} data-kind={kind} data-platform-app-review-boxes={kind}>
      <p className={own.boxesLead}>{t(theirs ? "apps.platform.boxLinksLead" : wide ? "apps.platform.boxWideLead" : "apps.platform.boxSpareLead", { names: listed(reads.map((what) => readsText(what, t))) })}</p>
      {of.map((box) => {
        const name = wide ? boxName(box, t) : undefined, links = box.door === "links";
        const lines = links ? [] : box.lines.flatMap((line) => askedSentences(line, t));
        return (
          <label key={box.door} className={reviewStyles.guestLinks} data-platform-app-review-box={box.door}>
            <input type="checkbox" checked={ticked.has(box.door)} disabled={busy} onChange={(event) => onTick(box.door, event.target.checked)} />
            <span>
              {links ? <strong>{sentenceWith((names) => t("apps.platform.box.links", { names }), (box.apps ?? []).map((name) => <Named key={name}>{name}</Named>))}</strong>
                : name ? <strong>{name}</strong> : null}
              {links ? <span>{t("apps.platform.boxLinksNote")}</span> : lines.map((line, at) => <span key={at} className={name ? undefined : own.boxLine}>{line}</span>)}
            </span>
          </label>
        );
      })}
      {wide ? <p className={own.boxesLead}>{t("apps.platform.boxWideEmpty")}</p> : null}
    </section>
  );
}
