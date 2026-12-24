// What "/" in the box lists and does here: the workspace's workflows one may
// start, read as they change, and the commands, run on the open conversation
// — or, through in, on another (the split view's pane).
import { useEffect, useState } from "react";

import type { Conversation } from "./Frame";
import { runShortcut } from "./kit/useOffers";
import { setPresence } from "./useProfile";
import { broadcast, useLive } from "./liveBus";
import type { LiveEvent } from "./live";
import { showAloneWith } from "./remind";
import { codeCommands } from "./CodeChannel";
import { noteSlash, runSlash, slashes, type Slash, type SlashBox, type SlashWhere } from "./slash";
import { slashActions } from "./slashActions";
import { unheard } from "./unheard";
import { noteReactionStarts } from "./workflow/reactionStarts";
import { readWorkflows } from "./workflow/WorkflowsTab";

export function useSlash(o: { ready: boolean; alone: (event: LiveEvent) => void } & Omit<SlashWhere, "away">): SlashBox & { workflows: Slash[] } {
  showAloneWith(o.alone);
  const [workflows, setWorkflows] = useState<Slash[]>([]);
  const load = async () => {
    const read = await readWorkflows();
    // One that couldn't be read leaves the list as it was.
    if ("why" in read) return;
    noteReactionStarts(read.items);
    const links = read.items.filter((one) => one.link);
    setWorkflows(links.map((one) => ({ name: one.title, about: one.description, workflow: one.id, image: one.image || undefined })));
  };
  useEffect(() => {
    if (o.ready) void load();
  }, [o.ready]);
  useLive((event) => {
    if (o.ready && (event.type === "workflows_changed" || unheard(event, /^workflows_changed$/))) void load();
  });
  // The box of a conversation: its commands run there — the split view's
  // pane hands its own way out, star and details (own).
  const boxIn = (current: Conversation | null, own: Partial<Pick<SlashWhere, "left" | "star" | "details">> = {}): SlashBox => {
    // A code channel's agents' commands come first there.
    const offers = () => ({ ...o.offers, commands: [...codeCommands(current?.id), ...o.offers.commands] });
    const where = (): SlashWhere => ({ ...o, ...own, current, offers: offers(), away: (away) => void setPresence(away) });
    return {
      list: (typed, language, may) => {
        const isPrivate = (id: string) => Boolean(o.channels.find((one) => one.id === id)?.isPrivate);
        const actions = slashActions(o.t, current, (command) => void runSlash(command, where()), own.details ?? o.details, may, isPrivate);
        return slashes(o.t, workflows, offers(), typed, actions, language, may);
      },
      start: (workflow) => (noteSlash(workflow), broadcast({ type: "start_workflow", workflow, title: workflows.find((one) => one.workflow === workflow)?.name ?? "" })),
      shortcut: (shortcut) => void (noteSlash(`${shortcut.app_id} ${shortcut.callback_id}`), runShortcut(o.t, shortcut, current ? { channel: current.id } : {})),
      run: (text) => runSlash(text, where()),
    };
  };
  return { ...boxIn(o.current), in: boxIn, workflows };
}
