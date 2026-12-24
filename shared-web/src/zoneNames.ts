// The time zones' places in each of Leafen's languages ("Asia/Seoul": "서울"), as every app on the server that lists
// zones names them: a table a language, from the Unicode CLDR (scripts/generate-zone-city-names.mjs), each loaded on its
// own as a list is about to open.

/** The zones' places in a language, by the tz database's names for them. */
export type ZoneCities = Record<string, string>;

const tables = import.meta.glob<{ cities: ZoneCities }>(["./zoneCities/*.json", "!./zoneCities/manifest.json"], { import: "default" });

/** The zones' places in a language; none for a language without a table. */
export async function loadZoneCities(language: string): Promise<ZoneCities> {
  try {
    return (await tables[`./zoneCities/${language}.json`]?.())?.cities ?? {};
  } catch {
    return {};
  }
}

/** The older names CLDR keeps some zones under, by the ones they go by now. */
export const CLDR_ZONE_KEYS: Readonly<Record<string, string>> = {
  "Africa/Asmara": "Africa/Asmera",
  "America/Argentina/Buenos_Aires": "America/Buenos_Aires",
  "America/Argentina/Catamarca": "America/Catamarca",
  "America/Argentina/Cordoba": "America/Cordoba",
  "America/Argentina/Jujuy": "America/Jujuy",
  "America/Argentina/Mendoza": "America/Mendoza",
  "America/Atikokan": "America/Coral_Harbour",
  "America/Indiana/Indianapolis": "America/Indianapolis",
  "America/Kentucky/Louisville": "America/Louisville",
  "America/Nuuk": "America/Godthab",
  "Asia/Ho_Chi_Minh": "Asia/Saigon",
  "Asia/Kathmandu": "Asia/Katmandu",
  "Asia/Kolkata": "Asia/Calcutta",
  "Asia/Yangon": "Asia/Rangoon",
  "Atlantic/Faroe": "Atlantic/Faeroe",
  "Europe/Kyiv": "Europe/Kiev",
  "Pacific/Chuuk": "Pacific/Truk",
  "Pacific/Kanton": "Pacific/Enderbury",
  "Pacific/Pohnpei": "Pacific/Ponape",
};

/** A zone's place: a language's (`cities`), else the name its ID gives, as CLDR's root names a zone it has no city for ("Los Angeles"). */
export function zonePlace(zone: string, cities: ZoneCities): string {
  return cities[zone] ?? cities[CLDR_ZONE_KEYS[zone] ?? ""] ?? (zone.split("/").pop() ?? zone).replace(/_/gu, " ");
}
