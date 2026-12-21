// An app as whoever looks after it sees it.
import { callMethod } from "../api";
import type { AppLine } from "../kit/useOffers";

export type Manifest = {
  display_information?: { name?: string; description?: string; long_description?: string; background_color?: string };
  features?: Record<string, unknown> & {
    app_home?: { home_tab_enabled?: boolean; messages_tab_enabled?: boolean; messages_tab_read_only_enabled?: boolean };
    bot_user?: { display_name?: string; always_online?: boolean };
    shortcuts?: { name: string; type: string; callback_id: string; description?: string }[];
    slash_commands?: { command: string; url?: string; description: string; usage_hint?: string; should_escape?: boolean }[];
    unfurl_domains?: string[];
    agent_view?: { agent_description?: string; suggested_prompts?: { title: string; message: string }[] };
    rich_previews?: { is_active?: boolean; entity_types?: string[] };
    user_connections?: { is_enabled?: boolean; auth_hosts?: string[] };
  };
  oauth_config?: { scopes?: { bot?: string[]; user?: string[]; bot_optional?: string[]; user_optional?: string[] }; redirect_urls?: string[]; pkce_enabled?: boolean };
  settings?: {
    is_mcp_enabled?: boolean;
    socket_mode_enabled?: boolean;
    org_deploy_enabled?: boolean;
    token_rotation_enabled?: boolean;
    app_level_token_rotation_enabled?: boolean;
    event_subscriptions?: { request_url?: string; bot_events?: string[]; user_events?: string[] };
    interactivity?: { is_enabled?: boolean; request_url?: string; message_menu_options_url?: string };
  };
  functions?: Record<string, { title?: string; description?: string }>;
};
export type Hook = { id: string; channel?: string; channel_name?: string; created: number; created_by?: string };
export type OwnApp = AppLine & {
  manifest: Manifest;
  // unread names those the server can no longer open: they are made anew.
  credentials: { client_id: string; client_secret: string; signing_secret: string; unread?: string[] };
  is_verified?: boolean;
  app_tokens?: number;
  collaborators: string[];
  // Why the reader may not install it, "" or none when they may, and
  // whether they asked the administrators to.
  may_not_install?: string;
  is_requested?: boolean;
  installation?: { id: string; installed: number; bot_scopes: string[]; user_scopes: string[]; is_behind: boolean; bot_user?: string; webhooks: Hook[];
    // Installed over the whole organization, and the workspaces it is added to.
    is_org?: boolean; team_ids?: string[] };
  created?: number;
  // The username its bot's display name makes, as Slack's "Default Name".
  bot_default_name?: string;
  // What it said of itself as an agent before it was switched off as one.
  kept_agent_view?: { agent_description?: string; suggested_prompts?: { title: string; message: string }[] };
  // Whether the reader may install it over their whole organization, and its name.
  can_install_org?: boolean;
  org_name?: string;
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
