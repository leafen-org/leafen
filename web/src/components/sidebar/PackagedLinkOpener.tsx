import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ConfirmCard } from "@/components/ConfirmActionDialog";
import { isSignOutAddress, signOutPressedHere } from "@/components/auth/commonSignIn";
import { loadSession } from "@/lib/authSessionStore";
import { isPhoneApp } from "@/lib/packagedOrigins";
import { listenForPackagedLinks, packagedLinkTarget, showWindowForLink, type PackagedLinkTarget, type WindowPlace } from "@/lib/packagedLinks";
import { askBrowserSignIn, linkAsksBrowserSignIn } from "@/lib/openInApp";
import { activeProfileId, addServerProfile, listProfiles, profileAt, reachedAt } from "@/lib/profileRegistry";
import { openAccountOnServer, openProfile } from "@/lib/profileSwitch";
import { returnAfterSignInTo } from "@/lib/reauthReturnPath";
import { pushRoute } from "@/lib/router";
import { serverIdentity, serverOrigin } from "@/lib/serverOrigin";
import { knownServer, openOnPhone } from "@/lib/serviceOnPhone";
import { markSignOutFrom } from "@/lib/signOutFrom";
import { signOutInApp } from "@/lib/signOutTurns";
import { isServicePlace } from "../../../../shared-web/src/commonSignIn";

// A link to a sign-in screen's own step (an invitation, a device code, a
// reset or email check, a provider's return, setup) opens as that step, as
// the address loaded afresh does (2026-10-26: a page invitation opened in the
// signed-out app stayed on sign-in); any other place waits for after signing in.
function signInStepPath(path: string): boolean {
  const address = new URL(path, "http://leafen.invalid");
  return /(?:^|&)invitation=/u.test(address.hash.slice(1))
    || /^\/(?:device\/|setup\/?$|reset-password\/?$|verify-email\/?$|auth\/(?:callback|saml))/u.test(address.pathname);
}

/**
 * Opens a place of this server's in the signed-in app. A device's link is
 * read as its address loads, as any opened afresh: gone to inside the app it
 * led home, and nobody was told it logs a device in and wasn't used here
 * (SignedInLinkNotice.tsx).
 */
function openSignedIn(path: string) {
  if (/^\/device\/[^/?#]/u.test(path)) openSignInStep(path);
  else pushRoute(path);
}

function openSignInStep(path: string) {
  if (new URL(path, window.location.href).pathname === window.location.pathname) {
    window.history.replaceState(null, "", path);
    window.location.reload();
  } else {
    window.location.assign(path);
  }
}

/**
 * Goes to a place the app has the window show (desktop/service_window.go):
 * here when it is this server's and this account's, else as that account on
 * its server, where the window starts over.
 */
function openWindowPlace(asked: WindowPlace, signedOut: boolean): void {
  if (asked.signsOut) {
    void signOutInApp(asked, { tab: asked.tab ?? "", path: asked.path });
    return;
  }
  const here = !asked.profile || asked.profile === activeProfileId();
  const signsOut = isSignOutAddress(new URL(asked.path, "http://leafen.invalid").pathname);
  // Signed out here already: nothing to sign out of, now or once signed in.
  if (signsOut && here && signedOut) return;
  const place = signsOut && asked.pressed ? { ...asked, path: signOutPressedHere(asked.path) } : asked;
  if (here && !signedOut && (!place.user || place.user === loadSession()?.user.id)) {
    openSignedIn(place.path);
    return;
  }
  if (here && signedOut) {
    returnAfterSignInTo(place.path);
    return;
  }
  if (signsOut) markSignOutFrom();
  if (!place.user) {
    openProfile(place.profile, "", place.path);
    return;
  }
  void openAccountOnServer(place.profile, place.user, "", place.path).then((went) => {
    if (!went) openProfile(place.profile, "", place.path);
  });
}

function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

/**
 * Opens the links the packaged app was opened with (docs/app-platform.md
 * 17): on the active server it goes there, the settings or any window over
 * the page closing as for a link pressed in the app (closeWindowsForLink, so
 * a migration's report handed over during an import shows; a settings address
 * opens the settings over the page as it is), on another server this app knows
 * it switches to it; a server it doesn't know yet is opened only once the
 * person says so, so a link alone can't put a strange server's screens in
 * the app. It shows in the signed-in app and on the sign-in screen
 * (signedOut), where a link to that server keeps its place for after signing
 * in or opens as the screen's own step — one at a time, as the first start takes the links itself, so
 * no two take one link; links that come in between wait in the app. A link
 * brings the window forward (showWindowForLink). The places the app itself
 * has its window show — a notice pressed in the menu bar or the tray, a
 * command search's pick — are gone to here too, as their account on their
 * server (openWindowPlace).
 */
export function PackagedLinkOpener({ signedOut = false }: { signedOut?: boolean }) {
  const { t } = useTranslation("sidebar");
  const [asking, setAsking] = useState<PackagedLinkTarget | null>(null);

  useEffect(() => listenForPackagedLinks((links) => {
    // A server is known at its ID and where it is reached now.
    const known = listProfiles().flatMap((profile) => [profile.id, reachedAt(profile)]);
    const link = links[links.length - 1];
    const target = packagedLinkTarget(link, serverOrigin(), known);
    if (!target) return;
    // A phone browser's "open in the app" asks the app's sign-in through the
    // browser where the app isn't signed in on that server (AuthGate): this
    // sign-in screen's own, or another server's.
    const server = target.server || serverIdentity();
    // A service's own place — an installed app's notice pressed — is none of the pages' screens, which are all a
    // phone's app holds: the phone's browser shows it, signed in as the app is on that server, whichever of its servers
    // that is. A server the app doesn't know is asked about first, below.
    const service = isPhoneApp() && isServicePlace(target.path) ? knownServer(target.server) : null;
    if (service) {
      setAsking(null);
      return void openOnPhone(service, target.path);
    }
    if (linkAsksBrowserSignIn(link) && (signedOut || server !== serverIdentity())) askBrowserSignIn(server);
    // An address of the active profile's own, its pair's other server serving it now.
    if (!target.server || target.server === serverIdentity()) {
      setAsking(null);
      // Asked forward first: a sign-in step loads the window again.
      void showWindowForLink().then(() => {
        if (signedOut && signInStepPath(target.path)) openSignInStep(target.path);
        else if (signedOut) returnAfterSignInTo(target.path);
        else openSignedIn(target.path);
      });
    } else if (known.includes(target.server)) {
      const profile = profileAt(target.server)?.id ?? target.server;
      void showWindowForLink().then(() => openProfile(profile, "", target.path));
    } else {
      void showWindowForLink();
      setAsking(target);
    }
  }, (places) => {
    setAsking(null);
    openWindowPlace(places[places.length - 1], signedOut);
  }), [signedOut]);

  if (!asking) return null;
  const host = hostOf(asking.server);
  const open = () => {
    const profile = addServerProfile(asking.server);
    if (profile) openProfile(profile.id, "", asking.path);
    setAsking(null);
  };
  return createPortal((
    <ConfirmCard message={t("openLink.title", { host })} detail={t("openLink.body", { host })}
      confirmLabel={t("openLink.open")} cancelLabel={t("openLink.cancel")}
      markers={{ dialog: { "data-packaged-link": asking.server }, confirm: { "data-packaged-link-open": "" } }}
      onAnswer={(choice) => (choice === null ? setAsking(null) : open())} />
  ), document.body);
}
