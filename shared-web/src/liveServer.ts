// Whether a live connection's own server is the one at its address, told by
// the screens, whose connections open with a sign-in (serverHere.ts). An
// app's page, which has this too (scripts/generate-app-frame-live.mjs) and
// opens its rooms with a key of its own, has nobody tell.
type Told = Promise<boolean> | null;
export const liveServer: {
  /** Whether one that opens with these subprotocols finds its own server there; null for one that opens at once. */
  opens: (offers: readonly string[], origin: string) => Told;
  /** Whether its own server closed it so; null for a close that says nothing of the sign-in. */
  closed: (code: number, offers: readonly string[], origin: string) => Told;
} = { opens: () => null, closed: () => null };
