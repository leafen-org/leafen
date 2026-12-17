// The one way a service leads its person to connect an AI agent: a line
// "AI 에이전트 연결" in the service's own menu — the one that holds its lines to
// the server's management page and to the start screen (serverAdministrator.ts,
// startScreen.ts) — for everyone, as the pages' workspace menu has it. An
// agent connects once to the whole server and reaches every service on its
// person's behalf, so the line opens the same window the pages' menu and the
// start screen open (web/src/components/settings/AgentConnectDialog.tsx): it
// goes, in the same tab, to the start screen with the window asked for in its
// address (#connect-agent=<the place it came from>), and the window, once
// closed, goes back to that place (web's ChooserLinks.tsx). A service framed
// in a phone app's page has no start screen to go to, and shows no line.
// The line's words are agentConnectLine.ts's, which the pages don't load.

/** The start screen's address part that asks for the agent window. */
export const AGENT_CONNECT_ASKED = "connect-agent";

/** The start screen with the agent window asked for, naming this place to come back to. */
export function agentConnectFromHere(): string {
  const here = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  return `/#${AGENT_CONNECT_ASKED}=${encodeURIComponent(here)}`;
}

/** Whether a service's menu shows the line here: not in a frame of another app's page. */
export function showsAgentConnectLine(): boolean {
  return window.self === window.top;
}

/** The place the start screen's address names to come back to once the agent window closes, or null when it asks for none. */
export function agentConnectAsked(hash: string): { from: string } | null {
  const [name, value = ""] = hash.replace(/^#/, "").split("=", 2);
  if (name !== AGENT_CONNECT_ASKED) return null;
  let from = "";
  try {
    from = decodeURIComponent(value);
  } catch {
    from = "";
  }
  // Only a place on this server: a path, never another origin — read as the
  // browser reads it, so "/\host" (which browsers take for "//host") and the
  // like don't lead away.
  return { from: placeOnThisServer(from) };
}

/** A path read against this server, or "" when it would lead to another origin. */
function placeOnThisServer(from: string): string {
  if (!from.startsWith("/")) return "";
  try {
    const place = new URL(from, window.location.origin);
    return place.origin === window.location.origin ? `${place.pathname}${place.search}${place.hash}` : "";
  } catch {
    return "";
  }
}
