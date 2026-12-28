import { useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { InstalledServiceApp } from "@/components/serviceChooser/installedServiceApps";
import { PAGES_PATH } from "@/lib/router";
import { serverPath } from "@/lib/serverOrigin";
import { earlyAccessMark } from "../../../../shared-web/src/earlyAccess";
import { serviceIconSrcSet, serviceIconUrl, type LeafenService } from "../../../../shared-web/src/serviceIcons";

/** The largest the start screen draws an icon, a phone's, in CSS pixels, which its picture is sharp at (StartScreen.module.css --start-icon). */
const ICON = 62;

/** A place of the start screen as it is drawn and opened. */
export type StartPlace = {
  /** A service's name, or "app:" and an installed app's slug: the id its order is kept by (startScreenApi.ts). */
  id: string;
  name: string;
  icon: ReactNode;
  /** Where it opens, an address of the server's. */
  path: string;
  /** The line naming tools of its kind. */
  about?: string;
  /** The words of the dot before its name, a service in early access. */
  early?: string;
  /** The installed app it is, by its slug; none for a service. */
  app?: string;
  /** The person was given the app to manage. */
  manages?: boolean;
  /** A service an older server doesn't run yet: what is said over its icon, and once it is pressed. */
  building?: { badge: string; line: string };
};

/**
 * The services Leafen makes, in the order the start screen has them before
 * the person orders any: each by the name the server answers it under, where
 * it starts, and the words for its title and the tools of its kind. The
 * office's start is its documents' home, from which its other kinds are a
 * press away.
 */
const SERVICES = [
  { id: "pages", path: PAGES_PATH, title: "pages", kinds: "pagesKinds" },
  { id: "messenger", path: "/messenger/", title: "messenger", kinds: "messengerKinds" },
  { id: "drive", path: "/drive/", title: "drive", kinds: "driveKinds" },
  { id: "office", path: "/office/", title: "office", kinds: "officeKinds" },
] as const;

/** Where a service starts. */
export const servicePath = (service: (typeof SERVICES)[number]["id"]): string => SERVICES.find(({ id }) => id === service)!.path;

/**
 * The places there are: the pages, the services the server runs now
 * (lib/serverServices.ts; `answering`, null while that isn't known, which
 * shows none rather than the wrong ones for a moment), and the installed apps
 * the person may open, in the order the server lists them; the services never
 * on there are the administrator's alone (OfferedService.tsx). The messenger
 * shows as under construction where an older server doesn't run it, and not
 * at all where its administrators turned it off. The services beside the
 * pages have the dot of early access before their names.
 */
export function useStartPlaces({ answering, messengerOff, apps }: {
  answering: readonly string[] | null;
  messengerOff: boolean;
  apps: readonly InstalledServiceApp[];
}): StartPlace[] {
  const { t, i18n } = useTranslation("desktopLanding");
  const language = i18n.resolvedLanguage;
  return useMemo(() => {
    const services = SERVICES.flatMap(({ id, path, title, kinds }): StartPlace[] => {
      const place = { id, name: t(title), icon: <ServicePicture service={id} />, path, about: t(kinds) };
      if (id === "pages") return [place];
      if (answering?.includes(id)) return [{ ...place, early: earlyAccessMark(language) }];
      return id === "messenger" && answering !== null && !messengerOff
        ? [{ ...place, building: { badge: t("building"), line: t("messengerBuilding") } }] : [];
    });
    return [...services, ...apps.map((app): StartPlace => ({
      id: `app:${app.slug}`, name: app.name, path: app.path, app: app.slug, manages: app.manages,
      icon: <img src={serverPath(app.icon)} alt="" width={ICON} height={ICON} draggable={false} />,
    }))];
  }, [answering, apps, language, messengerOff, t]);
}

/**
 * A service's own icon, at the size the screen draws it and twice that for a sharp screen. What draws it sizes the
 * picture itself (`.picture > img`), so a look of its own goes on the picture by its class, not on something round it.
 */
export function ServicePicture({ service, className }: { service: LeafenService; className?: string }) {
  return <img className={className} src={serviceIconUrl(service, ICON)} srcSet={serviceIconSrcSet(service, ICON)} alt="" width={ICON} height={ICON}
    draggable={false} />;
}
