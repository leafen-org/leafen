import { useState, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { AddServerAccountDialog } from "@/components/sidebar/AddServerAccountDialog";
import { openOwnSpaceHere } from "@/lib/ownSpaceHere";
import { openProfile } from "@/lib/profileSwitch";
import { ADD_SERVER_PLACE } from "../../../../shared-web/src/appWindow";
import type { StartMenuRow } from "./StartMenu";
import type { StartServer } from "./useStartServer";

// The fragment a service's screen in the app's window opens the start screen
// at, for its "sign in to another workspace" (ADD_SERVER_PLACE).
const ASKED = ADD_SERVER_PLACE.slice(ADD_SERVER_PLACE.indexOf("#"));

/**
 * What is done with servers from the start screen's foot, as rows of the menu
 * of the server's name there, or of its "⋯" on a phone: another of the
 * person's to open, there once they are signed in to more than one;
 * "다른 서버 추가", always — its address, checked and kept as the settings' and
 * the workspace menu's "Add another account" keep one, then that server's own
 * sign-in —; and, in the app signed in to a company's server first, a space
 * of the person's own started on this computer (lib/ownSpaceHere.ts). A
 * service's screen in the app's window opens the start screen at the second
 * of these (ADD_SERVER_PLACE), open until closed. `opener` is what the focus
 * goes back to from its dialog.
 */
export function useServerMenu(server: StartServer, opener: RefObject<HTMLElement | null>): {
  rows: StartMenuRow[];
  busy: boolean;
  /** Why the space of the person's own didn't start, "" for nothing. */
  failed: string;
  dialog: ReactNode;
} {
  const { t } = useTranslation(["desktopLanding", "firstInstall"]);
  const [adding, setAdding] = useState(() => window.location.hash === ASKED);
  const [ownSpace, setOwnSpace] = useState<"" | "busy" | "failed">("");
  const closeAdding = () => {
    if (window.location.hash === ASKED) window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
    setAdding(false);
  };
  const several = server.choices.length > 1;
  return {
    rows: [
      ...(several ? server.choices.map(({ id, name }) => ({ key: id, label: name, checked: id === server.active,
        run: () => { if (id !== server.active) openProfile(id, "", "/"); } })) : []),
      { key: "add-server", label: t("status.addServer"), apart: several, run: () => setAdding(true) },
      ...(server.ownSpace ? [{ key: "own-space", label: t("status.openOwnSpace"), run: () => {
        setOwnSpace("busy");
        void openOwnSpaceHere().catch(() => setOwnSpace("failed"));
      } }] : []),
    ],
    busy: ownSpace === "busy",
    failed: ownSpace === "failed" ? t("firstInstall:startFailed") : "",
    dialog: adding ? <AddServerAccountDialog returnFocusRef={opener} onClose={closeAdding} /> : null,
  };
}
