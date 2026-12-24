// The ended sign-in this page goes on without, though the browser holds it:
// what the page shows is open to whoever has no sign-in (signedInRequests.ts
// signInAnewOnceEnded). It stays kept, for the sign-in screen to say whose it
// was, and a newer one, made in another tab, is this page's as ever.
import type { Session } from "./authWire.generated";

let token: string | null = null;
const followers = new Set<() => void>();

/** Whether this page goes on without a sign-in kept here. */
export const passedOver = (session: Session): boolean => session.token === token;

/** Has this page alone go on with nobody signed in, the kept sign-in with this token having ended. */
export function goOnWithout(ended: string): void {
  token = ended;
  for (const take of [...followers]) take();
}

/** Has `take` told as the page goes on without its sign-in; answers how to stop. */
export function followPassingOver(take: () => void): () => void {
  followers.add(take);
  return () => void followers.delete(take);
}
