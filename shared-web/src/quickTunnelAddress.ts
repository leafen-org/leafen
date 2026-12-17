/**
 * Whether an address — an origin or a link made at it — is a Cloudflare quick
 * tunnel's, the temporary address that changes each time Leafen starts again
 * (internal/app/server_tunnel.go reads the same name from cloudflared).
 */
export function isQuickTunnelAddress(address: string | undefined | null): boolean {
  if (!address) return false;
  try {
    return /\.trycloudflare\.com$/u.test(new URL(address).hostname);
  } catch {
    return false;
  }
}
