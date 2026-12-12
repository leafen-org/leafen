import { i18next } from "@/i18n";

/**
 * The words a date typed after "@" is read by in a screen language
 * (mentionDateGrammar.ts), beside English's, which every screen reads too:
 * a day's word and its short form, "now", "next" and "last", the word
 * before a time ("at"), the words after a number that make it a year, a
 * month or a day, "remind" and "me". A word may stand in several forms,
 * each read alike ("I dag" and "i_dag"'s "i" and "dag" in Danish). The
 * weekdays', months' and the two halves of the day's names are the
 * language's own as the browser writes them. English and Korean read
 * their words as mentionTypedDate.ts says; a language not here reads
 * English's alone.
 */
export type MentionDateWords = {
  today: readonly string[];
  todayShort: readonly string[];
  tomorrow: readonly string[];
  tomorrowShort: readonly string[];
  yesterday: readonly string[];
  yesterdayShort: readonly string[];
  now: readonly string[];
  next: readonly string[];
  last: readonly string[];
  at: string;
  year: readonly string[];
  month: readonly string[];
  day: readonly string[];
  remind: readonly string[];
  me: string;
};

export const ENGLISH_DATE_WORDS: MentionDateWords = {
  today: ["today"], todayShort: ["td"], tomorrow: ["tomorrow"], tomorrowShort: ["tm"], yesterday: ["yesterday"],
  yesterdayShort: ["yd"], now: ["now"], next: ["next"], last: ["last"], at: "at", year: ["year"], month: ["month"],
  day: ["day"], remind: ["remind"], me: "me",
};

type Words = [today: string, todayShort: string, tomorrow: string, tomorrowShort: string, yesterday: string,
  yesterdayShort: string, now: string, next: string, last: string, at: string, year: string, month: string, day: string,
  remind: string, me: string];

// Each language's words in that order, a word's forms parted by "_".
const LANGUAGE_WORDS: Readonly<Record<string, Words>> = {
  ja: ["今日", "td", "明日", "tm", "昨日", "yd", "今", "次の", "前の", "に", "年", "月", "日", "リマインド", "自分"],
  fr: ["aujourd’hui", "auj", "demain", "dem", "hier", "hi", "maintenant", "prochain", "dernier", "à", "année", "mois", "jour",
    "rappel", "moi"],
  de: ["heute", "heute", "Morgen", "morgen", "gestern", "gestern", "jetzt", "nächsten", "letzten", "um", "Jahr", "Monat", "Tag",
    "erinnern", "mich"],
  // Spain's "siguiente" and Latin America's "próximo" both say "next".
  es: ["hoy", "hoy", "mañana", "mañ", "ayer", "ay", "ahora", "siguiente_próximo", "último", "a las", "año", "mes", "día",
    "recordar", "yo"],
  "pt-BR": ["hoje", "hj", "amanhã", "am", "ontem", "on", "agora", "próxima", "última", "às", "ano", "mês", "dia", "lembrar", "mim"],
  fi: ["Tänään", "tänään", "Huomenna", "huomenna", "Eilen", "eilen", "nyt", "seuraava", "viime", "aikaan", "Vuosi", "Kuukausi",
    "Päivä", "muistuta", "minä"],
  da: ["I dag", "i_dag", "I morgen", "i_morgen", "I går", "i_går", "nu", "Næste", "sidste", "kl.", "År", "Måned", "Dag", "Påmind",
    "Mig"],
  nl: ["vandaag", "vd", "morgen", "mo", "gisteren", "gi", "nu", "volgende", "vorige", "om", "jaar", "Maand", "dag", "herinner", "mij"],
  nb: ["I dag", "id", "I morgen", "im", "I går", "ig", "nå", "Neste", "siste", "kl.", "År", "Måned", "Dag", "Påminn meg", "Meg"],
  sv: ["idag", "idag", "imorgon", "imorgon", "igår", "igår", "nu", "nästa", "förra", "den/kl.", "år", "månad", "dag", "påminn", "mig"],
  "zh-Hans": ["今天", "今天", "明天", "明天", "昨天", "昨天", "现在", "下一个", "上一个", "时间", "年", "月", "日", "提醒", "我"],
  "zh-Hant": ["今天", "今天", "明天", "明天", "昨天", "昨天", "現在", "下一個", "上個", "在", "年", "月", "日", "提醒", "我"],
  id: ["hari ini", "hr ini", "besok", "bsk", "kemarin", "kmrn", "sekarang", "berikutnya", "lalu", "pukul", "tahun", "bulan", "hari",
    "ingatkan", "saya"],
  vi: ["hôm nay", "td", "ngày mai", "tm", "hôm qua", "hq", "bây giờ", "tiếp theo", "gần đây nhất", "lúc", "năm", "tháng", "ngày",
    "nhắc nhở", "tôi"],
  th: ["วันนี้", "วันนี้", "พรุ่งนี้", "พรุ่งนี้", "เมื่อวานนี้", "เมื่อวานนี้", "ตอนนี้", "ถัดไป", "ล่าสุด", "เวลา", "ปี", "เดือน", "วัน", "เตือน", "ฉัน"],
  he: ["היום", "היום", "מחר", "מחר", "אתמול", "אתמול", "עכשיו", "הבא", "האחרון", "ב-", "שנה", "חודש", "יום", "להזכיר", "אני"],
  ar: ["اليوم", "اليوم", "غداً", "غداً", "أمس", "أمس", "الآن", "التالي", "الأخير", "في", "سنة", "شهر", "من الأيام", "تذكير", "أنا"],
  it: ["oggi", "oggi", "domani", "domani", "ieri", "ieri", "ora", "successivo", "ultimo", "alle", "anno", "mese", "giorno",
    "promemoria", "io"],
};

