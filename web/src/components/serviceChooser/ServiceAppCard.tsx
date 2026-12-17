import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { serverPath } from "@/lib/serverOrigin";
import type { InstalledServiceApp } from "./installedServiceApps";
import { ChooserCell } from "./ChooserCell";
import { ChooserCorner } from "./ChooserCorner";

/** What a press of the chooser's is doing: "busy" until the place opens, "opened" in the browser from the app's window. */
export type Opening = "" | "busy" | "opened" | "failed";

/** The chooser's one way to a place of the server's (ServiceChooser openPath). */
export type OpenPlace = (path: string, show: (state: Opening) => void) => Promise<boolean>;

/** The chooser's other way to a service, which its icon's corner takes in the app's window (ServiceChooser.tsx). */
export type OtherWays = {
  /** The chooser's way to open a place of the server's in the app's window itself ("앱 창에서 열기"). */
  openInWindow: OpenPlace;
};

/**
 * What a press that opens a place of the server's is doing, for the place
 * pressed to say on the line under its name: what it is at, how to tell it
 * (for the chooser's one way to a place), and the line itself. `onWeb` is a
 * press that opens the place in this computer's browser from the app's
 * window — the chooser's own way there —, whose line says the browser; the
 * app's window going to a place itself says nothing on its way.
 */
export function useOpeningLine(inApp: boolean, onWeb = false): { opening: Opening; setOpening(state: Opening): void; line: string } {
  const { t } = useTranslation("desktopLanding");
  const [opening, setOpening] = useState<Opening>("");
  // Back from the service's page a browser may show this one as it was left, mid-press.
  useEffect(() => {
    const shown = (event: PageTransitionEvent) => { if (event.persisted) setOpening(""); };
    window.addEventListener("pageshow", shown);
    return () => window.removeEventListener("pageshow", shown);
  }, []);
  const line = opening === "failed" ? t(inApp && !onWeb ? "openAppFailed" : "openFailed")
    : onWeb && opening === "busy" ? t("opening")
    : onWeb && opening === "opened" ? t("opened")
    : "";
  return { opening, setOpening, line };
}

/**
 * A service beside the pages as a place of the service chooser's grid — the
 * messenger, the drive, the office, an app the platform installed: its own
 * icon over its name, its line naming tools of its kind in its tip where it
 * has one, and under its name what a press did, as the pages' place says it.
 * `open` is the chooser's one way to a place of the server's: in place in a
 * browser, in this computer's browser, logged in, from the Mac and Windows
 * app's window, whose line under its name says so as the pages' does. Its
 * icon's corner, by the pages' one rule, is the other way to it (`ways`): in
 * the app's window "앱 창에서 열기", the service in that window itself; in a
 * browser none. A service in early access has its mark under its name (`mark`).
 */
export function ServiceCard({ card, title, icon, kinds, mark, path, inApp, open, ways }: {
  /** What names the place to the screen's readers and checks (data-desktop-landing-card). */
  card: string;
  title: string;
  icon: ReactNode;
  kinds?: string;
  /** What stands under the name while a press says nothing there: a service's early-access mark. */
  mark?: ReactNode;
  path: string;
  inApp: boolean;
  open: OpenPlace;
  ways: OtherWays;
}) {
  // Whether the press opens the place in the browser, whose line says so: the icon's own, from the app's window.
  const [onWeb, setOnWeb] = useState(false);
  const { opening, setOpening, line } = useOpeningLine(inApp, onWeb);
  const press = (web: boolean, place: string, way: OpenPlace) => {
    setOnWeb(web);
    void way(place, setOpening);
  };
  return (
    <ChooserCell name={title} icon={icon} about={kinds} mark={mark} line={line} failed={opening === "failed"} busy={opening === "busy"}
      onPress={() => press(inApp, path, open)}
      attributes={{ "data-desktop-landing-card": card, "data-desktop-landing-opening": opening || undefined }}
      corner={inApp ? (
        <ChooserCorner disabled={opening === "busy"} onPress={() => press(false, path, ways.openInWindow)}
          attributes={{ "data-desktop-landing-service-way": "window" }} />
      ) : null} />
  );
}

/** An app the platform installed, as a place of the service chooser's grid: its own icon and name, its corner as every service's. */
export function ServiceAppCard({ app, inApp, open, ways }: { app: InstalledServiceApp; inApp: boolean; open: OpenPlace; ways: OtherWays }) {
  return <ServiceCard card={`app:${app.slug}`} title={app.name} path={app.path} inApp={inApp} open={open} ways={ways}
    icon={<img src={serverPath(app.icon)} alt="" width={96} height={96} draggable={false} />} />;
}
