import type { PlatformPackageAbout } from "./platformAppsApi";
import type { PlatformAskedItem, PlatformAskedLine } from "./platformAskedApi";
import { askedHeads, type PlatformAskedKind } from "./platformAsks.generated";

// A desktop app carries its own screens, so this window also reviews installs
// on a server older than it, up to Leafen 0.10.2, whose answer has no list of
// what a package asks (internal/platform/asked.go): it says a part of it in
// fields of their own.

/** The address an older server says an app reaches: a socket's at a setting names it. */
type Reach = { url: string; privateNetwork?: boolean; secrets?: string[]; setting?: string };

/** What an older server's answer says a package asks. */
export type PlatformAskedBefore = {
  agent?: { asks?: string[]; does?: string[] } | null;
  notices?: boolean; schedules?: string[]; network?: Reach[]; sockets?: Reach[];
  credentials?: string[]; logins?: string[]; direct?: string[]; webhooks?: string[]; endpoints?: string[]; publicEndpoints?: string[];
  tables?: string[]; events?: string[]; device?: string[]; webrtc?: boolean;
  /** How many people with no account a room of it takes. */
  guests?: number;
};

/**
 * What a package asks, by an older server's answer: the lines it can tell of,
 * under its heads and in its order, an update's marked where it says what the version
 * installed asked. The window says beside them that there may be more
 * (PlatformAppAsks.tsx), as it can't know.
 */
export function asksBefore(about: PlatformPackageAbout & PlatformAskedBefore): PlatformAskedLine[] {
  const { installed, agent } = about;
  const lines: PlatformAskedLine[] = [];
  const line = (kind: PlatformAskedKind, items: PlatformAskedItem[]) => { if (items.length) lines.push({ kind, head: askedHeads[kind], items }); };
  const named = (names: readonly string[] = []) => names.map((name) => ({ key: name, name }));
  const holds = (held: unknown): PlatformAskedItem[] => (held ? [{ key: "it" }] : []);
  const reaches = (which: readonly Reach[] = []) => which.map((reach): PlatformAskedItem => ({
    key: reach.url, name: /^(?:tcp|tls):/u.test(reach.url) ? reach.url.split("://")[1] : reach.url, over: reach.url.split(":")[0], setting: reach.setting, private: reach.privateNetwork, secrets: reach.secrets,
  }));
  line("uses", about.uses.map((use) => {
    const was = installed?.uses?.find((each) => each.service === use.service);
    return { key: use.service, name: use.title, does: use.may, ...(installed && !was ? { change: "new" } : was?.may === "read" && use.may === "change" ? { change: "more" } : {}) };
  }));
  line("agentAsks", named(agent?.asks));
  line("agentDoes", named(agent?.does));
  // An agent part that lets it change nothing.
  line("agentReads", holds(agent && !agent.asks?.length && !agent.does?.length));
  line("notices", holds(about.notices));
  line("schedules", named(about.schedules));
  line("sockets", reaches(about.sockets));
  line("credentials", named(about.credentials));
  line("logins", named(about.logins));
  line("direct", named(about.direct));
  line("webhooks", named(about.webhooks));
  line("endpoints", named(about.endpoints));
  line("publicEndpoints", named(about.publicEndpoints));
  line("tables", named(about.tables));
  line("events", named(about.events));
  line("device", named(about.device));
  line("webrtc", holds(about.webrtc));
  line("guests", about.guests ? [{ key: "it", count: about.guests }] : []);
  line("relay", reaches(about.network).map((reach) => {
    const known = !installed?.network || installed.network.some((was) => was.url === reach.key && !!was.privateNetwork === !!reach.private);
    return known ? reach : { ...reach, change: "new" };
  }));
  line("privateNetwork", holds([...(about.network ?? []), ...(about.sockets ?? [])].some((reach) => reach.privateNetwork)));
  // What it reads could go by its ways out, as the list says it too.
  if (lines.some((each) => each.head === "out" && each.kind !== "webhooks")) {
    line("carries", [...about.uses.map((use) => ({ key: use.service, name: use.title })), ...(about.tables?.length ? [{ key: "tables" }] : [])]);
  }
  // Each of the first heads says where there is nothing of its own.
  for (const [kind, head] of [["noData", "data"], ["noOutside", "out"], ["noGuests", "guests"]] as const) line(kind, holds(!lines.some((each) => each.head === head)));
  const order = Object.keys(askedHeads);
  return lines.sort((one, other) => order.indexOf(one.kind) - order.indexOf(other.kind));
}
