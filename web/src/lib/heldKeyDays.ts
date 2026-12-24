import { useEffect, useState } from "react";
import { api } from "@/api";
import type { MCPConnectionListKeyDays } from "@/mcpConnectionListWire.generated";
import { PERSONAL_ACCESS_TOKEN_LIFETIMES, type PersonalAccessTokenLifetime } from "@/lib/personalAccessTokens";
import type { Session } from "@/types";

/**
 * How long an agent's key lasts: a personal access token's lifetimes, then
 * none — "never", a key that works until its person disconnects it
 * (internal/app/mcp_token_lifetime.go). A personal access token keeps its
 * five.
 */
export type AgentKeyLifetime = PersonalAccessTokenLifetime | "never";

/** Each lifetime's days, as the server counts them. */
const LIFETIME_DAYS: Record<PersonalAccessTokenLifetime, number> = { "7d": 7, "30d": 30, "90d": 90, "180d": 180, "1y": 365 };

/**
 * The days an organization holds a key to, from the connection list's
 * `keyDays` (internal/app/mcp_connection_list_key_days.go): for one
 * workspace's key that workspace's, for an agent connection — which reaches
 * all the person's workspaces — the fewest of them; 0 when none holds keys.
 */
export function heldKeyDays(keyDays: MCPConnectionListKeyDays[] | undefined, workspaceId?: string) {
  const held = (keyDays ?? []).filter((entry) => !workspaceId || entry.workspaceId === workspaceId).map((entry) => entry.days);
  return held.length ? Math.min(...held) : 0;
}

/**
 * The lifetimes a key may be given where keys are held to `days` (0: all);
 * the shortest stays when none fits. An agent's key (`endless`) is offered
 * no expiry last, only where no organization holds keys to days.
 */
export function keyLifetimesWithin(days: number): PersonalAccessTokenLifetime[];
export function keyLifetimesWithin(days: number, endless: boolean): AgentKeyLifetime[];
export function keyLifetimesWithin(days: number, endless = false): AgentKeyLifetime[] {
  const within = PERSONAL_ACCESS_TOKEN_LIFETIMES.filter((lifetime) => !days || LIFETIME_DAYS[lifetime] <= days);
  if (!within.length) return [PERSONAL_ACCESS_TOKEN_LIFETIMES[0]];
  return endless && !days ? [...within, "never"] : within;
}

/** The lifetime chosen if it is offered, else the longest offered: what a key made now gets. */
export function keyLifetimeOffered(chosen: PersonalAccessTokenLifetime, days: number): PersonalAccessTokenLifetime;
export function keyLifetimeOffered(chosen: AgentKeyLifetime, days: number, endless: boolean): AgentKeyLifetime;
export function keyLifetimeOffered(chosen: AgentKeyLifetime, days: number, endless = false): AgentKeyLifetime {
  const offered = keyLifetimesWithin(days, endless);
  return offered.includes(chosen) ? chosen : offered[offered.length - 1];
}

const KEY_DAYS_CHANGED = "leafen:key-days-changed";

/**
 * Says that an organization's key policy changed here, so every screen
 * offering a key's lifetimes reads its days again (useHeldKeyDays), and one
 * listing keys whether the policy takes them (onKeyDaysChanged).
 */
export function announceKeyDaysChanged() {
  window.dispatchEvent(new Event(KEY_DAYS_CHANGED));
}

/** Calls `listener` once an organization's key policy changed in this window; returns the way to stop. */
export function onKeyDaysChanged(listener: () => void) {
  window.addEventListener(KEY_DAYS_CHANGED, listener);
  return () => window.removeEventListener(KEY_DAYS_CHANGED, listener);
}

/**
 * The days an organization of any of the person's workspaces — or of the one
 * named — holds keys to: what an agent connection, or a token of that
 * workspace, made there gets at most. 0 until read, or when none holds keys.
 * Every screen that offers a key's lifetimes reads them here, as it opens
 * and again when an organization's key policy changes in this window, so
 * its choices and words follow at once what the server then gives a key
 * (2026-12-08: the settings' agent key line kept offering "no expiry", and
 * the key form a year, under a policy just set to 30 days, until reopened).
 */
export function useHeldKeyDays(session: Session, workspaceId?: string) {
  const [days, setDays] = useState(0);
  const [reads, setReads] = useState(0);
  useEffect(() => onKeyDaysChanged(() => setReads((count) => count + 1)), []);
  useEffect(() => {
    const controller = new AbortController();
    void api.listMCPConnections(session, undefined, 1, controller.signal)
      .then((page) => { if (!controller.signal.aborted) setDays(heldKeyDays(page.keyDays, workspaceId)); }, () => undefined);
    return () => controller.abort();
  }, [session, workspaceId, reads]);
  return days;
}
