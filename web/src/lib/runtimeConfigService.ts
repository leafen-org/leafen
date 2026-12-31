import { api } from "@/api";
import { outsideAddress } from "./addressReach";
import { isServerUnreachable } from "./serverReach";
import { DEFAULT_LEGAL_LINKS, type LegalLinks } from "./legalLinks";
import { DISABLED_MAP_TILES, normalizeMapConfig } from "./mapTileConfig";
import { publishedAddressFault, serverOrigin, serverScopedName, setEarlierAddresses, setLinkedAddresses, setPublishedAddress } from "./serverOrigin";
import { isPackagedClient } from "./packagedOrigins";
import { setPagesAddressesRead } from "./pagesAddressSpace.mjs";
import { serverStandingOf } from "../../../shared-web/src/serverStanding";
import {
  runtimeEmailRecoveryAvailable,
  type PublicRuntimeConfig,
  type RuntimeConfigTransport,
} from "./runtimeConfigContract";
import {
  productErrorReceiptPresentation,
  type ProductErrorPresentation,
} from "./productErrorPresentation";

export type RuntimeConfigLoadResult = {
  config: PublicRuntimeConfig;
  degradation: ProductErrorPresentation | null;
  /** The server didn't answer: the config is the last one read, or the safe defaults. */
  unreachable?: boolean;
};

// The last config read is kept, so a start while the server can't be
// reached keeps the server's settings rather than the safe defaults
// (2026-10-16: an offline reload showed a failure about them instead).
// A packaged app keeps each server's apart.
const RUNTIME_CONFIG_KEPT_KEY = "leafen:runtime-config";

/** The settings the active server last said here; null where none were kept. */
export function keptRuntimeConfig(): PublicRuntimeConfig | null {
  try {
    const raw = window.localStorage.getItem(serverScopedName(RUNTIME_CONFIG_KEPT_KEY));
    return raw ? normalizeRuntimeConfig(JSON.parse(raw)) : null;
  } catch {
    return null;
  }
}

function keepRuntimeConfig(config: PublicRuntimeConfig) {
  try {
    window.localStorage.setItem(serverScopedName(RUNTIME_CONFIG_KEPT_KEY), JSON.stringify(config));
  } catch {
    // A browser that keeps nothing reads the config again next time.
  }
}

function normalizeLegalLinks(value: unknown): LegalLinks {
  const record = value && typeof value === "object" ? value as Record<string, unknown> : {};
  const safeUrl = (candidate: unknown, fallback: string) => {
    if (typeof candidate !== "string") return fallback;
    try {
      const url = new URL(candidate);
      // Only an https address anyone opens, not this computer's or its
      // network's, as the one table judges it (lib/addressReach.ts).
      if (!outsideAddress(url.toString()) || url.username || url.password) return fallback;
      return url.toString();
    } catch {
      return fallback;
    }
  };
  return {
    sourceUrl: safeUrl(record.sourceUrl, DEFAULT_LEGAL_LINKS.sourceUrl),
  };
}

function fallbackRuntimeConfig(): PublicRuntimeConfig {
  return {
    allowAnonymousBootstrap: false,
    oauthProviders: [],
    notionOAuthConfigured: false,
    signupClosed: false,
    signupContact: "",
    serverName: "",
    serverAlias: "",
    emailRecoveryAvailable: false,
    appHostname: "",
    publicAddress: "",
    appPlatform: false,
    appWorkers: "none",
    appPlatformMissing: "",
    legal: DEFAULT_LEGAL_LINKS,
    map: DISABLED_MAP_TILES,
    githubSupportLine: false,
    unsplashCoverEnabled: false,
    placeSearchEnabled: false,
  };
}

/** Services' names as the server answers them, kept to the shape a name has. */
function serviceNames(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((name): name is string => typeof name === "string" && /^[a-z][a-z0-9-]{0,31}$/u.test(name)).slice(0, 32) : [];
}

