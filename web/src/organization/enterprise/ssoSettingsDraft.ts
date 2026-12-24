// An SSO connection's settings as a dialog edits them — its logins', and how
// its groups claim fills its company groups. A save names only the settings
// changed in it, and the server keeps the rest as they are when the save is
// written (organization/enterprise_oidc_config.go, enterprise_saml_config.go,
// connection_groups_claim.go): a setting another administrator changed while
// the dialog was open isn't put back to what the dialog read. While it is
// open, a setting it hasn't changed shows what the server holds now.

const same = (one: unknown, other: unknown) => (one ?? "") === (other ?? "");

/** The settings of keys that the draft holds differently from what the dialog opened on (base). */
export function changedSettings<T extends object, K extends keyof T>(base: T, draft: T, keys: readonly K[]): Partial<Pick<T, K>> {
  const changes: Partial<Pick<T, K>> = {};
  for (const key of keys) if (!same(base[key], draft[key])) changes[key] = draft[key];
  return changes;
}

/** The draft once the settings read anew (current): what it hadn't changed from base takes their values. */
export function followedSettings<T extends object>(base: T, draft: T, current: T, keys: readonly (keyof T)[]): T {
  const next = { ...draft };
  for (const key of keys) if (same(base[key], draft[key])) next[key] = current[key];
  return next;
}
