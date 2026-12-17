import { useTranslation } from "react-i18next";
import { IconTipButton } from "@/components/IconTipButton";
import { AppWindowIcon } from "@/icons/leafen/deviceIcons";
import css from "./ServiceChooser.module.css";

/**
 * The corner of a service's icon on the chooser in the app's window, the
 * other way to it than the icon's own — which opens it in this computer's
 * browser: "앱 창에서 열기", the service opened in that window itself
 * (lib/serviceWindow.ts). A browser's chooser has none: a browser installs
 * the server's apps from their manifests in its own way, when the person
 * asks it to. A small round mark of the way, its words in a tip that comes at
 * once as the pointer comes onto it or the keyboard brings it into focus, and
 * its name to the screen's readers; the words beside the mark stay put away
 * in the grid's narrow places.
 */
export function ChooserCorner({ disabled, onPress, attributes }: {
  disabled: boolean;
  onPress(): void;
  /** The data attributes the screen's checks know the corner by. */
  attributes: Record<`data-${string}`, string>;
}) {
  const { t } = useTranslation("desktopLanding");
  const words = t("openInAppWindow");
  return (
    <IconTipButton label={words} wait="none" className={css.corner} disabled={disabled} onClick={onPress} {...attributes}>
      <AppWindowIcon size="tiny" aria-hidden="true" />
      <span className={css.cornerWords}>{words}</span>
    </IconTipButton>
  );
}
