// Whoever signs out of a device by hand, or deletes their account there,
// takes along all it kept of them. A browser that doesn't answer, or a page
// closed the moment after, leaves some of it: it is kept by account, so no
// one signed in after sees it, but it is on the disk of what may be another
// person's computer. So the account is named here, by its ID alone, before
// any of it goes and till all of it has gone, and each page of the server's
// that starts tries again (keptByServices.ts for the services' part, the web's
// lib/accountDeviceCopies.ts for the pages'). Signed in here again first, the
// account keeps what is left: it may have more by then that no server has.
const NAMED = "leafen:v2:accounts-leaving";

/** Whose keeping it is: the services' beside the pages, or the pages'. */
export type LeavingPart = "services" | "pages";
type Leaving = { user: string; part: LeavingPart };

function named(): Leaving[] {
  try {
    const all: unknown = JSON.parse(localStorage.getItem(NAMED) ?? "[]");
    return Array.isArray(all) ? all.filter((one): one is Leaving => typeof one?.user === "string" && typeof one?.part === "string") : [];
  } catch {
    return [];
  }
}

function name(change: (all: Leaving[]) => Leaving[]): void {
  try {
    const now = change(named());
    if (now.length) localStorage.setItem(NAMED, JSON.stringify(now));
    else localStorage.removeItem(NAMED);
  } catch {
    // A storage that keeps nothing kept nothing of the account either.
  }
}

// Those going now on this page: not begun again beside it.
const going = new Set<string>();

/** Has a part of what is kept of an account go by `forget`, which answers whether all of it did; named till it has. */
export async function letAccountGo(user: string, part: LeavingPart, forget: () => Promise<boolean>): Promise<void> {
  const own = ({ user: one, part: its }: Leaving) => one === user && its === part;
  name((all) => [...all.filter((one) => !own(one)), { user, part }]);
  going.add(`${part}:${user}`);
  try {
    if (await forget()) name((all) => all.filter((one) => !own(one)));
  } finally {
    going.delete(`${part}:${user}`);
  }
}

/** The accounts whose part was left here by a sign-out: still to go, none of those signed in now, which keep it. */
export function accountsLeftHere(part: LeavingPart, signedIn: readonly string[]): string[] {
  const left = named();
  if (left.some(({ user }) => signedIn.includes(user))) name((all) => all.filter(({ user }) => !signedIn.includes(user)));
  return left.filter((one) => one.part === part && !signedIn.includes(one.user) && !going.has(`${part}:${one.user}`)).map(({ user }) => user);
}
