// The messenger's theme, read ahead: the messenger's first page in a browser
// is drawn in the theme kept here (serviceLooks.ts MESSENGER_LOOK), and where
// none is kept yet it asks and shows nothing till it is told. The start
// screen, where it is opened from, reads it before that.
import type { Session } from "./authWire.generated";
import { keepFirst } from "./keptFirst";
import { MESSENGER_LOOK } from "./serviceLooks";
import { fetchSignedIn } from "./signedInRequests";

/** Reads the theme the person's messenger is drawn in and keeps it; nothing kept where the server doesn't say. */
export async function readMessengerTheme(session: Session, signal?: AbortSignal): Promise<void> {
  const { ask, other } = MESSENGER_LOOK.palette;
  const answer = await fetchSignedIn(ask, { signal }, session);
  if (!answer.ok) return;
  const { theme } = (await answer.json()) as { theme?: unknown };
  if (typeof theme === "string") keepFirst("messengerTheme", session.user.id, theme || other);
}
