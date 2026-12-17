// Signing out of the messenger, from the profile menu and the workspace
// menu alike: what is written but not on the server yet is put there first
// (leaving.ts), and only if some of it couldn't be is the reader asked; then
// the server's one sign-out, which comes back to the messenger.
import { useState, type ReactNode } from "react";
import { openSignOut } from "@leafen/shared-web/commonSignIn";

import { Confirm } from "./Confirm";
import { forgetHeld } from "./deviceDrafts";
import { keepAll } from "./leaving";
import type { Words } from "./words";

export function useSignOut(t: Words): { signOut: () => void; asking: ReactNode } {
  const [unkept, setUnkept] = useState(false);
  const signOut = () => void keepAll().then((kept) => (kept ? openSignOut("/messenger/") : setUnkept(true)));
  const asking = unkept ? (
    <Confirm t={t} title={t("signOutUnkeptTitle")} help={t("signOutUnkeptHelp")} yes={t("signOut")} danger onClose={() => setUnkept(false)}
      onYes={() => void forgetHeld().finally(() => openSignOut("/messenger/"))} />
  ) : null;
  return { signOut, asking };
}
