// A file's opening, begun as the office's page starts — this module is the
// page's first script, which comes and runs before the rest of its code
// (vite.config.ts beginFirst) — rather than once the screens' words have come and the
// editor is drawn (App.tsx, Editor.tsx, HangulEditor.tsx): what the editor asks
// the server for first goes out at once — where the editors are, what the
// drive keeps of the file, the file opened —, the screens' words in the
// person's language with them, and, where the person may take the file, its
// facts and its bytes as the editor's host answers them, while what draws it
// to read comes (read.ts). In a browser that has none of the page's code yet,
// on a NAS a round trip away, each of those waited for the one before it after
// the page's own code: the first look at a file came 1.6 to 2.0 s after the
// press. The editor takes what was begun, once (openingBegun.ts, firstLook.ts);
// whatever failed it says as it would have.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { currentLanguagePreference, resolvedLanguageForPreference } from "@leafen/shared-web/languages";
import { wordsAhead } from "./i18n";
import { beginOpening } from "./openingBegun";
import { watchMadeNew } from "./untouchedNew";

// The file the page's address names is begun opening as this module first runs, where someone is signed in.
const address = /^\/office\/(document|spreadsheets|presentation|hwp)\/d\/([^/]+)\/edit\/?$/u.exec(window.location.pathname);
const session = loadSession();
if (address && session) {
  wordsAhead(resolvedLanguageForPreference(currentLanguagePreference(session.user.id)));
  beginOpening(decodeURIComponent(address[2]), address[1] === "hwp");
  watchMadeNew(decodeURIComponent(address[2]));
}
