// The time zones a profile offers: west to east, each by its offset from UTC in
// standard time and the places it is named for, in the reader's language
// (shared-web zoneNames.ts), a zone people know by a name of its own by that
// too ("Pacific Time (Los Angeles)"); the tz database's name for the first
// place is what is kept.
import { useEffect, useMemo, useState } from "react";
import { listed } from "@leafen/shared-web/sentenceGap";
import { loadZoneCities, zonePlace, type ZoneCities } from "@leafen/shared-web/zoneNames";

/** Each zone, its offset and the places that keep its clock, itself first; "*" before one with a name of its own. */
const ZONES: [offset: string, places: string][] = [
  ["-11:00", "Pacific/Midway Pacific/Pago_Pago"],
  ["-10:00", "America/Adak"],
  ["-10:00", "Pacific/Honolulu"],
  ["-09:30", "Pacific/Marquesas"],
  ["-09:00", "*America/Anchorage"],
  ["-08:00", "America/Tijuana"],
  ["-08:00", "*America/Los_Angeles"],
  ["-07:00", "America/Phoenix America/Vancouver America/Whitehorse"],
  ["-07:00", "America/Mazatlan"],
  ["-07:00", "*America/Denver"],
  ["-06:00", "America/Guatemala America/Costa_Rica America/El_Salvador America/Managua America/Tegucigalpa"],
  ["-06:00", "*America/Chicago"],
  ["-06:00", "America/Chihuahua"],
  ["-06:00", "Pacific/Easter"],
  ["-06:00", "America/Mexico_City America/Monterrey"],
  ["-06:00", "America/Regina America/Edmonton"],
  ["-05:00", "America/Bogota America/Lima America/Guayaquil America/Winnipeg"],
  ["-05:00", "America/Cancun"],
  ["-05:00", "*America/New_York"],
  ["-05:00", "America/Port-au-Prince"],
  ["-05:00", "America/Havana"],
  ["-05:00", "America/Indiana/Indianapolis"],
  ["-04:00", "America/Asuncion"],
  ["-04:00", "*America/Halifax"],
  ["-04:00", "America/Caracas"],
  ["-04:00", "America/Cuiaba"],
  ["-04:00", "America/La_Paz America/Guyana America/Manaus America/Puerto_Rico"],
  ["-04:00", "America/Santiago"],
  ["-04:00", "America/Grand_Turk"],
  ["-03:30", "America/St_Johns"],
  ["-03:00", "America/Araguaina"],
  ["-03:00", "America/Sao_Paulo"],
  ["-03:00", "America/Cayenne America/Fortaleza"],
  ["-03:00", "America/Argentina/Buenos_Aires"],
  ["-03:00", "America/Nuuk"],
  ["-03:00", "America/Montevideo"],
  ["-03:00", "America/Miquelon"],
  ["-03:00", "America/Bahia"],
  ["-02:00", "America/Noronha"],
  ["-01:00", "Atlantic/Azores"],
  ["-01:00", "Atlantic/Cape_Verde"],
  ["", "Africa/Casablanca"],
  ["", "Europe/London Europe/Dublin Europe/Lisbon"],
  ["", "Atlantic/Reykjavik Africa/Monrovia"],
  ["+01:00", "Europe/Berlin Europe/Amsterdam Europe/Rome Europe/Stockholm Europe/Vienna Europe/Zurich"],
  ["+01:00", "Europe/Budapest Europe/Belgrade Europe/Bratislava Europe/Ljubljana Europe/Prague"],
  ["+01:00", "Europe/Paris Europe/Brussels Europe/Copenhagen Europe/Madrid"],
  ["+01:00", "Europe/Warsaw Europe/Sarajevo Europe/Skopje Europe/Zagreb"],
  ["+01:00", "Africa/Lagos Africa/Kinshasa"],
  ["+01:00", "Africa/Windhoek"],
  ["+02:00", "Europe/Bucharest Europe/Athens"],
  ["+02:00", "Asia/Beirut"],
  ["+02:00", "Africa/Cairo"],
  ["+02:00", "Asia/Damascus"],
  ["+02:00", "Asia/Hebron Asia/Gaza"],
  ["+02:00", "Africa/Johannesburg Africa/Harare"],
  ["+02:00", "Europe/Helsinki Europe/Kyiv Europe/Riga Europe/Sofia Europe/Tallinn Europe/Vilnius"],
  ["+02:00", "Asia/Jerusalem"],
  ["+02:00", "Europe/Kaliningrad"],
  ["+02:00", "Africa/Tripoli"],
  ["+03:00", "Asia/Amman"],
  ["+03:00", "Asia/Baghdad"],
  ["+03:00", "Europe/Istanbul"],
  ["+03:00", "Asia/Riyadh Asia/Kuwait"],
  ["+03:00", "Europe/Minsk"],
  ["+03:00", "Europe/Moscow"],
  ["+03:00", "Africa/Nairobi"],
  ["+03:30", "Asia/Tehran"],
  ["+04:00", "Asia/Dubai Asia/Muscat"],
  ["+04:00", "Europe/Astrakhan Europe/Ulyanovsk Europe/Volgograd"],
  ["+04:00", "Asia/Baku"],
  ["+04:00", "Europe/Samara"],
  ["+04:00", "Indian/Mauritius"],
  ["+04:00", "Asia/Tbilisi"],
  ["+04:00", "Asia/Yerevan"],
  ["+04:30", "Asia/Kabul"],
  ["+05:00", "Asia/Tashkent Asia/Ashgabat"],
  ["+05:00", "Asia/Yekaterinburg"],
  ["+05:00", "Asia/Karachi"],
  ["+05:00", "Asia/Almaty"],
  ["+05:30", "Asia/Kolkata"],
  ["+05:30", "Asia/Colombo"],
  ["+05:45", "Asia/Kathmandu"],
  ["+06:00", "Asia/Dhaka"],
  ["+06:30", "Asia/Yangon"],
  ["+07:00", "Asia/Novosibirsk"],
  ["+07:00", "Asia/Bangkok Asia/Ho_Chi_Minh Asia/Jakarta"],
  ["+07:00", "Asia/Barnaul"],
  ["+07:00", "Asia/Hovd"],
  ["+07:00", "Asia/Krasnoyarsk"],
  ["+07:00", "Asia/Tomsk"],
  ["+08:00", "Asia/Shanghai Asia/Hong_Kong Asia/Urumqi"],
  ["+08:00", "Asia/Irkutsk"],
  ["+08:00", "Asia/Singapore Asia/Kuala_Lumpur"],
  ["+08:00", "Australia/Perth"],
  ["+08:00", "Asia/Taipei"],
  ["+08:00", "Asia/Ulaanbaatar"],
  ["+08:30", "Asia/Pyongyang"],
  ["+08:45", "Australia/Eucla"],
  ["+09:00", "Asia/Chita"],
  ["+09:00", "Asia/Tokyo"],
  ["+09:00", "Asia/Seoul"],
  ["+09:00", "Asia/Yakutsk"],
  ["+09:30", "Australia/Adelaide"],
  ["+09:30", "Australia/Darwin"],
  ["+10:00", "Australia/Brisbane"],
  ["+10:00", "Australia/Sydney Australia/Melbourne"],
  ["+10:00", "Pacific/Port_Moresby Pacific/Guam"],
  ["+10:00", "Australia/Hobart"],
  ["+10:00", "Asia/Vladivostok"],
  ["+10:30", "Australia/Lord_Howe"],
  ["+11:00", "Pacific/Bougainville"],
  ["+11:00", "Asia/Srednekolymsk"],
  ["+11:00", "Asia/Magadan"],
  ["+11:00", "Pacific/Norfolk"],
  ["+11:00", "Asia/Sakhalin"],
  ["+11:00", "Pacific/Guadalcanal Pacific/Noumea"],
  ["+12:00", "Asia/Kamchatka Asia/Anadyr"],
  ["+12:00", "Pacific/Auckland"],
  ["+12:00", "Pacific/Fiji"],
  ["+12:45", "Pacific/Chatham"],
  ["+13:00", "Pacific/Tongatapu"],
  ["+13:00", "Pacific/Apia"],
  ["+14:00", "Pacific/Kiritimati"],
];

