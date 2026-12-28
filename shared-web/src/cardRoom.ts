// The room a card in the window's corner takes at the bottom of it — the
// early-access card (earlyAccess.tsx) and the one saying whose sign-in it is
// (signedInByLink.ts) —, its height and the gap under it, a phone's bottom
// edge beside (earlyAccess.css), which a service's lists leave below their
// last line where the card stands over them, so it covers none: what the
// page's --leafen-early-access-room says while a card shows.
//
// Of its own, with no React: an installed app's page has none.
const roomTaken = new Map<HTMLElement, number>();
const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver((seen) => {
  for (const one of seen) if (one.target instanceof HTMLElement) roomTaken.set(one.target, one.target.offsetHeight);
  sayRoom();
});

/** Says the room anew, as a card goes. */
export function sayRoom(): void {
  for (const card of roomTaken.keys()) if (!card.isConnected) (roomTaken.delete(card), sizes?.unobserve(card));
  const most = Math.max(0, ...roomTaken.values());
  // Its gap under it, a phone's bottom edge beside, as the card stands (earlyAccess.css).
  if (most > 0) document.documentElement.style.setProperty("--leafen-early-access-room", `calc(${most + 16}px + env(safe-area-inset-bottom, 0px))`);
  else document.documentElement.style.removeProperty("--leafen-early-access-room");
}

/** Has the page leave room for a card just drawn, as long as it shows. */
export function makeRoom(card: HTMLElement): void {
  roomTaken.set(card, card.offsetHeight);
  sizes?.observe(card);
  sayRoom();
}
