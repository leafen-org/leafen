// A shared drive's theme: one of Leafen's own from the gallery (a picture cut
// from one of the drive's is PictureTheme.tsx).
import { useState } from "react";
import { api, THEMES, type SharedDrive } from "../api";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { useEscape } from "../share/parts";
import { useDrive } from "../state";
import { changeDrive } from "./drivesShown";
import "../share/share.css";
import "./drives.css";

/** Sets a theme only the server can make, a picture's: its window closes once it has, telling how it went. */
export function useTheme(drive: SharedDrive) {
  const { closeDialog, notify, fail, refresh } = useDrive();
  const [busy, setBusy] = useState(false);
  const set = async (theme: Parameters<typeof api.updateDrive>[1], refused?: (error: unknown) => boolean) => {
    setBusy(true);
    try {
      await api.updateDrive(drive.id, theme);
      closeDialog();
      notify(t("drives.themeChanged", { name: drive.name }));
      refresh();
    } catch (error) {
      if (!refused?.(error)) fail(error);
      setBusy(false);
    }
  };
  return { busy, set };
}

/**
 * The theme gallery: a wide panel of tiles in two columns, its close at the top; one picked is
 * marked and a bar at the foot sets it. Leafen's themes are colours (its pictures are its own);
 * each says its name.
 */
export function ThemeGallery({ drive }: { drive: SharedDrive }) {
  const { closeDialog, notify, fail, refreshAside } = useDrive();
  const [picked, setPicked] = useState<string | null>(null);
  // Shown as the panel closes, before the server has it.
  const set = (themeId: string) => {
    closeDialog();
    void changeDrive(drive, { themeId }).then(() => notify(t("drives.themeChanged", { name: drive.name })), fail).finally(refreshAside);
  };
  useEscape(closeDialog);
  const keyboard = useDialogKeyboard();
  return (
    <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && closeDialog()}>
      <div className="theme-panel" {...keyboard}>
        <header className="theme-panel-head">
          <h2 className="dialog-title">{t("drives.galleryTitle")}</h2>
          <button className="icon-button" aria-label={t("dialog.close")} onClick={closeDialog}>
            <Icon name="close" size={24} />
          </button>
        </header>
        <div className="theme-gallery" role="radiogroup" aria-label={t("drives.galleryTitle")}>
          {THEMES.map((theme) => {
            const name = t(`drives.theme.${theme}` as MessageKey);
            return (
              <button
                key={theme} role="radio" aria-checked={picked === theme} aria-label={name} data-tip={name} className="theme-tile"
                onClick={() => setPicked(theme)} onDoubleClick={() => set(theme)}
              >
                <span className={`theme-shown theme-${theme}`} />
                {picked === theme && (
                  <span className="theme-check" aria-hidden>
                    <Icon name="check" size={14} />
                  </span>
                )}
              </button>
            );
          })}
        </div>
        {picked && (
          <footer className="theme-picked">
            <button className="icon-button" aria-label={t("drives.unpick")} onClick={() => setPicked(null)}>
              <Icon name="close" size={24} />
            </button>
            <span className="grow">{t("drives.pickedCount", { count: 1 })}</span>
            <button className="share-pill filled" onClick={() => set(picked)}>
              {t("drives.pick")}
            </button>
          </footer>
        )}
      </div>
    </div>
  );
}
