import type { LiveConnections } from "@/lib/addressLive";

/** The outside address's state on the server (GET /admin/tunnel), as the address step reads it. */
export type TunnelStatus = {
  mode: string;
  state: "off" | "starting" | "on" | "retrying";
  url?: string;
  failure?: string;
  /** What kind of failure it is (internal/app/server_tunnel_failure.go), which the screen's line says. */
  failureKind?: string;
  tailscaleLogin?: string;
  tailscaleAllow?: string;
  tailscaleAddress?: string;
  /** The address is open, its name not in the public DNS yet. */
  tailscalePublishing?: boolean;
  address?: string;
  /** What the server found at the address: its own, or its own Cloudflare tunnel's once it connects. */
  addressCheck?: { resolves?: string[]; names?: string[]; notAfter?: number; trusted: boolean; problem?: string };
  /** How live connections go there, through a proxy that may stop WebSockets. */
  liveConnections?: LiveConnections;
  /** Where a tunnel's route sends requests on this server. */
  door?: string;
  /** The address the start settings give (LEAFEN_PUBLIC_URL), which links use. */
  configured?: string; configuredInUse?: boolean;
};

const givenHere = (status: TunnelStatus | null) => status?.mode === "address" || status?.mode === "token";

/** The address's check found it isn't this server answering there (its own, or its own tunnel's). */
export const addressBrokenIn = (status: TunnelStatus | null) => givenHere(status) && Boolean(status?.addressCheck?.problem);

/**
 * The address the step ends on: one of the administrator's own as saved,
 * whether its tunnel is connected now or not; else the one Tailscale or a
 * quick tunnel opened. "" where there is none, as once it is turned off.
 */
export const addressIn = (status: TunnelStatus | null) => (givenHere(status) ? status?.address : status?.url) ?? "";
