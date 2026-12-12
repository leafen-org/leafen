// Every reading of a typed number, day or time starts from the text a
// keyboard gives: a Japanese, Chinese or Korean input method often writes
// full-width "９５００００" and "２０２６／１２／４", an Arabic, Persian, Hindi
// or Thai keyboard its own digits ("٧٥٠", "۷۵۰", "७५०", "๗๕๐"). Read here, a
// number cell, a date or time field, a form's
// answer and a pasted cell all take any of them as the digits they are.

const DECIMAL_DIGIT = /\p{Nd}/u;
const PAST_ASCII = /[^\u0000-\u007f]/u;
const TYPED_FORMS = /[\p{Nd}！-～　٪-٬]/gu;
const digitValues = new Map<string, string>();

// Unicode encodes every set of decimal digits as runs of ten from its zero,
// some sets back to back (the mathematical digits): a digit is its distance
// from the start of its run, by tens.
function digitValue(digit: string) {
  let value = digitValues.get(digit);
  if (value === undefined) {
    const code = digit.codePointAt(0)!;
    let start = code;
    while (DECIMAL_DIGIT.test(String.fromCodePoint(start - 1))) start -= 1;
    value = String((code - start) % 10);
    digitValues.set(digit, value);
  }
  return value;
}

/**
 * Typed text with every decimal digit of any script as its ASCII digit, the
 * full-width forms of ASCII as ASCII ("－１，２３４．５" "-1,234.5", "１０：３０"
 * "10:30") and the ideographic space a space, and the Arabic decimal mark,
 * thousands mark and percent sign as ".", "," and "%" ("١٨٬٧٥٠٫٥" "18,750.5").
 * Everything else stays as typed.
 */
export function asciiDigitsText(text: string): string {
  if (!PAST_ASCII.test(text)) return text;
  return text.replace(TYPED_FORMS, (character) => {
    const code = character.codePointAt(0)!;
    if (code < 0x80) return character;
    if (code >= 0xff01 && code <= 0xff5e) return String.fromCharCode(code - 0xfee0);
    if (code === 0x3000) return " ";
    if (code === 0x066b) return ".";
    if (code === 0x066c) return ",";
    if (code === 0x066a) return "%";
    return digitValue(character);
  });
}