function normalizeRuntimeConfig(value: unknown): PublicRuntimeConfig {
  const record = value && typeof value === "object" ? value as Record<string, unknown> : {};
  const standing = serverStandingOf(record);
  return {
    allowAnonymousBootstrap: record.allowAnonymousBootstrap === true,
    oauthProviders: Array.isArray(record.oauthProviders)
      ? Array.from(new Set(record.oauthProviders
          .filter((provider): provider is string => typeof provider === "string")
          .map((provider) => provider.trim())
          .filter((provider) => /^[a-z][a-z0-9_-]{0,31}$/.test(provider))))
      : [],
    notionOAuthConfigured: record.notionOAuthConfigured === true,
    // Where sign-up is closed, and whom its administrator names to ask.
    signupClosed: record.signupClosed === true,
    signupContact: typeof record.signupContact === "string" ? record.signupContact.slice(0, 300) : "",
    // The server's name and alias, which the app shows where it meets more than one server.
    serverName: typeof record.serverName === "string" ? record.serverName.slice(0, 40) : "",
    serverAlias: typeof record.serverAlias === "string" && /^[a-z]{1,30}$/u.test(record.serverAlias) ? record.serverAlias : "",
    // Its code, which names Leafen's entry in an agent's settings with its name (lib/agentEntryNames.ts).
    serverCode: typeof record.serverCode === "string" && /^[a-z]{3}$/u.test(record.serverCode) ? record.serverCode : "",
    unsplashCoverEnabled: record.unsplashCoverEnabled === true,
    placeSearchEnabled: record.placeSearchEnabled === true,
    emailRecoveryAvailable: runtimeEmailRecoveryAvailable(record),
    // An organization signs in with SAML by a verified domain (CompanySignIn.tsx).
    companySignIn: record.companySignIn === true,
    // One that takes nothing else has no button of its own but that one, which then comes first (SignInWays.tsx).
    companySSOOnly: record.companySSOOnly === true,
    appHostname: typeof record.appHostname === "string"
      ? record.appHostname.trim().toLowerCase()
      : "",
    // The server's public address — written, or a running tunnel's.
    publicAddress: typeof record.publicAddress === "string" && /^https?:\/\/[^/\s]+$/u.test(record.publicAddress)
      ? record.publicAddress : "",
    publicAddressUnreached: record.publicAddressUnreached === true,
    // What the server found at the one chosen in its settings (publishedAddressFault).
    publicAddressCheck: typeof record.publicAddressCheck === "string" ? record.publicAddressCheck : "",
    // Earlier addresses that forward to this server now (2026-10-20).
    earlierAddresses: Array.isArray(record.earlierAddresses)
      ? record.earlierAddresses.filter((address): address is string => typeof address === "string" && /^https?:\/\/[^/\s]+$/u.test(address)).slice(0, 16)
      : [],
    // Other addresses a link may name it by: quick tunnels' it had, 127.0.0.1 at its port (server_own_origins.go).
    linkedAddresses: Array.isArray(record.linkedAddresses)
      ? record.linkedAddresses.filter((address): address is string => typeof address === "string" && /^https?:\/\/[^/\s]+$/u.test(address)).slice(0, 24)
      : [],
    appPlatform: record.appPlatform === true,
    appWorkers: record.appWorkers === "process" ? record.appWorkers : "none",
    // Why a build has no app platform, which its screens say where apps would be.
    appPlatformMissing: record.appPlatformMissing === "store" ? record.appPlatformMissing : "",
    // A server whose data moved to another one, and where it went; a paired
    // primary that can't reach its backup place, and a standby's primary — read
    // as every app's screens read them (shared-web/src/serverStanding.ts).
    serverMoved: standing.moved,
    movedTo: standing.movedTo,
    serverPaused: standing.paused,
    ...(standing.handingOver ? { serverHandingOver: true } : {}),
    standbyOf: standing.standbyOf,
    // Apps are tried on it, which every page of it says (shared-web/src/triesMark.ts).
    ...(record.triesApps === true ? { triesApps: true } : {}),
    // The other server of its standby pair, where a client looks once it stops answering.
    pairAddress: typeof record.pairAddress === "string" && /^https?:\/\/[^/\s]+$/u.test(record.pairAddress) ? record.pairAddress : "",
    // A standby follows it, which may take its data over (lib/answeredLately.ts).
    ...(record.standbyFollows === true ? { standbyFollows: true } : {}),
    // The hosting platform it runs on, whose computer it is (the agent window leaves out an agent on it).
    ...(record.hostingPlatform === "railway" ? { hostingPlatform: record.hostingPlatform } : {}),
    legal: normalizeLegalLinks(record.legal),
    map: normalizeMapConfig(record.map),
    // The administrators' praise card on the start screen, unless the server turned it off.
    githubSupportLine: record.githubSupportLine === true,
    // The services beside the documents that answer now (lib/serverServices.ts).
    services: serviceNames(record.services),
    // Those its administrators turned off (lib/serverServices.ts).
    servicesOff: serviceNames(record.servicesOff),
    // Those whose data didn't open as the server started (lib/serverServices.ts).
    servicesInMaintenance: serviceNames(record.servicesInMaintenance),
    // Where its pages start (lib/pagesEntrance.ts); a server that doesn't say opens them at its root.
    ...(typeof record.pagesEntrance === "string" && /^\/[a-z][a-z-]{0,31}$/u.test(record.pagesEntrance) ? { pagesEntrance: record.pagesEntrance } : {}),
    // That it reads the pages' addresses under that entrance (lib/pagesAddressSpace.mjs); one that doesn't say, the root's alone.
    ...(record.pagesAddressSpace === true ? { pagesAddressSpace: true } : {}),
    // That it makes sub-pages pasted or cut on its own (lib/pagesToCome.ts); one that doesn't say leaves them to the page.
    ...(record.pagesToCome === true ? { pagesToCome: true } : {}),
  };
}

