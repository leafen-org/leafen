// What the platform tells an app's screen of a refusal or a failure — of an
// action, a file, an outside login, a room, a guest link —, said in its
// person's language, here at the one place every screen's answers go through:
// its code, the app's to act on, and the sentence its screen shows, from the
// frame's words (locales/<language>/platform.json "refusals"). So every app
// says them in each of the frame's languages with no words of its own, those
// already installed too, as the SDK's errors carry the sentence the screen
// shows (sdk/platform/ui/leafen.js). Every answer that isn't ok carries one,
// so the SDK never needs a sentence of its own; the one failure only the
// screen sees — a room's socket its server doesn't let in — is told with the
// room's ticket (unjoined), for the SDK to say. The server's own sentences
// are English, for agents and logs. A refusal the app itself made
// (app_refused) carries the app's own words, passed on as they are; one the
// frame has no words for says the general line, its code kept in the log.
import { unsaid } from "./parts";
import { wordsIn } from "./words";

/** The words of the frame's screens a refusal is said by where the platform has said it there before, by its code. */
const said = {
  unreachable: ["main", "unreachable"],
  app_not_found: ["main", "app_not_found"],
  not_given: ["main", "not_given"],
  app_paused: ["main", "app_paused"],
} as const;

/**
 * A refusal as a screen is told it, in `language`: its code (the general
 * `otherwise` where none came) and its sentence. `given` is the sentence it
 * came with, kept for the app's own refusal and, where `kept`, for one the
 * frame has no words for: a sentence the page wrote in its person's words.
 */
export function refusal(language: string, code: unknown, given?: unknown, { otherwise = "failed", kept = false }: { otherwise?: string; kept?: boolean } = {}): { error: string; message: string } {
  const error = typeof code === "string" && code ? code : otherwise;
  const own = typeof given === "string" && given.trim() ? given : "";
  if (error === "app_refused" && own) return { error, message: own };
  const known = sentence(language, error);
  if (known !== undefined) return { error, message: known };
  if (kept && own) return { error, message: own };
  return { error, message: unsaid(error, sentence(language, otherwise) ?? wordsIn(language, "refusals").failed) };
}

/**
 * The frame's sentence for a refusal's code, where it has one: the pages'
 * codes, which a file read may answer with, read as the platform's
 * (LEAFEN_FILE_NOT_FOUND as file_not_found).
 */
function sentence(language: string, code: string): string | undefined {
  const words = wordsIn(language, "refusals") as Record<string, string>;
  for (const each of [code, code.toLowerCase().replace(/^leafen_/u, "")]) {
    if (Object.hasOwn(said, each)) {
      const [section, key] = said[each as keyof typeof said];
      return wordsIn(language, section)[key];
    }
    if (Object.hasOwn(words, each)) return words[each];
  }
  return undefined;
}
