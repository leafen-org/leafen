import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { AddServerAccountDialog } from "@/components/sidebar/AddServerAccountDialog";
import css from "./ServiceChooser.module.css";

/**
 * The service chooser's way to add another Leafen server (a company's, a
 * team's): its address, checked and kept as the settings' and the
 * workspace menu's "Add another account" keep one, then that server's own sign-in.
 * Signed in, the app's window opens on it, its server line lists both, and
 * the menu bar's notifications take that server's too; a browser opens that
 * server's page, signed in there. This server's own address signs another
 * account in on it, as that dialog does anywhere.
 */
export function AddServerLink() {
  const { t } = useTranslation("desktopLanding");
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  return <>
    <button ref={button} type="button" className={css.serverLink} onClick={() => setOpen(true)} data-desktop-landing-add-server>
      {t("status.addServer")}
    </button>
    {open ? <AddServerAccountDialog returnFocusRef={button} onClose={() => setOpen(false)} /> : null}
  </>;
}
