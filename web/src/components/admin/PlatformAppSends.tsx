import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { readsText } from "./PlatformAppAsks";
import { Named, sentenceWith } from "./PlatformAppNamed";
import type { PlatformAskedKind } from "./platformAsks.generated";
import type { PlatformAskedItem, PlatformAskedLine } from "./platformAskedApi";
import own from "./PlatformAppReview.module.css";

/** The ways out that lead to places a line names, those that lead to anyone, and those to people or programs outside no line names. */
const PLACED: readonly PlatformAskedKind[] = ["relay", "direct", "sockets", "logins", "carriedLogins", "outsidePages"];
const ANYWHERE: readonly PlatformAskedKind[] = ["web", "webHttp", "hooks", "webrtc", "addresses", "through"];
const ELSEWHERE: readonly PlatformAskedKind[] = ["mail", "endpoints", "publicEndpoints"];

/** What each part lets an app read of Leafen's, as the review names it. */
const READS: Record<string, string> = { "uses.pages": "pages", "uses.messenger": "messenger", "uses.drive": "drive", "uses.apps": "apps", tables: "tables", units: "units" };

/** What the parts that are on let an app read. */
export const readsOfDoors = (doors: readonly string[]) => doors.flatMap((door) => (READS[door] ? [READS[door]] : []));

const place = (item: PlatformAskedItem) => {
  try {
    return new URL(item.name ?? item.key).host || (item.name ?? item.key);
  } catch {
    return item.host ?? item.name ?? item.key;
  }
};

/** Whether a line tells of a way out that reaches anyone. */
export const reachesAnyone = (line: Pick<PlatformAskedLine, "kind" | "items">) => ANYWHERE.includes(line.kind) || (line.kind === "mail" && line.items.some((item) => item.address))
  || (PLACED.includes(line.kind) && line.items.some((item) => item.key === "*" || item.setting || item.mails));

/** Where the ways out these lines tell of lead: to anyone, to the places named, or elsewhere outside. */
function goesTo(lines: readonly PlatformAskedLine[]) {
  const on = lines.map((line) => ({ ...line, items: line.items.filter((item) => item.stands !== "shut") })).filter((line) => line.items.length);
  return { anyone: on.some(reachesAnyone), places: [...new Set(on.filter((line) => PLACED.includes(line.kind)).flatMap((line) => line.items.map(place)))],
    elsewhere: on.some((line) => ELSEWHERE.includes(line.kind)) };
}

/**
 * Says, as large as the boxes above it, that an app may send what it reads in
 * Leafen out of the server: where both the reading and a way out are on, by
 * what they are. It asks nothing.
 */
export function PlatformAppSends({ reads, lines, besides = false }: {
  /** What it reads of Leafen's with what is on. */
  reads: readonly string[];
  /** The lines of the ways out that are on. */
  lines: readonly PlatformAskedLine[];
  /** It could go by what no line here tells of: people with no account it takes, or another app it works with. */
  besides?: boolean;
}) {
  const { t } = useTranslation("serverConsole");
  const { anyone, places, elsewhere: other } = goesTo(lines), elsewhere = other || besides;
  if (!reads.length || !(anyone || places.length || elsewhere)) return null;
  const what = listed(reads.map((each) => readsText(each, t)));
  return (
    <p className={own.sends} role="status" data-platform-app-sends={anyone ? "anyone" : places.length ? "places" : "elsewhere"}>
      {anyone || !places.length ? t(anyone ? "apps.platform.sendsAnywhere" : "apps.platform.sendsOutside", { reads: what })
        : sentenceWith((names) => t(elsewhere ? "apps.platform.sendsToAndBeside" : "apps.platform.sendsTo", { reads: what, names }), places.map((name) => <Named key={name}>{name}</Named>))}
    </p>
  );
}
