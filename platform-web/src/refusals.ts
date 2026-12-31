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
import { authErrorCodes } from "@leafen/shared-web/authWire.generated";
import { unsaid } from "./parts";
import { noteAway } from "./serverAway";
import { wordsIn } from "./words";

/** The words of the frame's screens a refusal is said by where the platform has said it there before, by its code. */
const said = {
  unreachable: ["main", "unreachable"],
  app_not_found: ["main", "app_not_found"],
  not_given: ["main", "not_given"],
  app_paused: ["main", "app_paused"],
  server_standby: ["refusals", "server_paused"],
} as const;

type Refusal = { error: string; message: string; cause?: string };

/**
 * A refusal as a screen is told it, in `language`: its code (the general
 * `otherwise` where none came) and its sentence. `given` is the sentence it
 * came with, kept for the app's own refusal and, where `kept`, for one the
 * frame has no words for: a sentence the page wrote in its person's words.
 * `cause` is the one the server named beside the code, passed on as it is.
 */
export function refusal(language: string, code: unknown, given?: unknown, { otherwise = "failed", kept = false, cause }: { otherwise?: string; kept?: boolean; cause?: unknown } = {}): Refusal {
  const why = typeof cause === "string" && cause ? { cause } : {};
  const error = signedOut(code) ? "unauthorized" : typeof code === "string" && code ? code : otherwise;
  const own = typeof given === "string" && given.trim() ? given : "";
  if (error === "app_refused" && own) return { error, message: own, ...why };
  noteAway(error);
  const known = sentence(language, error);
  if (known !== undefined) return { error, message: known, ...why };
  if (kept && own) return { error, message: own, ...why };
  return { error, message: unsaid(error, sentence(language, otherwise) ?? wordsIn(language, "refusals").failed), ...why };
}

// What the server says of a sign-in it lets no further, one that ended or one
// held to its first steps, before the platform hears of the request: in the
// pages' form ({error: {code, message}}). An app is told both by the
// platform's own name for someone who isn't logged in. One was told `failed`,
// for every call it made after a password changed in another tab.
const letNoFurther = new Set<unknown>([authErrorCodes.sessionInvalid, authErrorCodes.accountFirstStepsRequired]);
const signedOut = (code: unknown): boolean => letNoFurther.has(typeof code === "object" && code !== null ? (code as { code?: unknown }).code : code);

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
      return (wordsIn(language, section) as Record<string, string>)[key];
    }
    if (Object.hasOwn(words, each)) return words[each];
  }
  return undefined;
}
