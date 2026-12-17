// What "/" in the box lists and does here: the workspace's workflows one may
// start, read as they change, and the commands, run on the open conversation.
import { useEffect, useRef, useState } from "react";

import { whyWords } from "./FailedLine";
import { runShortcut } from "./kit/useOffers";
import { setPresence } from "./useProfile";
import { broadcast, useLive } from "./liveBus";
import type { LiveEvent } from "./live";
import { showAloneWith } from "./remind";
import { codeCommands } from "./CodeChannel";
import { runSlash, slashes, type Slash, type SlashBox, type SlashWhere } from "./slash";
import { slashActions } from "./slashActions";
import { readWorkflows } from "./workflow/WorkflowsTab";

export function useSlash(o: { ready: boolean; alone: (event: LiveEvent) => void } & Omit<SlashWhere, "away">): SlashBox {
  showAloneWith(o.alone);
  const [workflows, setWorkflows] = useState<Slash[]>([]);
  const load = async () => {
    const read = await readWorkflows();
    // One that couldn't be read leaves the list as it was.
    if ("why" in read) return;
    const links = read.items.filter((one) => one.link);
    setWorkflows(links.map((one) => ({ name: one.title, about: one.description, workflow: one.id, image: one.image || undefined })));
  };
  useEffect(() => {
    if (o.ready) void load();
  }, [o.ready]);
  useLive((event) => {
    if (o.ready && (event.type === "workflows_changed" || event.type === "hello")) void load();
  });
  const at = useRef<SlashWhere | null>(null);
  // A code channel's agents' commands come first there.
  const offers = () => ({ ...o.offers, commands: [...codeCommands(o.current?.id), ...o.offers.commands] });
  at.current = { ...o, offers: offers(), away: (away) => void setPresence(away) };
  return {
    list: (typed, language) => slashes(o.t, workflows, offers(), typed, slashActions(o.t, o.current, (command) => void runSlash(command, at.current!)), language),
    start: (workflow) => broadcast({ type: "start_workflow", workflow }),
    shortcut: (shortcut) => void runShortcut(shortcut, o.current ? { channel: o.current.id } : {}).then((why) => why && o.say(whyWords(o.t, why))),
    run: (text) => runSlash(text, at.current!),
  };
}
