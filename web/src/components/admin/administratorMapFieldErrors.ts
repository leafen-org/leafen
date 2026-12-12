import { administratorErrorCodes } from "@/administratorWire.generated";

/** A field of the map section (its tiles and its place search) a save can be refused for. */
export type MapSettingsField = "tileUrl" | "attribution" | "attributionUrl" | "provider" | "endpoint" | "apiKey" | "apiKeyId";

/** The field a refused save is about, and what is said under it. */
export type MapFieldError = { field: MapSettingsField; message: string };

const fieldOfCode: Record<string, { field: MapSettingsField; key: string }> = {
  [administratorErrorCodes.mapTileUrlInvalid]: { field: "tileUrl", key: "map.tileUrlInvalid" },
  [administratorErrorCodes.mapAttributionRequired]: { field: "attribution", key: "map.attributionRequired" },
  [administratorErrorCodes.mapAttributionUrlInvalid]: { field: "attributionUrl", key: "map.attributionUrlInvalid" },
  [administratorErrorCodes.placeSearchProviderRequired]: { field: "provider", key: "placeSearch.providerRequired" },
  [administratorErrorCodes.placeSearchEndpointInvalid]: { field: "endpoint", key: "placeSearch.endpointInvalid" },
  [administratorErrorCodes.placeSearchApiKeyRequired]: { field: "apiKey", key: "placeSearch.apiKeyRequired" },
  [administratorErrorCodes.placeSearchApiKeyIdRequired]: { field: "apiKeyId", key: "placeSearch.apiKeyIdRequired" },
};

/**
 * The map field a refused save names, said under that field (the server
 * names which one is missing or wrong); any other refusal is none of these.
 */
export function mapFieldErrorOf(code: string, t: (key: string) => string): MapFieldError | null {
  const found = fieldOfCode[code];
  return found ? { field: found.field, message: t(found.key) } : null;
}
