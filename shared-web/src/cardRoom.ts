// The room the cards in the window's corner take at the bottom of it: the one
// saying whose sign-in it is (signedInByLink.ts), and what stands over it, a
// new version (newBuildCard.ts) or a server's earlier address
// (earlierAddressCards.ts). While they show the page says it two ways:
//
// --leafen-early-access-room is the first card's height and the gap under it, a
// phone's bottom edge beside, which a service's lists leave below their last
// line where the card stands over them, so it covers none, and which what
// stands over it is lifted by (newBuildCard.css).
//
// --leafen-corner-room is all that they take together, with a little over them:
// where what is under them can't be scrolled clear, as an installed app's
// screen, that ends there (platform-web styles.css).
//
// Of its own, with no React: an installed app's page has none.
const roomTaken = new Map<HTMLElement, number>(), over = new Map<HTMLElement, number>();
const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver((seen) => {
  for (const { target } of seen) if (target instanceof HTMLElement) (over.has(target) ? over : roomTaken).set(target, target.offsetHeight);
  sayRoom();
});

// The gap under each, as they stand (signedInByLink.css, newBuildCard.css), and over the highest.
const GAP = 16, CLEAR = 8;

/** Says the room anew, as a card goes. */
export function sayRoom(): void {
  const [first, more] = [roomTaken, over].map((cards) => {
    for (const card of cards.keys()) if (!card.isConnected) (cards.delete(card), sizes?.unobserve(card));
    const most = Math.max(0, ...cards.values());
    return most && most + GAP;
  });
  for (const [name, room] of [["--leafen-early-access-room", first], ["--leafen-corner-room", first || more ? first + more + CLEAR : 0]] as const) {
    if (room > 0) document.documentElement.style.setProperty(name, `calc(${room}px + env(safe-area-inset-bottom, 0px))`);
    else document.documentElement.style.removeProperty(name);
  }
}

const follow = (cards: Map<HTMLElement, number>) => (card: HTMLElement): void => {
  cards.set(card, card.offsetHeight);
  sizes?.observe(card);
  sayRoom();
};
/** Has the page leave room for a card just drawn, as long as it shows. */
export const makeRoom = follow(roomTaken);
/** The same for one that stands over that card. */
export const makeRoomOver = follow(over);
