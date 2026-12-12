import type { TFunction } from "i18next";
import { LeafenApiError } from "@/apiTransport";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { ownDomainSteps, type OwnDomainFacts } from "./ownDomainPrompt";

/**
 * Whether the server is a phone's own, which opens no public address: its app stops it when it closes, and
 * the server leaves Tailscale and every tunnel out (its status says tailscaleAvailable false). The first ask and
 * Settings › Server › 외부에서 접속 both say so and offer no way to choose.
 */
export function opensNoPublicAddress(status: { tailscaleAvailable?: boolean } | null | undefined): boolean {
  return status?.tailscaleAvailable === false;
}

/**
 * Why a server's address or tunnel didn't change: what was given says what it
 * must be (2026-11-05: "couldn't change the tunnel" for a plain http address,
 * which has no tunnel to change).
 */
export function tunnelChangeMessage(failure: unknown, t: TFunction, given: "address" | "token" | "other"): string {
  // The port your own address needs, held by another program or not to be taken here: the setting stayed as it was.
  if (failure instanceof LeafenApiError && failure.code === "LEAFEN_SERVER_TUNNEL_PORT_UNAVAILABLE") {
    return t("serverConsole:tunnel.portUnavailable");
  }
  if (failure instanceof LeafenApiError && failure.code === "LEAFEN_SERVER_TUNNEL_INVALID" && given !== "other") {
    return t(given === "address" ? "serverConsole:tunnel.addressInvalid" : "serverConsole:tunnel.tokenInvalid");
  }
  return settingsErrorMessage(failure, t("serverConsole:tunnel.applyFailed"));
}

/** What the server measured of its network (GET /admin/tunnel/reach). */
export type ServerReach = {
  os: string;
  arch: string;
  container: boolean;
  internet: boolean;
  publicIPv4?: string;
  ipv6?: string;
  tailscale: boolean;
  tailscaleProblem?: string;
  natpmp: boolean;
  upnp: boolean;
  situation: "closed" | "tailscale" | "ok";
  /** The server looks like a company's, which is offered its own address first (server_tunnel_company.go). */
  company?: boolean;
  /**
   * The way the measure sends a first open to, the server's one decision (setup_address_way.go), which the
   * agents' texts follow too: the person's own Tailscale, a company's own address, a company address on a closed
   * network, or an address of one's own where Tailscale can't be used.
   */
  way: "tailscale" | "company" | "closed" | "own";
  /** The server's outside connections are off: a closed network by its setting, nothing measured (server_tunnel_reach.go). */
  outwardOff?: boolean;
  /** What an own domain's DNS record and port forward take, and what the router's outside address tells (server_address_own_domain.go). */
  ownDomain?: OwnDomainFacts;
};

const REASONS = ["dns", "timeout", "intercepted", "refused", "answer", "unreachable"];

/** Why Tailscale can't be used, in the reader's words. */
export function tailscaleReason(t: TFunction, reach: ServerReach): string {
  const problem = reach.tailscaleProblem ?? "unreachable";
  return REASONS.includes(problem)
    ? t(`serverConsole:remoteChoice.reasons.${problem}`)
    : t("serverConsole:remoteChoice.reasons.failed", { failure: problem });
}

/**
 * The text an agent is given when Tailscale can't be used: the facts the
 * server measured,
 * that it works with the person — explaining the ways and asking before each
 * change to the network, security or money — the safety rules, and the last
 * step, the settings tool. A closed network turns it to a company address and
 * certificate. It closes the connection text (agentConnectionPrompt's
 * startWith), so the agent connects first and can reach the tool. A network
 * that reaches the internet is also given the two steps an own domain with
 * the certificate Leafen gets itself leaves — its DNS record and the
 * router's port forward — with the values measured (ownDomainPrompt.ts).
 */
export function remoteAddressPrompt(t: TFunction, reach: ServerReach): string {
  const yes = t("serverConsole:remoteChoice.prompt.yes");
  const no = t("serverConsole:remoteChoice.prompt.no");
  const unknown = t("serverConsole:remoteChoice.prompt.unknown");
  const closed = reach.way === "closed";
  const company = reach.way === "company";
  const lines = [
    t(closed ? "serverConsole:remoteChoice.prompt.closedIntro" : company ? "serverConsole:remoteChoice.prompt.companyIntro" : "serverConsole:remoteChoice.prompt.ownIntro"),
    "",
    t("serverConsole:remoteChoice.prompt.factsTitle"),
    t("serverConsole:remoteChoice.prompt.factSystem", {
      system: `${reach.os}/${reach.arch}`, container: reach.container ? t("serverConsole:remoteChoice.prompt.container") : "",
    }),
    t("serverConsole:remoteChoice.prompt.factInternet", { value: reach.internet ? yes : no }),
    t("serverConsole:remoteChoice.prompt.factTailscale", { value: reach.tailscale ? yes : tailscaleReason(t, reach) }),
    t("serverConsole:remoteChoice.prompt.factIPv4", { value: reach.publicIPv4 || unknown }),
    t("serverConsole:remoteChoice.prompt.factIPv6", { value: reach.ipv6 || no }),
    // Not asked of the router with the outside connections off: no way it opens is one such a server takes.
    ...(reach.outwardOff ? [] : [t("serverConsole:remoteChoice.prompt.factPortMapping", { natpmp: reach.natpmp ? yes : no, upnp: reach.upnp ? yes : no })]),
    "",
    t(closed ? "serverConsole:remoteChoice.prompt.closedWays" : "serverConsole:remoteChoice.prompt.ownWays"),
    "",
    ...(closed ? [] : [...ownDomainSteps(t, reach.ownDomain), ""]),
    t("serverConsole:remoteChoice.prompt.consult"),
    "",
    t("serverConsole:remoteChoice.prompt.safety"),
    "",
    t("serverConsole:remoteChoice.prompt.finish"),
  ];
  return lines.join("\n");
}
