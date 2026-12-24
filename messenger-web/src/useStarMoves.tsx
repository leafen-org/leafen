// A conversation starred or unstarred from anywhere — its header's star, a
// row's menu, its details — as the sidebar shows and says it: starred, it
// leaves the reader's own section for Starred at once; unstarred, it goes back
// to its built-in section; either said in the notice ("# plans moved to ☆
// Starred.", "Removed # plans from ☆ Starred.") whose undo puts it back where
// it was, saying nothing more. Refused, the sections are read again.
import { drawStarred, starConversation } from "./channelDrawn";
import { useLive } from "./liveBus";
import { isDirect } from "./SectionDialogs";
import { conversationInWords, fillWords, sectionInWords } from "./SectionNotice";
import type { Pickable } from "./Sections";
import type { Sections } from "./useSections";
import type { Words } from "./words";

export function useStarMoves(t: Words, sx: Sections | undefined, pickables: Pickable[]) {
  useLive((event) => {
    if (!sx) return;
    if (event.type === "star_refused") {
      sx.say(null);
      void sx.load();
      return;
    }
    if (event.type !== "star_drawn") return;
    const id = String(event.id);
    const add = Boolean(event.add);
    const from = add ? sx.sections.find((one) => one.type === "standard" && one.ids.includes(id)) : undefined;
    sx.starDrawn(id, add);
    if (event.quiet) return;
    const item = pickables.find((one) => one.id === id);
    const name = conversationInWords(item?.name ?? "", item?.kind, item?.isPrivate);
    const section = sectionInWords(t("starredSection"), "", true);
    sx.say({
      text: fillWords(t, add ? "sectionMovedOne" : "sectionRemovedOne", { name, section }),
      undo: () => {
        sx.say(null);
        if (!from) return void starConversation(id, !add, true);
        // Back in the reader's own section it was in: no longer starred.
        drawStarred(id, false);
        void sx.move(from.id, [id], isDirect);
      },
    });
  });
}
