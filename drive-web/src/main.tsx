import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { watchServiceAppFiles } from "@leafen/shared-web/appFiles";
import { sayNewBuild } from "@leafen/shared-web/newBuildCard";
import { ScreenFault } from "@leafen/shared-web/reportIssue";
import { copyTextWith } from "@leafen/shared-web/copyText";
import { loadPublishedAddress } from "@leafen/shared-web/serverOrigin";
import { signInsRead } from "@leafen/shared-web/authSessionStore";
import { signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";
import { App } from "./App";
import { keepDropsOnPage } from "./files/fileDrop";
import { framed } from "./views/Framed";
import { t } from "./i18n";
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
// Drawn with the sign-in this browser holds, as the disk has it where the page's storage lost it (signInsOnDisk.ts).
void signInsRead().then(() => {
  // Once the sign-in ended, or has first steps ahead, the sign-in screen asks and comes back — but for a dialog framed
  // in an editor's page, whose document isn't to be left for it.
  if (!framed) signInAnewOnceEnded();
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      {/* A screen that couldn't be drawn says so, with "Report issue" (shared-web reportIssue). */}
      <ScreenFault part="Drive" whole>
        <App />
      </ScreenFault>
    </StrictMode>,
  );
});
