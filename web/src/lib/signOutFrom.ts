import { loadSession } from "./authSessionStore";
import { activeProfileId } from "./profileRegistry";
import { openAccountOnServer, openProfile } from "./profileSwitch";
import { replaceRoute } from "./router";

// The app's window signs an account out for a tab that asks so (desktop/window_tab_signs_out.go) as that account, going to
// it first where the window is in another. The one it was in is kept here over that, and is the one it goes back to whether
// the other leaves or is kept after all: a tab's sign-out never changes whose start screen the window shows.
const KEY = "leafen:v2:sign-out-from";
export type SignOutFrom = { profile: string; user: string };

/** Keeps the account the window is in as it goes to another to sign that one out. */
export function markSignOutFrom(): void {
  const user = loadSession()?.user.id;
  if (!user) return;
  try {
    window.sessionStorage.setItem(KEY, JSON.stringify({ profile: activeProfileId(), user }));
  } catch {
    // The window stays in the account it went to.
  }
}

/** The account kept, once. */
export function takeSignOutFrom(): SignOutFrom | null {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(KEY) ?? "null") as Partial<SignOutFrom> | null;
    window.sessionStorage.removeItem(KEY);
    return typeof kept?.profile === "string" && typeof kept.user === "string" ? { profile: kept.profile, user: kept.user } : null;
  } catch {
    return null;
  }
}

/** Takes the window back to its start screen as that account. */
export function goBackToAccount({ profile, user }: SignOutFrom): void {
  if (profile === activeProfileId() && user === loadSession()?.user.id) replaceRoute("/");
  else void openAccountOnServer(profile, user, "", "/").then((went) => { if (!went) openProfile(profile, "", "/"); });
}
