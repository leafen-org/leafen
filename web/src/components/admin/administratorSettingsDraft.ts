import type { AdministratorSettings, AdministratorSettingsInput } from "@/administratorWire.generated";

/**
 * The server's settings as a change to save, holding what is saved now:
 * the settings page's draft, and the base of a change made elsewhere — a
 * place window's "장소 검색 켜기" (placeSearchTurnOn.ts) — which saves only
 * what it changes over it.
 */
export function settingsDraft(settings: AdministratorSettings): AdministratorSettingsInput {
  return {
    version: settings.version,
    revision: settings.revision,
    signupPolicy: settings.signupPolicy,
    signupContact: settings.signupContact,
    serverName: settings.serverName,
    memberAddPolicy: settings.memberAddPolicy,
    smtp: { ...settings.smtp, password: null, clearPassword: false },
    // Only what is saved: what the server shows about a provider (its
    // return address, one it had before) isn't the draft's.
    providers: {
      google: { enabled: settings.providers.google.enabled, clientId: settings.providers.google.clientId, clientSecret: null, clearSecret: false },
      // A server of an earlier release keeps OIDC here; later ones on an SSO connection (AdministratorEarlierOIDC.tsx).
      ...(settings.providers.oidc.connectionId === undefined ? { oidc: {
        enabled: settings.providers.oidc.enabled, name: settings.providers.oidc.name, issuer: settings.providers.oidc.issuer,
        clientId: settings.providers.oidc.clientId, scopes: settings.providers.oidc.scopes, clientSecret: null, clearSecret: false,
      } } : {}),
    },
    map: mapDraft(settings),
    placeSearch:placeSearchDraft(settings),
    updates: { enabled: settings.updates.enabled },
    sponsorCredit: { enabled: settings.sponsorCredit.enabled },
    switcherLists: { enabled: settings.switcherLists.enabled },
    readLog: { enabled: settings.readLog.enabled },
    // A server of an earlier release has no relay to turn off (lib/earlierServer.ts).
    ...(relayKept(settings) ? { pushRelay: { enabled: settings.pushRelay.enabled } } : {}),
  };
}

/** Whether the server keeps the phone apps' push relay switch: a server of an earlier release says nothing of it. */
export function relayKept(settings: Partial<AdministratorSettings>): boolean {
  return settings.pushRelay !== undefined;
}

export function placeSearchDraft(settings:AdministratorSettings): NonNullable<AdministratorSettingsInput["placeSearch"]> {
 return {enabled:settings.placeSearch.enabled,provider:settings.placeSearch.provider,endpoint:"",apiKey:"",apiKeyId:"",clearConfig:false};
}

export function mapDraft(settings: AdministratorSettings): NonNullable<AdministratorSettingsInput["map"]> {
  const { enabled, tileUrl, attribution, attributionUrl } = settings.map;
  return { enabled, tileUrl, attribution, attributionUrl };
}