const languageWords = new Map<string, MentionDateWords | null>();

/** The screen's language, or `language`, as the words above name it. */
export function mentionDateLanguage(language = i18next.resolvedLanguage ?? i18next.language ?? ""): string {
  return language;
}

/** A language's own words for a typed date, or null where it reads English's alone (English, Korean, the rest). */
export function mentionDateWords(language = mentionDateLanguage()): MentionDateWords | null {
  let found = languageWords.get(language);
  if (found === undefined) {
    const words = LANGUAGE_WORDS[language];
    const forms = (index: number) => words![index].split("_");
    found = words ? {
      today: forms(0), todayShort: forms(1), tomorrow: forms(2), tomorrowShort: forms(3), yesterday: forms(4),
      yesterdayShort: forms(5), now: forms(6), next: forms(7), last: forms(8), at: words[9], year: forms(10),
      month: forms(11), day: forms(12), remind: forms(13), me: words[14],
    } : null;
    languageWords.set(language, found);
  }
  return found;
}

/** Whether the screen language has words of its own, and its words for "now" and "remind", which a typed word may begin. */
export function ownNowAndRemindWords(language = mentionDateLanguage()): { reads: boolean; now: readonly string[]; remind: readonly string[] } {
  const words = mentionDateWords(language);
  return { reads: Boolean(words), now: words?.now ?? [], remind: words?.remind ?? [] };
}

/**
 * The "remind" a typed date begins with, then a space — English's or
 * Korean's, or the screen language's own, "me" after it or not ("remind
 * ", "erinnern mich ") — or null.
 */
export function typedRemindPrefix(typed: string, language = mentionDateLanguage()): string | null {
  const own = mentionDateWords(language);
  const remind = /^(remind|리마인더?)\s+/u.exec(typed);
  if (remind || !own) return remind?.[0] ?? null;
  for (const word of own.remind) {
    const lower = word.toLowerCase();
    if (!typed.startsWith(lower)) continue;
    const rest = /^\s+(?:(\S+)\s+)?/u.exec(typed.slice(lower.length));
    if (!rest) continue;
    return typed.slice(0, lower.length) + (rest[1] === own.me.toLowerCase() ? rest[0] : rest[0].replace(/\S+\s+$/u, ""));
  }
  return null;
}
