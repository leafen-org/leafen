import { useTranslation } from "react-i18next";
import { appText } from "@/components/admin/administratorAppsApi";
import type { OpensInstalled } from "@/components/admin/usePlatformAppInstall";
import { ArrowDown } from "@/icons/leafen";
import { openOwnPlaceLater } from "../../../../shared-web/src/ownPlaces";
import type { LinkTo } from "@/components/serviceChooser/placeLink";
import { StartCell } from "./StartCell";
import type { StartScreenFeatured } from "./startScreenApi";
import type { StartPlace } from "./startPlaces";
import own from "./FeaturedApp.module.css";

// The app the start screen offers the server's administrator: the one Leafen's
// official list features that isn't installed here
// (internal/app/account_start_screen_featured.go). It stands faded, after the
// places and before "앱 더하기", its icon in a dashed square with a small
// arrow at its foot and "설치" under its name. Pressing it reviews its package
// as Browse does, the window saying what it uses, and once it is installed it
// opens at once and stands on everyone's start screen as any app does. Its
// menu installs it too, or sets it aside: then it isn't offered this
// administrator again, on any device of theirs.

/** The place the app offered stands as, for its menu and the search's keys; it opens nothing by itself. */
export function featuredPlace(featured: StartScreenFeatured, language: string): StartPlace {
  const name = appText(featured.name, language);
  return { id: `featured:${featured.app}`, name, icon: <FeaturedPicture name={name} iconUrl={featured.iconUrl} />, path: "" };
}

/** The catalog's app as its install reads it. */
export const featuredCatalogApp = (featured: StartScreenFeatured) =>
  ({ catalogId: featured.catalog, id: featured.app, name: featured.name, version: featured.version, iconUrl: featured.iconUrl || undefined });

/**
 * What opens the app once it is installed, decided at the press that installs it: in a computer's browser a tab of its
 * own, which the press opens so that no popup blocker stops it, and which goes to the app once it is in or closes if
 * it isn't; elsewhere the screen's one way to a place, once the app is in.
 */
export function opensInstalledApp(linkTo: LinkTo, openHere: (path: string) => void): OpensInstalled {
  const path = (slug: string) => `/a/${slug}/`;
  return () => {
    if (!linkTo(path("app"))) return { to: (slug) => openHere(path(slug)), no: () => undefined };
    const tab = openOwnPlaceLater();
    return { to: (slug) => tab.to(path(slug)), no: tab.no };
  };
}

export function FeaturedAppCell({ place, chosen, lit, onPress }: {
  place: StartPlace;
  chosen: boolean;
  lit: Parameters<typeof StartCell>[0]["lit"];
  onPress(): void;
}) {
  const { t } = useTranslation("desktopLanding");
  return (
    <StartCell id={place.id} name={place.name} icon={place.icon} about={t("start.featuredAbout")} quiet chosen={chosen} lit={lit} onPress={onPress}
      corner={<span className={own.mark} aria-hidden="true"><ArrowDown size="micro" /></span>}
      under={<span className={own.under} aria-hidden="true">{t("start.featuredInstall")}</span>}
      attributes={{ "data-start-featured": place.id.slice("featured:".length) }} />
  );
}

function FeaturedPicture({ name, iconUrl }: { name: string; iconUrl: string }) {
  return (
    <span className={own.ghost}>
      {iconUrl ? <img src={iconUrl} alt="" draggable={false} /> : <span className={own.letter}>{name.slice(0, 1)}</span>}
    </span>
  );
}
