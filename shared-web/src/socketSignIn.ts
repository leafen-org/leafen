// A socket's sign-in goes in a WebSocket subprotocol the server agrees to
// ("leafen", then "leafen.token.<token>"; socket_sign_in.go), never in the
// socket's address: a browser writes the address of a connection that drops
// in its console, and proxies and access logs keep it whole, while a sign-in
// lasts long. The server answers "leafen" alone.
const SOCKET_PROTOCOL = "leafen";
const SOCKET_TOKEN_PROTOCOL = `${SOCKET_PROTOCOL}.token.`;

/**
 * The close the server gives a socket whose sign-in ended, while it was open or before it opened (socket_sign_in.go's
 * closeSocketLoggedOut): opened again with it, it would only be closed so again.
 */
export const SOCKET_LOGGED_OUT = 1008;

/** The token among the subprotocols a socket opens with (socketProtocols), "" for one opened with no sign-in. */
export function socketToken(protocols: readonly string[]): string {
  return protocols.find((protocol) => protocol.startsWith(SOCKET_TOKEN_PROTOCOL))?.slice(SOCKET_TOKEN_PROTOCOL.length) ?? "";
}

/**
 * The subprotocols a socket opens with for a sign-in, its token read as each connection opens: a sign-in's token
 * changes as it is used, and the server stops taking the one before a short while after the newer one is used, so a
 * connection opened again goes with the token held then, this tab's or another's, whatever drew the page since.
 */
export function socketProtocols(token: () => string): string[] {
  const protocols = [SOCKET_PROTOCOL, SOCKET_TOKEN_PROTOCOL];
  Object.defineProperty(protocols, 1, { enumerable: true, get: () => `${SOCKET_TOKEN_PROTOCOL}${token()}` });
  return protocols;
}
