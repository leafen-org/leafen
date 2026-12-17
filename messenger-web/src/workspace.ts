// What the messenger reads of its workspace on opening and when it changes:
// its people's names, the conversations the reader sees, and what waits
// unread in them.
import { takeMyPrefs } from "./myPrefs";
import { callMethod, list } from "./api";
import { keepOutsiders } from "./outsiders";
import { keepMentionNames, setNameRules, shownName } from "./quick";
import type { Counts, RawChannel } from "./raw";

/** Who is no one to pick or talk to: those who left, and the bots. */
export type Gone = Map<string, "left" | "bot">;

// Null when any of it couldn't be read: a failure is never an empty workspace.
export async function readWorkspace(): Promise<{
  names: Record<string, string>;
  gone: Gone;
  channels: RawChannel[];
  waiting: Counts;
  calling: Counts;
} | null> {
  const [users, conversations, counts, prefs, mine] = await Promise.all([
    // Those of other organizations met in shared channels too, named where they wrote.
    callMethod("users.list", { include_external: "true" }),
    // Archived channels too: one opened from the channel browser is shown as
    // archived; the sidebar leaves them out but for the one open.
    callMethod("conversations.list", { types: "public_channel,private_channel,im,mpim" }),
    callMethod("client.counts"),
    // How names show (quick.ts), before they are written.
    callMethod("team.prefs.get"),
    // …and the reader's own choice of them.
    callMethod("users.prefs.get"),
  ]);
  if (prefs.ok) setNameRules(prefs.prefs as Record<string, unknown>);
  if (mine.ok) takeMyPrefs(mine.prefs as Record<string, unknown>);
  const people = list<{ id: string; name?: string; real_name?: string; deleted?: boolean; is_bot?: boolean; is_external?: boolean }>(users, "members");
  const channels = list(conversations, "channels");
  if (!people || !channels || !counts.ok) return null;
  // Every name, a departed person's too, for the messages they left; who
  // has left (deleted) or is a bot is no one to pick or talk to.
  const names: Record<string, string> = {};
  const gone: Gone = new Map();
  keepMentionNames(people);
  keepOutsiders(people);
  for (const user of people) {
    names[user.id] = shownName(user);
    if (user.deleted || user.is_bot) gone.set(user.id, user.is_bot ? "bot" : "left");
  }
  const waiting: Counts = {};
  const calling: Counts = {};
  for (const field of ["channels", "ims", "mpims"]) {
    for (const count of list<{ id: string; unread_count?: number; mention_count?: number }>(counts, field) ?? []) {
      waiting[count.id] = count.unread_count ?? 1;
      calling[count.id] = count.mention_count ?? 0;
    }
  }
  return { names, gone, channels, waiting, calling };
}
