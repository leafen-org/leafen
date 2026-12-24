import type { TFunction } from "i18next";
import { serverComputerContext } from "@/lib/serverComputer";
import { asName } from "../../../../shared-web/src/countedWords";

/**
 * What an own domain's DNS record and port forward take, as the server
 * measured them (internal/app/server_address_own_domain.go, the reach's
 * ownDomain): the router's own outside address tells one router from a
 * modem in front (double NAT) or the carrier's shared address (CGNAT).
 */
export type OwnDomainFacts = {
  domain?: string;
  publicIPv4?: string;
  ipv6?: string;
  /** This computer's address on its network; none in a container (the host's is the one). */
  localIPv4?: string;
  routerExternalIP?: string;
  router: "public" | "double" | "carrier" | "differs" | "unknown";
  /** This computer's port outside TCP 443 goes to; portHolder holds 443 here when another program does. */
  port: number;
  portHolder?: string;
  container?: boolean;
  /** The measure found Tailscale can't be used here: the ways round CGNAT and a blocked 443 leave it out. */
  tailscaleUnusable?: boolean;
};

const ROUTERS = ["public", "double", "carrier", "differs", "unknown"] as const;

/**
 * The part of the text an agent is given for opening the person's own
 * domain with the certificate Leafen gets itself: the two steps left — the
 * DNS record and the router's port forward — as a goal, the values this
 * server measured, what to keep, the end check over MCP and the usual ways
 * round when stuck, never a router's or a DNS provider's steps, so the
 * agent finds its way on whatever router and network the person has
 * (leafen_remote_access's own_domain answer says the same,
 * internal/app/mcp_tool_remote_access_own_domain.go). Where the measure found
 * Tailscale can't be used, the ways round name only those left.
 */
export function ownDomainSteps(t: TFunction, facts: OwnDomainFacts | undefined, options: { domain?: string; issuer?: string } = {}): string[] {
  const unknown = t("serverConsole:remoteChoice.prompt.unknown");
  const domain = (options.domain ?? facts?.domain ?? "").replace(/^https:\/\//u, "").replace(/\/.*$/u, "");
  const address = domain ? `https://${domain}` : t("serverConsole:remoteChoice.prompt.ownDomain.addressAsk");
  const port = facts?.port ?? 443;
  const router = facts && (ROUTERS as readonly string[]).includes(facts.router) ? facts.router : "unknown";
  const local = facts?.container ? t("serverConsole:remoteChoice.prompt.ownDomain.localContainer")
    : facts?.localIPv4 ? facts.localIPv4 : t("serverConsole:remoteChoice.prompt.ownDomain.localUnknown");
  // A port other than 443 goes into set_address; a container's own published one is its default.
  // The server's computer is "this computer" only to someone on it.
  const context = serverComputerContext();
  const portGiven = port !== 443 && !facts?.container;
  return [
    t("serverConsole:remoteChoice.prompt.ownDomain.title"),
    t("serverConsole:remoteChoice.prompt.ownDomain.goal", { address, issuer: options.issuer || "Let's Encrypt", copied: true }),
    t("serverConsole:remoteChoice.prompt.ownDomain.values"),
    t("serverConsole:remoteChoice.prompt.ownDomain.valueDomain", { domain: domain || t("serverConsole:remoteChoice.prompt.ownDomain.domainAsk"), copied: true }),
    t("serverConsole:remoteChoice.prompt.ownDomain.valuePublic", { ip: facts?.publicIPv4 || unknown }),
    ...(facts?.ipv6 ? [t("serverConsole:remoteChoice.prompt.ownDomain.valueIPv6", { ip: facts.ipv6 })] : []),
    t("serverConsole:remoteChoice.prompt.ownDomain.valueLocal", { ip: local, context }),
    t("serverConsole:remoteChoice.prompt.ownDomain.valuePort", { port, context }),
    ...(facts?.portHolder ? [t("serverConsole:remoteChoice.prompt.ownDomain.valuePortHeld", { program: facts.portHolder, port, context })] : []),
    t("serverConsole:remoteChoice.prompt.ownDomain.valueRouter", {
      router: t(`serverConsole:remoteChoice.prompt.ownDomain.router.${router}`, { ip: facts?.routerExternalIP ?? "", public: facts?.publicIPv4 || unknown, context }),
    }),
    t("serverConsole:remoteChoice.prompt.ownDomain.dns"),
    t("serverConsole:remoteChoice.prompt.ownDomain.forward"),
    t("serverConsole:remoteChoice.prompt.ownDomain.keep"),
    t(portGiven ? "serverConsole:remoteChoice.prompt.ownDomain.checkWithPort" : "serverConsole:remoteChoice.prompt.ownDomain.checkAddress", { address, port, copied: true }),
    t("serverConsole:remoteChoice.prompt.ownDomain.stuck"),
    t("serverConsole:remoteChoice.prompt.ownDomain.caseOneRouter"),
    t("serverConsole:remoteChoice.prompt.ownDomain.caseDoubleNat"),
    t(facts?.tailscaleUnusable ? "serverConsole:remoteChoice.prompt.ownDomain.caseCarrierNoTailscale" : "serverConsole:remoteChoice.prompt.ownDomain.caseCarrier"),
    t("serverConsole:remoteChoice.prompt.ownDomain.caseCompany"),
    t("serverConsole:remoteChoice.prompt.ownDomain.caseNoBrowser"),
    t(facts?.tailscaleUnusable ? "serverConsole:remoteChoice.prompt.ownDomain.caseBlockedNoTailscale" : "serverConsole:remoteChoice.prompt.ownDomain.caseBlocked"),
    t("serverConsole:remoteChoice.prompt.ownDomain.caseElse"),
  ];
}

/**
 * The whole text for an agent the remote access screen hands the two steps
 * to, once "Leafen gets the certificate" is chosen: what to do, the steps
 * above, and the rules every such text keeps.
 */
export function ownDomainPrompt(t: TFunction, facts: OwnDomainFacts | undefined, options: { domain?: string; issuer?: string } = {}): string {
  const domain = (options.domain ?? facts?.domain ?? "").replace(/^https:\/\//u, "").replace(/\/.*$/u, "");
  // Sent on, it holds no marks of how a screen reads its lines.
  return asName([
    t("serverConsole:remoteChoice.prompt.ownDomain.intro", {
      address: domain ? `https://${domain}` : t("serverConsole:remoteChoice.prompt.ownDomain.addressAsk"), copied: true,
    }),
    "",
    ...ownDomainSteps(t, facts, { ...options, domain }),
    "",
    t("serverConsole:remoteChoice.prompt.consult"),
    "",
    t("serverConsole:remoteChoice.prompt.safety"),
  ].join("\n"));
}
