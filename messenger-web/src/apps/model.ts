// An app as whoever looks after it sees it.
import { callMethod } from "../api";
import type { AppLine } from "../kit/useOffers";

export type Manifest = {
  display_information?: { name?: string; description?: string; long_description?: string; background_color?: string };
  features?: Record<string, unknown>;
  oauth_config?: { scopes?: { bot?: string[]; user?: string[] }; redirect_urls?: string[] };
  settings?: {
    socket_mode_enabled?: boolean;
    event_subscriptions?: { request_url?: string; bot_events?: string[]; user_events?: string[] };
    interactivity?: { is_enabled?: boolean; request_url?: string };
  };
};
export type Hook = { id: string; channel?: string; channel_name?: string; created: number };
export type OwnApp = AppLine & {
  manifest: Manifest;
  credentials: { client_id: string; client_secret: string; signing_secret: string };
  is_verified?: boolean;
  app_tokens?: number;
  collaborators: string[];
  // Why the reader may not install it, "" or none when they may, and
  // whether they asked the administrators to.
  may_not_install?: string;
  is_requested?: boolean;
  installation?: { id: string; installed: number; bot_scopes: string[]; user_scopes: string[]; is_behind: boolean; bot_user?: string; webhooks: Hook[] };
};
export type Problem = { code?: string; message: string; pointer?: string };

/** What an app begins with: a bot that may write where it is. */
export const firstManifest = (name: string): Manifest => ({
  display_information: { name },
  features: { app_home: { home_tab_enabled: false, messages_tab_enabled: true, messages_tab_read_only_enabled: false }, bot_user: { display_name: name, always_online: true } },
  oauth_config: { scopes: { bot: ["chat:write"] } },
  settings: { socket_mode_enabled: false },
});

/** Makes an app of a manifest (JSON or YAML): its ID, or what was wrong. */
export async function makeApp(manifest: string): Promise<{ id: string } | { why: string; problems: Problem[] }> {
  const answer = await callMethod("apps.manifest.create", { manifest });
  if (answer.ok) return { id: String(answer.app_id) };
  return { why: answer.error, problems: ((answer as Record<string, unknown>).errors as Problem[]) ?? [] };
}
