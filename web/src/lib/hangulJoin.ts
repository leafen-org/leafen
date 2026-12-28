// Korean letters typed one after another, joined into the syllables a two-set keyboard's input method makes of them.
const LEADS = "ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ";
const VOWELS = "ㅏㅐㅑㅒㅓㅔㅕㅖㅗㅘㅙㅚㅛㅜㅝㅞㅟㅠㅡㅢㅣ";
const TAILS = " ㄱㄲㄳㄴㄵㄶㄷㄹㄺㄻㄼㄽㄾㄿㅀㅁㅂㅄㅅㅆㅇㅈㅊㅋㅌㅍㅎ";
// The letters two keys make.
const TWO_KEYS: Record<string, string> = {
  "ㅘ": "ㅗㅏ", "ㅙ": "ㅗㅐ", "ㅚ": "ㅗㅣ", "ㅝ": "ㅜㅓ", "ㅞ": "ㅜㅔ", "ㅟ": "ㅜㅣ", "ㅢ": "ㅡㅣ",
  "ㄳ": "ㄱㅅ", "ㄵ": "ㄴㅈ", "ㄶ": "ㄴㅎ", "ㄺ": "ㄹㄱ", "ㄻ": "ㄹㅁ", "ㄼ": "ㄹㅂ", "ㄽ": "ㄹㅅ", "ㄾ": "ㄹㅌ", "ㄿ": "ㄹㅍ", "ㅀ": "ㄹㅎ", "ㅄ": "ㅂㅅ",
};
const MADE_OF = new Map(Object.entries(TWO_KEYS).map(([letter, keys]) => [keys, letter]));
const FIRST = 0xac00, LAST = 0xd7a3;

/** The keys that type a letter or a syllable; any other character is its own. */
function keysOf(character: string): string[] {
  const code = character.charCodeAt(0) - FIRST;
  if (code < 0 || character.charCodeAt(0) > LAST) return [...TWO_KEYS[character] ?? character];
  const tail = TAILS[code % 28];
  return [LEADS[Math.floor(code / 588)], ...keysOf(VOWELS[Math.floor(code % 588 / 28)]), ...(tail === " " ? [] : keysOf(tail))];
}

/** `text` with its Korean letters joined as they would be typed in one go: "ㄱㅏ나" is "가나". */
export function joinHangul(text: string): string {
  let joined = "", lead = "", vowel = "", tail = "";
  const end = () => {
    joined += lead && vowel ? String.fromCharCode(FIRST + (LEADS.indexOf(lead) * 21 + VOWELS.indexOf(vowel)) * 28 + Math.max(0, TAILS.indexOf(tail || " "))) : lead + vowel;
    lead = vowel = tail = "";
  };
  for (const key of [...text].flatMap(keysOf)) {
    if (VOWELS.includes(key)) {
      const both = tail ? undefined : MADE_OF.get(vowel + key);
      if (tail) {
        // The tail's last key goes on as the next syllable's lead.
        const keys = keysOf(tail), next = keys.pop()!;
        tail = keys.join("");
        end();
        lead = next;
        vowel = key;
      } else if (!vowel) vowel = key;
      else if (both) vowel = both;
      else { end(); vowel = key; }
    } else if (LEADS.includes(key)) {
      const both = tail ? MADE_OF.get(tail + key) : TAILS.includes(key) ? key : undefined;
      if (lead && vowel && both) tail = both;
      else { end(); lead = key; }
    } else { end(); joined += key; }
  }
  end();
  return joined;
}
