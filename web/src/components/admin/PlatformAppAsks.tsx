import { Fragment, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { formatFileSize } from "@/components/database/files";
import { listed, noted } from "@/lib/sentenceGap";
import { ItemMarks } from "./PlatformAppChange";
import { actionText, PlatformAppLinksReview } from "./PlatformAppLinks";
import { Named, sentenceWith } from "./PlatformAppNamed";
import { PlatformAppUses, platformUseText } from "./PlatformAppUses";
import type { PlatformReviewedLink, PlatformUseNamed } from "./platformAppsApi";
import type { PlatformAskedItem, PlatformAskedLine } from "./platformAskedApi";
import { askedHeads, type PlatformAskedHead, type PlatformAskedKind } from "./platformAsks.generated";
import { seen } from "../../../../shared-web/src/askedWords";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppReview.module.css";

type Translate = (key: string, values?: Record<string, unknown>) => string;

/** What an app asks, as its review has it: its lines, and the services it uses and the actions of other apps in full. */
export type PlatformAsked = {
  /** The id of the app reviewed. */
  id: string;
  asks: readonly PlatformAskedLine[];
  uses: readonly PlatformUseNamed[];
  /** None for an app installed: its details have them, each to let or cut off, and here they are only named. */
  links?: readonly PlatformReviewedLink[];
};

/** How many names a line of the review's head says; the details say them all. */
const FEW = 3;
type Say = { t: Translate; few: boolean };
type Words = (items: readonly PlatformAskedItem[], say: Say) => ReactNode[];

/** A line that is one sentence, whatever its app. */
const whole = (text: (item: PlatformAskedItem, t: Translate) => string): Words => (items, { t }) =>
  items.map((item) => <Fragment key={item.key}>{text(item, t)}<ItemMarks item={item} /></Fragment>);

/** A line that names its items: the first few of them in the review's head. `name` says one, else its own name set apart. */
const naming = (key: string, { value = "names", name }: { value?: "names" | "detail"; name?: (item: PlatformAskedItem, t: Translate, few: boolean) => ReactNode } = {}): Words => (items, { t, few }) => {
  if (!items.length) return [];
  // "One more" takes the room its name does.
  const some = few && items.length > FEW + 1 ? items.slice(0, FEW) : items;
  const nodes = some.map((item) => (
    <Fragment key={item.key}>
      {name ? name(item, t, few) : <Named>{item.name ?? item.key}</Named>}
      {item.note ? noted("", t(`apps.platform.itemNote.${item.note}`, { defaultValue: "" })) : null}
      <ItemMarks item={item} />
    </Fragment>
  ));
  if (some.length < items.length) nodes.push(<Fragment key="more">{t("apps.platform.askMoreNames", { number: items.length - some.length })}</Fragment>);
  return [sentenceWith((at) => t(key, { [value]: at }), nodes)];
};

/** How a connection goes, "tls", "https" or "tcp", in the reader's words. */
export const overText = (over: string | undefined, t: Translate) => t(over === "tcp" ? "apps.platform.overPlain" : "apps.platform.overEncrypted");

/** An action by its name, with what it does where the server says it: opened to other apps, or one of an agent's that can't be undone. */
const actionSaid = (item: PlatformAskedItem, t: Translate) =>
  sentenceWith((name) => actionText(name, item.does === "managers" ? undefined : item.does, t), [<Named key="name">{item.name ?? item.key}</Named>]);

/** An address with what goes there, which the review's head leaves to the details. */
function address(item: PlatformAskedItem, t: Translate, few: boolean): ReactNode {
  const carried = [...(item.secrets ?? []), ...(item.carries ?? [])];
  const web = !item.over || /^https?$/u.test(item.over);
  const notes: ReactNode[] = [
    ...(web || item.setting ? [] : [overText(item.over, t)]),
    ...(item.private ? [t("apps.platform.privateNetwork")] : []),
    ...(item.mails ? [t("apps.platform.mailsAnyone")] : []),
    ...(carried.length && !few ? [sentenceWith((names) => t("apps.platform.reviewSecrets", { names }), carried.map((name) => <Named key={name}>{name}</Named>))] : []),
  ];
  return (
    <>
      {item.setting ? sentenceWith((name) => t(web ? "apps.platform.relayAtSetting" : "apps.platform.socketAtSetting", { name, kind: overText(item.over, t) }), [<Named key="setting">{item.setting}</Named>]) : <Named>{item.name ?? item.key}</Named>}
      {notes.map((note, at) => <Fragment key={at}>{" · "}{note}</Fragment>)}
    </>
  );
}

const days = (item: PlatformAskedItem, t: Translate) => (item.count ? t("apps.platform.reviewKept", { count: item.count }) : t("apps.platform.reviewKeptForever"));

/** The lines, by kind: a kind the server has and this doesn't stops the type check. */
const WORDS: Record<PlatformAskedKind, Words> = {
  details: whole((_, t) => t("apps.platform.reviewDetails")),
  noData: whole((_, t) => t("apps.platform.askNoData")),
  uses: naming("apps.platform.askUses", { name: (item, t) => platformUseText({ service: item.key, may: item.does === "change" ? "change" : "read", title: item.name }, t) }),
  links: naming("apps.platform.askLinks"),
  units: whole((_, t) => t("apps.platform.reviewUnits")),
  peopleByEmail: whole((_, t) => t("apps.platform.askPeopleByEmail")),
  tables: naming("apps.platform.reviewTables"),
  events: naming("apps.platform.reviewEvents"),
  follows: naming("apps.platform.reviewFollows"),
  driveFiles: (items, say) => naming(items[0]?.does === "change" ? "apps.permission.fileEditor" : "apps.permission.fileOpener", { value: "detail" })(items, say),
  driveMakes: naming("apps.platform.reviewDriveMakes"),
  sharedDrives: whole((_, t) => t("apps.platform.reviewSharedDrives")),
  noOutside: whole((_, t) => t("apps.platform.askNoOutside")),
  standsOpen: naming("apps.platform.askStandsOpen", { name: (item, t) => t(`apps.platform.standsOpenAt.${item.key}`, { defaultValue: item.name ?? item.key }) }),
  webrtc: whole((_, t) => t("apps.platform.reviewWebRTC")),
  web: whole((_, t) => t("apps.platform.reviewWeb")),
  webHttp: whole((_, t) => t("apps.platform.reviewWebHttp")),
  hooks: naming("apps.platform.askHooks"),
  mail: whole((item, t) => t(item.address ? "apps.platform.reviewMailAnyone" : "apps.platform.reviewMailPeople")),
  outsidePages: (items, say) => (items[0]?.key === "*" ? whole((_, t) => t("apps.platform.reviewOutsideAnywhere")) : naming("apps.platform.reviewOutsidePages"))(items, say),
  privateNetwork: whole((_, t) => t("apps.platform.privateNetworkNote")),
  relay: naming("apps.platform.askRelay", { name: address }),
  emails: naming("apps.platform.askEmails", { name: address }),
  addresses: naming("apps.platform.askAddresses", { name: (item, t) => (
    <><Named>{item.name ?? item.key}</Named>{item.may?.length ? noted("", listed(item.may.map((each) => t(`apps.platform.addresses.may.${each}`, { defaultValue: each })))) : null}</>
  ) }),
  sockets: naming("apps.platform.askSockets", { name: address }),
  direct: naming("apps.platform.reviewDirect", { name: (item, t) => (
    <><Named>{item.name ?? item.key}</Named>{item.kinds?.length ? noted("", listed(item.kinds.map((kind) => t(`apps.directKind.${kind}`, { defaultValue: kind })))) : null}</>
  ) }),
  logins: naming("apps.platform.reviewLogins", { name: (item, t, few) => {
    const notes = [...(item.host ? [seen(item.host)] : []), ...(item.trades ? [t("apps.platform.loginTrades", { host: seen(item.trades) })] : []), ...(item.forApp ? [t("apps.platform.loginForApp")] : []),
      ...(item.scopes?.length && !few ? [t("apps.platform.loginScopes", { names: listed(item.scopes.map(seen)) })] : [])];
    return <><Named>{item.name ?? item.key}</Named>{notes.length ? noted("", listed(notes)) : null}</>;
  } }),
  carriedLogins: naming("apps.platform.reviewCarriedLogins", { name: (item, t, few) => {
    const notes: ReactNode[] = [...(item.host ? [seen(item.host)] : []), ...(item.trades ? [t("apps.platform.loginTrades", { host: seen(item.trades) })] : []),
      ...(item.client && !few ? [t("apps.platform.loginClient", { id: seen(item.client) })] : [])];
    const same = item.same?.length ? sentenceWith((names) => t("apps.platform.loginSame", { names }), item.same.map((name) => <Named key={name}>{name}</Named>)) : null;
    return (
      <>
        <Named>{item.name ?? item.key}</Named>
        {[...notes, ...(same ? [same] : [])].map((note, at) => <Fragment key={at}>{" · "}{note}</Fragment>)}
      </>
    );
  } }),
  accounts: naming("apps.platform.reviewAccounts"),
  credentials: naming("apps.platform.reviewCredentials"),
  webhooks: naming("apps.platform.reviewWebhooks"),
  endpoints: naming("apps.platform.reviewEndpoints"),
  through: naming("apps.platform.askThrough"),
  carries: naming("apps.platform.askCarries", { name: (item, t) => readsText(item.key, t, item.name) }),
  noGuests: whole((_, t) => t("apps.platform.askNoGuests")),
  guestActions: (items, say) => [
    ...naming("apps.platform.reviewGuestsAnyone")(items.filter((item) => item.address), say),
    ...naming("apps.platform.reviewGuestsLinked")(items.filter((item) => !item.address), say),
  ],
  guestFiles: whole((item, t) => t("apps.platform.reviewGuestFiles", { size: megabytes(item.count), total: megabytes(item.given) })),
  guestMail: whole((_, t) => t("apps.platform.askGuestMail")),
  guestReaches: naming("apps.platform.askGuestReaches", { name: address }),
  guests: whole((item, t) => t(item.address ? "apps.platform.reviewGuestsAddress" : "apps.platform.reviewGuests", { count: item.count })),
  publicEndpoints: naming("apps.platform.reviewPublicEndpoints"),
  imagesAnywhere: naming("apps.platform.reviewImagesAnywhere"),
  frames: naming("apps.platform.reviewFrames"),
  files: whole((item, t) => t(item.does === "managers" ? "apps.platform.reviewFilesManaged" : "apps.platform.reviewFiles")),
  plugins: whole((_, t) => t("apps.platform.reviewPlugins")),
  device: naming("apps.platform.reviewDevice", { name: (item, t) => t(`apps.platform.device.${item.key}`, { defaultValue: item.key }) }),
  agentDoes: naming("apps.platform.askAgentDoes", { name: actionSaid }),
  agentAsks: naming("apps.platform.askAgentAsks", { name: actionSaid }),
  // An older server says only that agents change nothing in it, naming no action.
  agentReads: (items, say) => (items.every((item) => item.name) ? naming("apps.platform.askAgentReads") : whole((_, t) => t("apps.platform.agentReads")))(items, say),
  notices: whole((_, t) => t("apps.platform.sendsNotices")),
  opens: naming("apps.platform.links.opens", { name: actionSaid }),
  called: naming("apps.platform.askCalled"),
  blocks: naming("apps.platform.reviewBlocks"),
  sidePanel: whole((_, t) => t("apps.platform.reviewSidePanel")),
  slashItems: naming("apps.permission.slashItem", { value: "detail" }),
  menuActions: naming("apps.permission.menuAction", { value: "detail" }),
  propertyEditors: naming("apps.permission.propertyEditor", { value: "detail" }),
  schedules: naming("apps.platform.askSchedules"),
  jobs: naming("apps.platform.askJobs"),
  longRunning: whole((_, t) => t("apps.platform.reviewLongRunning")),
  roomLoop: whole((_, t) => t("apps.platform.reviewRoomLoop")),
  rooms: whole((item, t) => t("apps.permission.realtime", { count: item.count, detail: item.count })),
  kept: whole(days),
  memory: whole(({ count: asks = 0, given = 0 }, t) => t(given < asks ? "apps.platform.reviewMemoryLess" : "apps.platform.reviewMemory", { asks, given })),
  timeout: whole((item, t) => t("apps.platform.reviewTimeout", { count: item.count })),
  storage: whole((item, t) => t("apps.permission.storage", { detail: formatFileSize(item.count ?? 0) })),
};

const megabytes = (count = 0) => formatFileSize(count * 1024 * 1024);

/** A thing of Leafen's an app reads, in the reader's words. */
export const readsText = (what: string, t: Translate, said = what) =>
  t(what === "units" || what === "tables" || what === "apps" ? `apps.platform.readsWhat.${what}` : `apps.platform.services.${what}`, { defaultValue: said });

/**
 * A line of the list in the reader's words, each a sentence. A desktop app
 * older than its server, or a page left open as the server took a newer
 * version, has no words of its own for what that one tells of besides: the
 * line reads as the server says it, rather than not at all.
 */
export function askedSentences(line: PlatformAskedLine, t: Translate, few = false): ReactNode[] {
  return WORDS[line.kind]?.(line.items, { t, few }) ?? (line.said ?? []).map((sentence) => <span key={sentence} dir="auto">{seen(sentence)}</span>);
}

/** The head a line is told under: a newer server's says it, for a kind this doesn't have. */
export const headOf = (line: PlatformAskedLine): PlatformAskedHead => line.head ?? askedHeads[line.kind] ?? "";

/** The heads, in the order they are read. */
export const HEADS: readonly PlatformAskedHead[] = ["data", "out", "guests", "files", "more"];

/**
 * All an app on the app platform asks before it is installed or updated, line
 * by line in the server's order under its heads: what it reads in Leafen, what
 * goes out, who comes in with no account, its files, and the rest. An update
 * marks what it asks anew; what stays off, or waits for a box, says so.
 */
export function PlatformAppAsks(asked: PlatformAsked) {
  const { t } = useTranslation("serverConsole");
  return [...HEADS, "" as const].map((head) => {
    const lines = asked.asks.filter((line) => headOf(line) === head);
    if (!lines.length) return null;
    return (
      <section key={head || "rest"} className={own.group} data-platform-app-asks={head || "rest"}>
        <h3 className={styles.permissionGroupTitle}>{t(head ? `apps.platform.askHead.${head}` : "apps.platform.askHead.rest")}</h3>
        <ul className={styles.permissions}>
          {lines.flatMap((line) => line.kind === "uses" ? [<PlatformAppUses key="uses" uses={asked.uses.filter((use) => !use.app)} items={line.items} marks={(item) => <ItemMarks item={item} />} />]
            : asked.links && (line.kind === "links" || line.kind === "called") ? [<PlatformAppLinksReview key={line.kind} appId={asked.id} calls={line.kind === "links"} links={asked.links} items={line.items} />]
              : askedSentences(line, t).map((each, index) => <li key={`${line.kind}-${index}`} data-platform-app-review-ask={line.kind}>{each}</li>))}
        </ul>
      </section>
    );
  });
}
