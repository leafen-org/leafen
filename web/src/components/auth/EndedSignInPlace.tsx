import { createContext, type ReactNode, useContext } from "react";
import { useTranslation } from "react-i18next";
import { isPackagedClient } from "@/lib/packagedClient";
import { activeProfileId, listProfiles, LOCAL_PROFILE_ID } from "@/lib/profileRegistry";
import { serverAccountName, useServerNaming } from "@/lib/serverName";
import { serverIdentity, serverOrigin } from "@/lib/serverOrigin";
import type { SessionEndedBy } from "@/lib/signOutMarks";

export type { SessionEndedBy };

// A sign-in the server ended is signed in to again where it was: the sign-in
// screen names that server — its name as the app calls it everywhere, and the
// address it is reached at — and the account, on every step of getting back
// in, the code step's too. Someone with more than one server, or more than one
// account on one, would otherwise sign in, or fetch a code, at another. A new
// sign-in names none.

const EndedSignIn = createContext<SessionEndedBy>(false);

/** Gives the sign-in screen's steps the sign-in the server ended, false for a new one. */
export function EndedSignInShown({ ended, children }: { ended: SessionEndedBy; children: ReactNode }) {
  return <EndedSignIn.Provider value={ended}>{children}</EndedSignIn.Provider>;
}

/** The sign-in the server ended that this sign-in screen gets back into, false for a new one. */
export function useEndedSignIn(): SessionEndedBy {
  return useContext(EndedSignIn);
}

function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

/** "〈server〉(〈address〉) · 〈account〉": the server and account an ended sign-in was, as words for the card's head to hold. */
export function EndedSignInPlace({ ended }: { ended: Exclude<SessionEndedBy, false> }) {
  const { t } = useTranslation(["authGate", "workspaceSettingsDialog"]);
  const naming = useServerNaming();
  // The account by its email, else its name (an account made by a code may have no email).
  const account = ended.email || ended.name;
  // The app's own server is this device, as its server accounts call it; another by its name and where it is reached now.
  const local = isPackagedClient() && activeProfileId() === LOCAL_PROFILE_ID;
  const host = local ? "" : hostOf(serverOrigin());
  const kept = listProfiles().find((profile) => profile.id === serverIdentity());
  const server = local ? t("workspaceSettingsDialog:serverAccountsThisDevice") : serverAccountName({
    label: kept?.label, naming: naming ?? { name: kept?.serverName ?? "", alias: kept?.serverAlias ?? "" }, host,
  });
  const place = !host || server === host ? server : t("authGate:endedSignInServer", { server, host });
  return <>{account ? t("authGate:endedSignInPlace", { place, account }) : place}</>;
}