/** What people call a zone by itself ("Pacific Time", "태평양 시간"), in a language the browser has it in; "" where it has none but the offset. */
function ownName(zone: string, language: string): string {
  if (!Intl.DateTimeFormat.supportedLocalesOf(language).length) return "";
  const name = new Intl.DateTimeFormat(language, { timeZone: zone, timeZoneName: "longGeneric" }).formatToParts(new Date()).find((part) => part.type === "timeZoneName")?.value ?? "";
  return /\d/u.test(name) ? "" : name;
}

const none: ZoneCities = {};
/** The places in the reader's language, once they have come: till then by the names the zones' IDs give. */
export function useZoneCities(language: string): ZoneCities {
  const [held, setHeld] = useState<{ language: string; cities: ZoneCities }>({ language: "", cities: {} });
  useEffect(() => {
    let live = true;
    void loadZoneCities(language).then((cities) => live && setHeld({ language, cities }));
    return () => void (live = false);
  }, [language]);
  return held.language === language ? held.cities : none;
}

const zoneOf = (places: string) => places.replace("*", "").split(" ")[0]!;

/** The zones a person may pick, in the reader's language; their own first
 * when the list doesn't have it (one a device elsewhere set), named by its
 * place at its offset now. */
export function useZoneChoices(current: string, language: string): { value: string; label: string }[] {
  const cities = useZoneCities(language);
  return useMemo(() => zoneChoices(current, language, cities), [current, language, cities]);
}

function zoneChoices(current: string, language: string, cities: ZoneCities): { value: string; label: string }[] {
  const choices = ZONES.map(([offset, places]) => {
    const zone = zoneOf(places);
    const named = listed(places.replace("*", "").split(" ").map((each) => zonePlace(each, cities)), language);
    const own = places.startsWith("*") ? ownName(zone, language) : "";
    return { value: zone, label: `(UTC${offset}) ${own ? `${own} (${named})` : named}` };
  });
  if (!current || choices.some(({ value }) => value === current)) return choices;
  let offset = "";
  try {
    const named = new Intl.DateTimeFormat("en-US", { timeZone: current, timeZoneName: "longOffset" }).formatToParts(new Date()).find((part) => part.type === "timeZoneName")?.value ?? "GMT";
    offset = named === "GMT" ? "" : named.slice(3);
  } catch {
    return choices;
  }
  return [{ value: current, label: `(UTC${offset}) ${zonePlace(current, cities)}` }, ...choices];
}
