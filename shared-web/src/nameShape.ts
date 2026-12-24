// A name as the eye takes it, for telling whether one passes for another:
// "Lеafen" with a Cyrillic "е" reads as "Leafen". The server tells the same by
// the same letters (internal/app/app_platform_name_shape.go).

// Letters of other alphabets, and digits, drawn as a Latin letter is, before
// capitals are made small: a script's capital may look like a Latin letter its
// small one doesn't (Cyrillic В and в).
const DRAWN_ALIKE: Record<string, string> = {
  А: "a", В: "b", Е: "e", Ѕ: "s", І: "l", Ј: "j", К: "k", М: "m", Н: "h", О: "o", Р: "p", С: "c", Т: "t", У: "y", Х: "x", Ԁ: "d", Ԛ: "q", Ԝ: "w",
  а: "a", е: "e", ѕ: "s", і: "l", ј: "j", о: "o", р: "p", с: "c", у: "y", х: "x", ԁ: "d", ԛ: "q", ԝ: "w", һ: "h", ӏ: "l", Ӏ: "l",
  Α: "a", Β: "b", Ε: "e", Ζ: "z", Η: "h", Ι: "l", Κ: "k", Μ: "m", Ν: "n", Ο: "o", Ρ: "p", Τ: "t", Υ: "y", Χ: "x",
  α: "a", ι: "l", κ: "k", ν: "v", ο: "o", ρ: "p", υ: "u", χ: "x",
  օ: "o", ո: "n", ս: "u", ց: "g", ɑ: "a", ɡ: "g", ı: "l",
  I: "l", i: "l", "1": "l", "|": "l", "0": "o",
};

/** Its letters small and in their plain forms, look-alikes as the Latin ones, without spaces, marks over letters and what doesn't show. */
export function nameShape(name: string): string {
  const plain = name.normalize("NFKD").replace(/[\s\p{Mn}\p{Cf}]/gu, "");
  return [...plain].map((letter) => DRAWN_ALIKE[letter] ?? letter).join("").toLowerCase();
}
