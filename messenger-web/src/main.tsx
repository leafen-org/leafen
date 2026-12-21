import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { watchServiceAppFiles } from "@leafen/shared-web/appFiles";
import "@leafen/shared-web/tabKeyNamed";
import { sayNewBuild } from "@leafen/shared-web/newBuildCard";
import { sayWhoseSignIn } from "@leafen/shared-web/signedInByLink";
import { followSessionRenewals, followStoredSession, loadSession, signInsRead } from "@leafen/shared-web/authSessionStore";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { copyTextWith } from "@leafen/shared-web/copyText";
import { loadPublishedAddress } from "@leafen/shared-web/serverOrigin";
import { signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";

import { pageIsOf } from "./api";
import { App } from "./App";
import { followDialogFocus } from "./dialogFocus";
// The server's shared faces, served once for every app at /fonts/leafen/:
// Slack's Lato and the Korean face, in Slack's order for the screen's
// language (palettes.css).
import "@leafen/shared-web/faces/lato.generated.css";
import "@leafen/shared-web/faces/noto-sans-kr.generated.css";
import "./palettes.css";
// Each theme's own colors over them, and how its ground is drawn.
import "./themes-dark.css";
import "./themes-light.css";
import "./themes-paired-dark.css";
import "./themes-paired-light.css";
import "./themes.css";
// One sheet each once, in this order (each continues the one before).
import "./frame.css";
import "./early.css";
import "./places.css";
import "./tabs.css";
import "./message.css";
import "./looks.css";
import "./menus.css";
import "./marks.css";
import "./workobjects.css";
import "./pages.css";
import "./details.css";
import "./groups.css";
import "./compose.css";
import "./todos.css";
import "./emoji.css";
import "./forward.css";
import "./forwardMeasures.css";
import "./codeChannel.css";
import "./snippet.css";
import "./panes.css";
import "./paneBelow.css";
import "./shortcuts.css";
import "./sections.css";
import "./activity.css";
import "./focus.css";
import "./prefs.css";
import "./files.css";
import "./viewer.css";
import "./fileCards.css";
import "./clips.css";
import "./search.css";
import "./profile.css";
import "./profileMenu.css";
import "./profilePhoto.css";
import "./status.css";
import "./text.css";
import "./given.css";
import "./opening.css";
import "./invite.css";
import "./connect.css";
import "./onboarding.css";
import "./workflow/workflow.css";
import "./workflow/windows.css";
import "./workflow/builder-more.css";
import "./workflow/shapes.css";
import "./workflow/setup.css";
import "./kit/kit.css";
import "./kit/app-page.css";
import "./admin/admin.css";
import "./admin/settings.css";
import "./admin/analytics.css";
import "./admin/automated.css";
import "./admin/profileConfig.css";
import "./huddle/huddle.css";
import "./split.css";
import "./phone.css";
import { chooseColorMode, choosePalette } from "./palette";
import { registerMessengerWorker } from "./DesktopPushBand";
import { followMenuKeys } from "./menuKeys";
import { followLooks } from "./looksPrefs";
import { KeptOutWall, useKeptOut } from "./KeptOutWall";
import { ScreenBoundary } from "./ScreenBoundary";
import { showLanguage } from "./useAccountLanguage";
import { messengerLanguage, readWords, words } from "./words";
import { useDrawnBy } from "./myPrefs";

// The messenger's own files, kept whole on this device: one that came cut
// short or not at all is fetched anew.
watchServiceAppFiles(import.meta.env.BASE_URL);
// A new build the server went to while the messenger stays open is said in a card, as the documents say theirs.
sayNewBuild(import.meta.env.BASE_URL);
// Copying is every app's one way; words the clipboard didn't take are shown
// to copy by hand, said in the messenger's words.
copyTextWith({ hint: () => words()("copyByHand") });
// A window opened over the screen takes the focus and gives it back (dialogFocus.ts).
followDialogFocus();
// Links others open (a channel's, a message's) are made at the server's
// public address, as its settings say it.
void loadPublishedAddress();

// Signing in is the server's common screen: someone not signed in goes there
// and comes back to the place they asked for.
function signIn() {
  leaveForSignIn();
}
// Every menu's keys, as Slack's (menuKeys.ts).
followMenuKeys();

// The messenger takes the server's one sign-in as every app does, and its
// end and changes too: signed out in another tab, it goes to the sign-in
// screen, its live line closed; another person signed in, it is loaded anew
// as them, so nothing shown or written as one is there for the other.
function Root() {
  const [session, setSession] = useState<Session | null>(() => loadSession());
  const [first] = useState(session?.user.id);
  pageIsOf(first ?? "");
  const another = Boolean(session && first && session.user.id !== first);
  useEffect(() => followStoredSession(() => session, setSession), [session]);
  useEffect(() => (session ? followSessionRenewals(session) : undefined), [session]);
  useEffect(() => {
    if (!session) signIn();
    else if (another) window.location.assign(import.meta.env.BASE_URL);
  }, [session, another]);
  const keptOut = useKeptOut();
  useDrawnBy();
  if (keptOut) return <KeptOutWall why={keptOut} />;
  return session && !another ? <App /> : null;
}

// Started with the sign-in this browser holds, as the disk has it where the page's storage lost it (signInsOnDisk.ts).
void signInsRead().then(() => {
  signInAnewOnceEnded();
  // Whose account a device link signed this browser in to, said once (shared-web signedInByLink.ts).
  sayWhoseSignIn();
  choosePalette();
  chooseColorMode();
  // The page's language and the installed app's name, in the language the
  // messenger starts in (the screen turns to the account's once read).
  showLanguage(messengerLanguage());
  if (!loadSession()) return signIn();
  const root = document.getElementById("root");
  registerMessengerWorker();
  followLooks();
  // Drawn once the words of its language are here (words.ts).
  void readWords(messengerLanguage()).then(() => {
    if (!root) return;
    createRoot(root).render(
      <StrictMode>
        <ScreenBoundary whole t={words()}>
          <Root />
        </ScreenBoundary>
      </StrictMode>,
    );
  });
});
