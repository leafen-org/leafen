// The shared store's own readers: the documents' session module keeps its
// sign-ins through the app's secret storage, which reads through here.
import { otherSessionsIn, sessionFromStored } from "../../../shared-web/src/authSessionStore";
import type { CredentialStore } from "./packagedCredentials";
import { pageStorage } from "./profileRegistry";
import { serverScopedNameFor } from "./serverOrigin";

// A phone's apps of one maker share each server's sign-ins in one secret
// (packagedCredentials.ts): the account used there last comes first in it,
// the others signed in there beside it (authSessionStore.ts). Which of them
// an app works in on a server is that app's own, as each of a phone's apps
// picks its own account among the ones the phone shares: switching accounts
// in one app leaves the others where they are. The app keeps its account on
// each server in its own storage, and reads every server's secret with that
// account first while it is still signed in there; an app that meets a
// server first takes the account used there last. What the app writes there
// names the account it uses first, and so becomes its own choice. Sign-ins
// themselves stay shared.

const CHOICE_KEY = "leafen:v2:account-used";

function choiceName(profile: string): string {
  return serverScopedNameFor(CHOICE_KEY, profile);
}

function chosenOn(profile: string): string {
  try {
    return pageStorage()?.getItem(choiceName(profile)) ?? "";
  } catch {
    return "";
  }
}

function choose(profile: string, userId: string): void {
  try {
    if (userId) pageStorage()?.setItem(choiceName(profile), userId);
    else pageStorage()?.removeItem(choiceName(profile));
  } catch {
    // The app starts in the account used there last.
  }
}

// What is kept there with `userId` first, the one first before it at the
// end beside it, as opening that account there makes it (keptSignInOrder.ts);
// null where it isn't signed in there.
function withFirst(kept: string, userId: string): string | null {
  const held = sessionFromStored(kept);
  if (!held) return null;
  if (held.user.id === userId) return kept;
  const others = otherSessionsIn(held);
  const target = others.find((other) => other.user.id === userId);
  if (!target) return null;
  return JSON.stringify({ ...target, otherSessions: [...others.filter((other) => other !== target), { ...held, otherSessions: undefined }] });
}

// A server's sign-ins as kept there, with this app's own account first where
// it is signed in there; one the app hasn't chosen yet there, or whose
// account has signed out, is the account used there last, from now on.
function ownFirst(profile: string, kept: string): string {
  const chosen = chosenOn(profile);
  const made = chosen ? withFirst(kept, chosen) : null;
  if (made !== null) return made;
  choose(profile, sessionFromStored(kept)?.user.id ?? "");
  return kept;
}

/** The app's secret storage as this app reads and writes it: each server's sign-ins with the account this app uses first. */
export function withAppAccountChoice(store: CredentialStore): CredentialStore {
  return {
    ...store,
    load: async (profile) => ownFirst(profile, await store.load(profile)),
    save: async (profile, secret) => {
      await store.save(profile, secret);
      choose(profile, sessionFromStored(secret)?.user.id ?? "");
    },
    forget: async (profile) => {
      await store.forget(profile);
      choose(profile, "");
    },
  };
}