// Whether the server the app is signed in to reads the pages' addresses
// under /pages/, as its settings last said, and which server said it. The
// desktop and phone apps' links are for it, and one a release older reads
// there a page's ID alone: their links to it are in the root's form
// (pagesAddressSpace.mjs). Until it has answered they are under /pages/, as
// every server of their own release reads them; the screens a server serves
// are its own, and their links are always under /pages/.
let pagesAddressesRead: { server: string; reads: boolean } | null = null;
function notePagesAddresses(config: PublicRuntimeConfig) {
  pagesAddressesRead = { server: serverOrigin(), reads: config.pagesAddressSpace === true };
}
setPagesAddressesRead(() => !isPackagedClient() || !pagesAddressesRead
  || pagesAddressesRead.server !== serverOrigin() || pagesAddressesRead.reads);

export const apiRuntimeConfigTransport: RuntimeConfigTransport = () => api.runtimeConfig();

export function createRuntimeConfigLoader(transport: RuntimeConfigTransport, server: () => string = serverOrigin) {
  let runtimeConfigPromise: Promise<PublicRuntimeConfig> | null = null;
  let readFrom = "";
  let askedAt = 0;
  // The settings last read, and from which server: what a screen drawing as it first renders takes at once.
  let loaded: { from: string; config: PublicRuntimeConfig } | null = null;
  const load = (): Promise<PublicRuntimeConfig> => {
    // The settings are the active server's: a packaged app picks its server
    // after its page starts, and settings read before (the phone's own
    // engine's, 2026-10-26: sign-up open on a server that had closed it) or
    // from the server it left are read again from this one.
    const from = server();
    if (runtimeConfigPromise && readFrom !== from) runtimeConfigPromise = null;
    if (!runtimeConfigPromise) {
      readFrom = from;
      askedAt = Date.now();
      runtimeConfigPromise = transport()
        .then(normalizeRuntimeConfig)
        .then((config) => {
          if (server() !== from) return load();
          loaded = { from, config };
          if (config.triesApps) void import("../../../shared-web/src/triesMark").then(({ markTries }) => markTries(config)).catch(() => undefined);
          setPublishedAddress(config.publicAddress ?? "", publishedAddressFault(config));
          setEarlierAddresses(config.earlierAddresses ?? []);
          setLinkedAddresses(config.linkedAddresses ?? []);
          notePagesAddresses(config);
          keepRuntimeConfig(config);
          return config;
        })
        .catch((error) => {
          if (runtimeConfigPromise === pending) runtimeConfigPromise = null;
          throw error;
        });
      const pending = runtimeConfigPromise;
    }
    return runtimeConfigPromise;
  };
  // `refresh` reads them anew; `{ within }` anew unless they were asked less
  // than that many ms ago, as a start's own read is (2026-11-13: the server
  // pair's first look read them again 300 ms after the start had).
  const read = async (refresh: boolean | { within: number } = false) => {
    if (refresh === true || (typeof refresh === "object" && Date.now() - askedAt >= refresh.within)) runtimeConfigPromise = null;
    try {
      return { config: await load(), degradation: null } satisfies RuntimeConfigLoadResult;
    } catch (error) {
      // An unreachable server is an ordinary state, not a failure to show:
      // the settings last read stand in and are read again once it answers.
      if (isServerUnreachable(error)) {
        const kept = keptRuntimeConfig();
        if (kept) {
          setPublishedAddress(kept.publicAddress ?? "", publishedAddressFault(kept));
          setEarlierAddresses(kept.earlierAddresses ?? []);
          setLinkedAddresses(kept.linkedAddresses ?? []);
          notePagesAddresses(kept);
        }
        return { config: kept ?? fallbackRuntimeConfig(), degradation: null, unreachable: true } satisfies RuntimeConfigLoadResult;
      }
      return {
        config: fallbackRuntimeConfig(),
        degradation: productErrorReceiptPresentation(error, "runtimeConfig.read"),
      } satisfies RuntimeConfigLoadResult;
    }
  };
  /** The settings the active server last answered, at once; null before it has. */
  const loadedNow = () => (loaded && loaded.from === server() ? loaded.config : null);
  return Object.assign(read, { loaded: loadedNow });
}

export const fetchRuntimeConfig = createRuntimeConfigLoader(apiRuntimeConfigTransport);

/**
 * Whether the active server makes the pages a paste puts in a body before
 * they are there (lib/pagesToCome.ts). A browser's page is its server's own;
 * an app's window may be signed in to an earlier release, whose settings
 * don't say so.
 */
export function serverMakesPagesToCome() {
  return !isPackagedClient() || (fetchRuntimeConfig.loaded() ?? keptRuntimeConfig())?.pagesToCome === true;
}

const runtimeConfigListeners = new Set<(config: PublicRuntimeConfig) => void>();
let refreshGeneration = 0;
export function subscribeRuntimeConfig(listener: (config: PublicRuntimeConfig) => void) {
  runtimeConfigListeners.add(listener);
  return () => { runtimeConfigListeners.delete(listener); };
}
/** Reads them anew and tells who follows them; `within` ms of another's asking for them, by its answer. */
export async function refreshRuntimeConfig(within = 0) {
  const generation = ++refreshGeneration;
  const result = await fetchRuntimeConfig(within ? { within } : true);
  if (generation === refreshGeneration) {
    for (const listener of runtimeConfigListeners) listener(result.config);
  }
  return result;
}
