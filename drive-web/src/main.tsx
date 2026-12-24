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
import { signInsRead } from "@leafen/shared-web/authSessionStore";
import { signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";
import { keepTabScroll } from "@leafen/shared-web/tabScroll";
// The drive's own styles before the screens' (App's): a screen's rule that says otherwise for its part — the
// preview's as it is printed — comes after the rule it changes, as each was written to.
import "@leafen/shared-web/readingSides.css";
import "@leafen/shared-web/boxWords.css";
import "@leafen/shared-web/choiceMarks";
import "./own-words.css";
import "./styles-palette.css";
import "./styles.css";
import "./styles-views.css";
import "./styles-dialogs.css";
import "./styles-places.css";
import "./styles-search.css";
import "./styles-lists.css";
import "./styles-uploads.css";
import "./styles-settings.css";
import "./styles-rewind.css";
import "./styles-picker.css";
import { App } from "./App";
import { keepDropsOnPage } from "./files/fileDrop";
import { framed } from "./framed";
import { openToAnyone } from "./link/openToAnyone";
import { t } from "./i18n";
// A phone's width last: it says otherwise for the screens' parts too.
import "./styles-phone.css";

watchServiceAppFiles(import.meta.env.BASE_URL);
// A new build the server went to while the drive stays open is said in a card, as the documents say theirs.
sayNewBuild(import.meta.env.BASE_URL);
// The links the drive hands out are made at the server's public address, and
// copying them is every app's one way, its card to copy by hand in the
// drive's words.
copyTextWith({ hint: () => t("copy.byHand") });
void loadPublishedAddress();
// A file dropped where nothing on the drive takes it isn't opened in its place.
keepDropsOnPage();
// Its tab in the Leafen app's window may rest, and comes back with the list scrolled where it was.
keepTabScroll("leafen.drive.list", ".main .view-scroll");
// Drawn with the sign-in this browser holds, as the disk has it where the page's storage lost it (signInsOnDisk.ts).
void signInsRead().then(() => {
  // Once the sign-in ended, or has first steps ahead, the sign-in screen asks and comes back — but for a link anyone may
  // open, which is read with none, and a dialog framed in an editor's page, whose document isn't to be left for it.
  if (!framed) signInAnewOnceEnded({ openToAnyone });
  // Whose account a device link signed this browser in to, said once (shared-web signedInByLink.ts).
  sayWhoseSignIn();
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      {/* A screen that couldn't be drawn says so, with "Report issue" (shared-web reportIssue). */}
      <ScreenFault part="Drive" whole>
        <App />
      </ScreenFault>
    </StrictMode>,
  );
});
