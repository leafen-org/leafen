// A Hangul file whoever made it saved for distribution, as the Hangul editor's
// page has it (HangulEditor.tsx): read by everyone, one who may edit the file
// too, as what an editor saves of it would hold nothing back. What it says of
// that, and what someone who may edit the file still does with it from here:
// an earlier version made its newest again, and its pages given to the drive
// for those who may only see them.
import { hangulHeld, type HangulHeld } from "@leafen/shared-web/hangulShut";
import { heldSaid } from "@leafen/shared-web/officeReadingWords";
import { noteHeld } from "./heldBack";
import { whereFree } from "./lockName";
import { pagesIfWanted, pagesOfHangul } from "./pages";
import { hangulFile } from "./read";
import { Refusal } from "./refusals";
import { openAgain } from "./reopen";
import { onPhone, type DriveFacts, type host } from "./wopi";

export type HeldReading = {
  held: HangulHeld;
  /** Why it is read, and what else is held back; "" where there is nothing to say to one who may only read it. */
  said: string;
  /** Restores a version, for one who may edit the file. */
  restore: ((version: string) => Promise<void>) | null;
  /** Gives the drive its pages where it wants them. */
  givePages: () => void;
};

/** How a file is read that is held back from being changed; null for any other. */
export async function heldReading(base: string, bytes: Uint8Array, file: ReturnType<typeof host>, facts: DriveFacts, language: string): Promise<HeldReading | null> {
  const held = noteHeld(hangulHeld(bytes));
  if (!held) return null;
  const edits = facts.capabilities?.canEdit === true;
  return {
    held,
    said: await heldSaid(language, held, edits),
    // The file's lock is taken for the restoring alone: no one holds it who only reads.
    restore: !edits || onPhone() ? null : async (version) => {
      const restored = await whereFree(file.id, async (lock) => {
        if (!(await file.lock(lock))) return false;
        await file.restoreVersion(lock, version).finally(() => file.unlock(lock));
        return true;
      });
      if (!restored) throw new Refusal(409, "conflict", "another editor holds the file");
      openAgain(file.id, "restored");
    },
    givePages: () => {
      if (edits) void pagesIfWanted(file.id, async () => pagesOfHangul(await hangulFile(base, bytes))).catch(() => undefined);
    },
  };
}
