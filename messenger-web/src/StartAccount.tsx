// The account's own menu on the screens before a workspace — naming one,
// adding people to it, or finding none to join (Start.tsx) —, as Slack's
// workspace directory has it at its top right: who is signed in, with the
// account's settings, and signing out. Here too the server's start screen,
// as a service's menu leads back to it (shared-web/startScreen.ts), so no one
// is left with the browser's back button alone.
import { useState } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { ACCOUNT_PAGE_PATH } from "@leafen/shared-web/commonSignIn";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { showsStartScreenLine, START_SCREEN_PATH } from "@leafen/shared-web/startScreen";

import "./joinable.css";
import * as I from "./icons";
import { Avatar } from "./ui";
import { Under } from "./Under";
import { useSignOut } from "./useSignOut";
import type { Words } from "./words";

export function StartAccount({ t }: { t: Words }) {
  const [open, setOpen] = useState(false);
  const leaving = useSignOut(t);
  const user = loadSession()?.user;
  const name = user?.name || user?.email || "";
  const close = () => setOpen(false);
  return (
    <div className="m-start-account">
      <span className="m-menu-holder">
        <button type="button" className="m-start-account-button" aria-label={name} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
          <Avatar name={name} size={36} id={user?.id} />
        </button>
        {open && (
          <Under label={name} onClose={close}>
            <div role="menu">
              <button type="button" role="menuitem" className="m-start-account-head" onClick={() => (close(), openOwnPlace(ACCOUNT_PAGE_PATH))}>
                <span><strong>{name}</strong><small>{t("accountSettings")}</small></span>
                <I.OpenInNew size={16} />
              </button>
              {showsStartScreenLine() && <div className="m-menu-line" role="separator" />}
              {showsStartScreenLine() && <button type="button" role="menuitem" onClick={() => (close(), window.location.assign(START_SCREEN_PATH))}>{t("startScreen")}</button>}
              <div className="m-menu-line" role="separator" />
              <button type="button" role="menuitem" onClick={() => (close(), leaving.signOut())}>{t("signOutOfLeafen")}</button>
            </div>
          </Under>
        )}
      </span>
      {leaving.asking}
    </div>
  );
}
