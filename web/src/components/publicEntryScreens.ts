import { lazyScreen } from "@/lib/lazyScreen";
import { startPublicFirstRead } from "@/lib/publicFirstRead";
import { routeInfoFromPath } from "@/lib/router";

// The screens a public address opens as the page loads, for anyone signed in
// or not, each drawn with its start and opened by no press (lazyScreen `entry`).
export const GuestAppView = lazyScreen(() => import("@/components/apps/GuestAppView").then((module) => ({ default: module.GuestAppView })), { entry: true });
export const ViewLinkView = lazyScreen(() => import("@/components/ViewLinkView").then((module) => ({ default: module.ViewLinkView })), { entry: true });
export const SharedPageView = lazyScreen(() => import("@/components/SharedPageView").then((module) => ({
  default: module.SharedPageView,
})), { entry: true });
export const PublicSiteView = lazyScreen(() => import("@/components/PublicSiteView").then((module) => ({
  default: module.PublicSiteView,
})), { entry: true });
export const PublicFormPage = lazyScreen(() => import("@/components/forms/PublicFormPage").then((module) => ({
  default: module.PublicFormPage,
})), { entry: true });

export const TakePage = lazyScreen(() => import("@/components/take/TakePage").then((module) => ({ default: module.TakePage })), { entry: true });

/**
 * Signed out, a public address's screen code and its page's first read are
 * asked for right behind the words its first screen is drawn in, as a
 * signed-in start asks for the product's code (main.tsx). Asked for as the
 * screen first drew, they waited behind those words and the server's
 * settings, and the read behind the code: a shared page's first visit over a
 * NAS's 100 ms round trip and 20 Mbps link drew its body 2.3–2.6 s after the
 * address, "Loading the screen…" up from 2.3 s in Firefox.
 */
export function startPublicEntry(pathname: string) {
  const route = routeInfoFromPath(pathname);
  const screen = route.kind === "share" ? SharedPageView
    : route.kind === "site" ? PublicSiteView
      : route.kind === "view" ? ViewLinkView
        : route.kind === "form" ? PublicFormPage
          : route.kind === "take" ? TakePage
            : route.kind === "appGuest" ? GuestAppView : null;
  if (!screen) return;
  if (route.kind === "share") startPublicFirstRead({ share: route.shareId });
  if (route.kind === "site") startPublicFirstRead({ site: route.siteSlug });
  void screen.preload().catch(() => undefined);
}
