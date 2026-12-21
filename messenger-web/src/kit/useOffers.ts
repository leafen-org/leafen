// What the workspace's apps offer people: the apps themselves, their
// commands ("/") and their shortcuts, on a message or anywhere; read as the
// apps change.
import { useCallback, useEffect, useState } from "react";

import { callMethod, list } from "../api";
import { useLive } from "../liveBus";
import { offerAppSteps } from "../workflow/appSteps";
import { SCREEN } from "./screen";

export type AppLine = {
  id: string; name: string; description?: string; image?: string; bot_user?: string; is_installed?: boolean; can_manage?: boolean; home?: boolean; messages?: boolean;
  // An app one talks with: an agent, or one of the AI apps.
  agent?: unknown; assistant?: boolean;
  // One that works in code channels: a person makes one of it from a message.
  code_channels?: boolean;
};
export type Offers = {
  apps: AppLine[];
  commands: { app_id: string; command: string; description?: string; usage_hint?: string }[];
  shortcuts: { app_id: string; callback_id: string; type: "global" | "message"; name: string; description?: string }[];
  known: boolean;
  why?: string;
};

export const NONE: Offers = { apps: [], commands: [], shortcuts: [], known: false };

export function useOffers(ready: boolean): Offers {
  const [offers, setOffers] = useState<Offers>(NONE);
  const load = useCallback(async () => {
    const answer = await callMethod("apps.list");
    // What couldn't be read leaves what there was.
    if (!answer.ok) return setOffers((now) => ({ ...now, why: answer.error }));
    offerAppSteps(list(answer, "steps") ?? []);
    setOffers({ apps: list(answer, "apps") ?? [], commands: list(answer, "commands") ?? [], shortcuts: list(answer, "shortcuts") ?? [], known: true });
  }, []);
  useEffect(() => {
    if (ready) void load();
  }, [ready, load]);
  useLive((event) => {
    if (ready && (event.type === "apps_changed" || event.type === "hello")) void load();
  });
  return offers;
}

/** An app's command run where it was written: why it couldn't be. */
export async function runCommand(command: string, text: string, channel: string): Promise<string | null> {
  const answer = await callMethod("apps.commands.run", { command, text, channel, screen: SCREEN });
  return answer.ok ? null : answer.error;
}

/** A shortcut picked, on a message or anywhere. */
export async function runShortcut(shortcut: { app_id: string; callback_id: string }, at: Record<string, string> = {}): Promise<string | null> {
  const answer = await callMethod("apps.shortcuts.run", { app_id: shortcut.app_id, callback_id: shortcut.callback_id, ...at, screen: SCREEN });
  return answer.ok ? null : answer.error;
}
