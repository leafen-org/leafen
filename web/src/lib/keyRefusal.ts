import { LeafenApiError } from "@/apiTransport";

/**
 * Where an organization's key policy refuses a key now, as a list of keys
 * says it (internal/app/key_list_policy.go): "keysOff", keys turned off —
 * it works again once they are allowed —, or "keyDays", a key living past
 * the policy's days — a new one is made within them.
 */
export type KeyRefusal = "keysOff" | "keyDays";

/**
 * How a key living past the policy's days is made again: by connecting
 * again ("connect" — an agent connection, an OAuth connection or
 * integration), on its own page ("page" — an MCP token, an API token
 * connection), there on its page by refreshing its token ("here" — that
 * page's token card, beside the refresh button), or as a new one ("new" —
 * a personal access token); "refresh" is its page's refresh refused at the
 * press, keys turned off.
 */
export type KeyRefusalNext = "connect" | "page" | "here" | "new" | "refresh";

/** Its words' key under the settings' agents.keyRefused. */
export function keyRefusalWordsKey(refusal: KeyRefusal, next: KeyRefusalNext): string {
  if (next === "new") return refusal === "keysOff" ? "keysOffPersonalToken" : "keyDaysPersonalToken";
  if (next === "refresh") return "keysOffRefresh";
  if (refusal === "keysOff") return refusal;
  return next === "page" ? "keyDaysToken" : next === "here" ? "keyDaysHere" : refusal;
}

/** Whether the server refused a key's change for its organization's key policy. */
export function isKeyPolicyRefusal(failure: unknown) {
  return failure instanceof LeafenApiError && failure.code === "LEAFEN_USER_KEY_POLICY";
}
