import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Plus } from "@/icons/leafen";
import { AppMarket } from "@/components/appMarket/AppMarket";
import { serverAdminHref } from "@/components/serverAdmin/serverAdminModel";
import type { Session } from "@/types";
import { ChooserCell } from "./ChooserCell";
import { useOpeningLine, type OpenPlace } from "./ServiceAppCard";
import css from "./ServiceChooser.module.css";

/**
 * The service chooser's last place after the apps installed: "앱 추가", which
 * opens the server's app market over the whole window (AppMarket) — to
 * install an app for the server's administrator, to open one or ask the
 * administrators for one for anyone else. An app it opens, and the
 * administrator's installed apps, open through the chooser's one way to a
 * place (`open`) once the market has closed — in place in a browser, in this
 * computer's browser from the app's window —, so what that did says itself
 * here, on the line under this place's name, as each place of the chooser's
 * says its own.
 */
export function AddAppCell({ session, inApp, open }: {
  session: Session;
  /** The Mac and Windows app's window, not a browser. */
  inApp: boolean;
  open: OpenPlace;
}) {
  const { t } = useTranslation("desktopLanding");
  const [shown, setShown] = useState(false);
  const { opening, setOpening, line } = useOpeningLine(inApp, inApp);
  const go = (path: string) => void open(path, setOpening);
  return (
    <>
      <ChooserCell name={t("addApp.cell")} icon={<span className={css.addMark}><Plus size="empty" /></span>}
        line={line} failed={opening === "failed"} busy={opening === "busy"}
        onPress={() => { setOpening(""); setShown(true); }}
        attributes={{ "data-desktop-landing-add-app": true, "data-desktop-landing-opening": opening || undefined }} />
      {shown ? (
        <AppMarket session={session} back={t("addApp.back")} onClose={() => setShown(false)} open={go}
          onInstalledApps={() => go(serverAdminHref({ section: "server-apps", part: "installed" }))} />
      ) : null}
    </>
  );
}
