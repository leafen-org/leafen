// File › Language, as the original's: the languages a file may be written
// in, each by its own name, in the original's order, and the tag the engines
// write for it — the language words are checked in and hyphenated by.
import { named, type Line } from "./types";

const listed: [name: string, tag: string][] = [
  ["Afrikaans", "af-ZA"], ["Azərbaycan", "az-Latn-AZ"], ["Bahasa Indonesia", "id-ID"], ["Bahasa Melayu", "ms-MY"], ["Català", "ca-ES"],
  ["Čeština", "cs-CZ"], ["Cymraeg", "cy-GB"], ["Dansk", "da-DK"], ["Deutsch", "de-DE"], ["Schweizer Hochdeutsch", "de-CH"], ["Eesti", "et-EE"],
  ["English (Canada)", "en-CA"], ["English (United Kingdom)", "en-GB"], ["English (United States)", "en-US"], ["Español", "es-ES"],
  ["Español (Latinoamérica)", "es-419"], ["Euskara", "eu-ES"], ["Filipino", "fil-PH"], ["Français", "fr-FR"], ["Français (Canada)", "fr-CA"],
  ["Galego", "gl-ES"], ["Hrvatski", "hr-HR"], ["Isizulu", "zu-ZA"], ["Íslenska", "is-IS"], ["Italiano", "it-IT"], ["Kiswahili", "sw-KE"],
  ["Latviešu", "lv-LV"], ["Lietuvių", "lt-LT"], ["Magyar", "hu-HU"], ["Malti", "mt-MT"], ["Nederlands", "nl-NL"], ["Norsk (Nynorsk)", "nn-NO"],
  ["Norsk (Bokmål)", "nb-NO"], ["Oʻzbek", "uz-Latn-UZ"], ["Polski", "pl-PL"], ["Português (Brasil)", "pt-BR"], ["Português (Portugal)", "pt-PT"],
  ["Română", "ro-RO"], ["Shqip", "sq-AL"], ["Slovenčina", "sk-SK"], ["Slovenščina", "sl-SI"], ["Suomi", "fi-FI"], ["Svenska", "sv-SE"],
  ["Tiếng Việt", "vi-VN"], ["Türkçe", "tr-TR"], ["မြန်မာစာ", "my-MM"], ["беларуская", "be-BY"], ["Български", "bg-BG"], ["Қазақ", "kk-KZ"],
  ["Македонски", "mk-MK"], ["Монгол", "mn-MN"], ["Русский", "ru-RU"], ["Српски", "sr-Cyrl-RS"], ["Українська", "uk-UA"], ["Ελληνικά", "el-GR"],
  ["հայերեն", "hy-AM"], ["עברית", "he-IL"], ["اردو", "ur-PK"], ["العربية", "ar-SA"], ["فارسی", "fa-IR"], ["नेपाली", "ne-NP"], ["मराठी", "mr-IN"],
  ["हिन्दी", "hi-IN"], ["বাংলা", "bn-BD"], ["ਪੰਜਾਬੀ", "pa-IN"], ["অসমীয়া", "as-IN"], ["ગુજરાતી", "gu-IN"], ["தமிழ்", "ta-IN"], ["తెలుగు", "te-IN"],
  ["ಕನ್ನಡ", "kn-IN"], ["മലയാളം", "ml-IN"], ["සිංහල", "si-LK"], ["ไทย", "th-TH"], ["ລາວ", "lo-LA"], ["ქართულად", "ka-GE"], ["አማርኛ", "am-ET"],
  ["ខ្មែរ", "km-KH"], ["ଓଡ଼ିଆ", "or-IN"], ["中文（中国）", "zh-CN"], ["中文（台灣）", "zh-TW"], ["中文（香港）", "zh-HK"], ["日本語", "ja-JP"], ["한국어", "ko-KR"],
];

/** The list, each line running `command` with the language's tag as `param`. */
export const languageLines = (command: string, param: string): Line[] => listed.map(([name, tag]) => named(name, command, { [param]: tag }));
