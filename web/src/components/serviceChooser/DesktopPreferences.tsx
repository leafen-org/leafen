import { useRef } from "react";
import { useTranslation } from "react-i18next";
import auth from "@/components/AuthGate.module.css";
import { ThisComputerSettings } from "@/components/account/ThisComputerSettings";
import { AppAutoUpdateSetting } from "@/components/admin/AppAutoUpdateSetting";
import { useOverlayLayer } from "@/lib/overlayLayer";
import css from "./ServiceChooser.module.css";

/**
 * The app's own preferences over its service chooser — keeping on in the
 * background, opening at login, keeping the computer awake, the command
 * search and the network proxy (ThisComputerSettings), and updating the app
 * by itself (AppAutoUpdateSetting) — as ⌘, the tray's command search key
 * and the update band ask: they are this computer's, which a browser
 * doesn't have.
 */
export function DesktopPreferences({ onClose }: { onClose(): void }) {
  const { t } = useTranslation("desktopLanding");
  const dialog = useRef<HTMLDivElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialog, modalOwned: () => [dialog.current?.parentElement], onEscape: onClose });
  return (
    <div className={auth.addAccountBackdrop} style={{ zIndex }} role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget) onClose();
    }}>
      <div ref={dialog} className={`${auth.addAccountWindow} ${css.preferences}`} role="dialog" aria-modal="true" aria-label={t("preferences")}
        data-desktop-landing-preferences>
        <ThisComputerSettings />
        <AppAutoUpdateSetting />
        <button className={auth.addAccountCancel} type="button" onClick={onClose}>{t("close")}</button>
      </div>
    </div>
  );
}
