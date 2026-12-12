import { useState } from "react";
import { useTranslation } from "react-i18next";
import { openOwnSpaceHere } from "@/lib/ownSpaceHere";
import css from "./ServiceChooser.module.css";

/**
 * The app window's chooser's way to a space of one's own on this computer, beside
 * the company's or team's server the app was signed in to first: this
 * device starts serving and the window opens its own profile, at that
 * server's first steps (lib/ownSpaceHere.ts). The server line offers it only
 * while this computer serves nothing and its organization named no server
 * for it (ChooserServerStatus). Pressed, it says so at once; a server that
 * couldn't start says that under the line.
 */
export function DesktopOwnSpace() {
  const { t } = useTranslation(["desktopLanding", "firstInstall"]);
  const [opening, setOpening] = useState<"" | "busy" | "failed">("");
  return <>
    <button type="button" className={css.serverLink} disabled={opening === "busy"} aria-busy={opening === "busy" || undefined}
      onClick={() => {
        setOpening("busy");
        void openOwnSpaceHere().catch(() => setOpening("failed"));
      }} data-desktop-landing-own-space>
      {t("status.openOwnSpace")}
    </button>
    {opening === "failed" ? <span className={css.statusFailed} role="alert">{t("firstInstall:startFailed")}</span> : null}
  </>;
}
