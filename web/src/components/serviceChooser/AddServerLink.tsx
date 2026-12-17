import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { AddServerAccountDialog } from "@/components/sidebar/AddServerAccountDialog";
import { ADD_SERVER_PLACE } from "../../../../shared-web/src/appWindow";
import css from "./ServiceChooser.module.css";

// The fragment a service's screen in the app's window opens the start screen
// at, for its "sign in to another workspace" (ADD_SERVER_PLACE).
const ASKED = ADD_SERVER_PLACE.slice(ADD_SERVER_PLACE.indexOf("#"));

/**
 * The service chooser's way to add another Leafen server (a company's, a
 * team's): its address, checked and kept as the settings' and the
 * workspace menu's "Add another account" keep one, then that server's own sign-in.
 * Signed in, the app's window opens on it, its server line lists both, and
 * the menu bar's notifications take that server's too; a browser opens that
 * server's page, signed in there. This server's own address signs another
 * account in on it, as that dialog does anywhere. A service's screen in the
 * app's window opens the start screen at it (ADD_SERVER_PLACE): open until
 * closed, the address left without the fragment then.
 */
export function AddServerLink() {
  const { t } = useTranslation("desktopLanding");
  const [open, setOpen] = useState(() => window.location.hash === ASKED);
  const button = useRef<HTMLButtonElement>(null);
  const close = () => {
    if (window.location.hash === ASKED) window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
    setOpen(false);
  };
  return <>
    <button ref={button} type="button" className={css.serverLink} onClick={() => setOpen(true)} data-desktop-landing-add-server>
      {t("status.addServer")}
    </button>
    {open ? <AddServerAccountDialog returnFocusRef={button} onClose={close} /> : null}
  </>;
}
