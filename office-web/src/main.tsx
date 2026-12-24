import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { watchServiceAppFiles } from "@leafen/shared-web/appFiles";
import "@leafen/shared-web/tabKeyNamed";
import "@leafen/shared-web/typingKept";
import { sayNewBuild } from "@leafen/shared-web/newBuildCard";
import { sayWhoseSignIn } from "@leafen/shared-web/signedInByLink";
import { ScreenFault } from "@leafen/shared-web/reportIssue";
import { copyTextWith } from "@leafen/shared-web/copyText";
import { loadPublishedAddress } from "@leafen/shared-web/serverOrigin";
import { loadSession, signInsRead } from "@leafen/shared-web/authSessionStore";
import { answersTabRests } from "@leafen/shared-web/tabRest";
import { watchOverflowTitles } from "@leafen/shared-web/overflowTitles";
// The office's own styles before the screens' (App's): a screen's rule that says otherwise for its part, at a phone's
// width or where its head is narrow, comes after the rule it changes, as each was written to.
import "@leafen/shared-web/readingSides.css";
import "@leafen/shared-web/boxWords.css";
import "@leafen/shared-web/choiceMarks";
import "./own-words.css";
import "./styles-palette.css";
import "./styles.css";
import "./drawer.css";
import "./home-dialogs.css";
import "./palette-editor.css";
import "./home-list.css";
import "./home-bars.css";
import "./open-file.css";
import "./copy.css";
import "./editor-dialogs.css";
import "./motion.css";
import { App, signInAnew } from "./App";
// Printed, last: what the screens' sheets show on the screen they don't show on paper.
import "./print.css";
import { showAppearance } from "./appearance";
import { t } from "./i18n";
import { watchKeys } from "./keysBack";
import { watchLeaving } from "./motion";

// A build file this browser kept cut short is fetched anew (shared-web appFiles, with vite.config.ts servicePage).
watchServiceAppFiles(import.meta.env.BASE_URL);
// A new build the server went to while an editor or a home stays open is said in a card, as the documents say theirs.
sayNewBuild(import.meta.env.BASE_URL);
// What is copied goes the one way (shared-web copyText), and links others open are made at the server's public address.
copyTextWith({ hint: () => t("copy.byHand") });
void loadPublishedAddress();
// Dialogs, toasts and the home's drawer play their way out (motion.ts).
watchLeaving();
// A name or a line cut short says the whole of itself as the pointer rests on it.
watchOverflowTitles();
// Its tab in the Leafen app's window may rest while nothing here waits to be saved.
answersTabRests();
// The keys go back to the document, or to the button pressed, once what was over the page goes (keysBack.ts).
watchKeys();

// Drawn with the sign-in this browser holds, as the disk has it where the page's storage lost it (signInsOnDisk.ts).
void signInsRead().then(() => {
  signInAnew();
  // Whose account a device link signed this browser in to, said once (shared-web signedInByLink.ts).
  sayWhoseSignIn();
  // Light or dark as the page began (shared-web servicePage.mjs), by the sign-in as it is now (appearance.ts).
  showAppearance(loadSession()?.user.id ?? "");
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      {/* A screen that couldn't be drawn says so, with "Report issue" (shared-web reportIssue). */}
      <ScreenFault part="Office" whole>
        <App />
      </ScreenFault>
    </StrictMode>,
  );
});
