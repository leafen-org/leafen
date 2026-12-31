import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { askedSentences, readsText } from "./PlatformAppAsks";
import { Named, sentenceWith } from "./PlatformAppNamed";
import type { PlatformAskedBox, PlatformAskedItem, PlatformAskedLine } from "./platformAskedApi";
import reviewStyles from "./AppPackageReviewDialog.module.css";
import own from "./PlatformAppReview.module.css";

/** The names of the accesses and of the ways out that reach anyone, by what the lines of the part say; one that reaches less, or another part, goes by its lines. */
const NAMES: Record<string, (items: readonly PlatformAskedItem[]) => string | false | undefined> = {
  "uses.pages": () => "uses_pages",
  "uses.pages.change": () => "uses_pages_change",
  "uses.messenger": (items) => (items.some((item) => item.does === "change") ? "uses_messenger_change" : "uses_messenger"),
  "uses.drive": (items) => (items.some((item) => item.does === "change") ? "uses_drive_change" : "uses_drive"),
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

/** The lines under a part's name: none where the name says it all. */
export const boxLines = (part: { door: string; lines?: readonly PlatformAskedLine[] }) => (part.door.startsWith("uses.") && part.door !== "uses.apps" ? [] : part.lines ?? []);

/** The parts that come to nothing without another, each by that one: changing pages reads them, and people's addresses go by the relay (internal/platform/doors_within.go). */
const WITHIN: Record<string, string> = { "uses.pages.change": "uses.pages", "network.emails": "network.relay" };

/** The boxes as a press leaves them: a part is on with the one it is within, and off with it. */
export function pressedBoxes(ticked: ReadonlySet<string>, door: string, on: boolean): ReadonlySet<string> {
  const now = new Set(ticked);
  if (on) now.add(door);
  else now.delete(door);
  if (on && WITHIN[door]) now.add(WITHIN[door]);
  if (!on) for (const [within, around] of Object.entries(WITHIN)) if (around === door) now.delete(within);
  return now;
}

/**
 * The boxes of one kind in an app's review. The access ones are what an app
 * Leafen's list didn't review asks to reach, one for each: ticked where it has
 * no way out of the server, so that one press installs it, and empty where it
 * has one. The wide ones are the ways out that reach anyone: each starts empty,
 * and left so is closed while the app is installed all the same. The spare ones
 * are what the app says it goes without, ticked.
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
  const wide = kind === "wide", access = kind === "access";
  // One that starts empty is of an app that sends out.
  const sends = access && of.some((box) => !box.ticked), beside = boxes.some((box) => box.kind === "access");
  // An app that reads nothing itself, or that Leafen reviewed, asks for its links with one that does alone.
  const linked = wide && of.every((box) => box.door === "links"), theirs = linked && (reviewed || !reads.length);
  const lead = linked && !theirs ? "boxLinksOnly" : access ? (sends ? "boxAccessSends" : "boxAccessLead") : theirs ? "boxLinksLead" : !wide ? "boxSpareLead" : beside || !reads.length ? "boxWideOnly" : "boxWideLead";
  return (
    <section className={own.boxes} data-kind={kind} data-starts={of.every((box) => box.ticked) ? "ticked" : "empty"} data-platform-app-review-boxes={kind}>
      <p className={own.boxesLead}>{t(`apps.platform.${lead}`, { names: listed(reads.map((what) => readsText(what, t))) })}</p>
      {of.map((box) => {
        const name = kind === "spare" ? undefined : boxName(box, t), links = box.door === "links";
        const lines = links ? [] : boxLines(box).flatMap((line) => askedSentences(line, t));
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
      {wide || sends && !boxes.some((box) => box.kind === "wide") ? <p className={own.boxesLead}>{t("apps.platform.boxWideEmpty")}</p> : null}
    </section>
  );
}
