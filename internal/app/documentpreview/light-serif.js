// East Asian text with serifs in the light view (light.js): a Word file or a
// deck names 바탕, ＭＳ 明朝, 宋体, 新細明體 …, and the face with serifs the
// editor draws it with is megabytes, read as the file opens (light-fonts.js)
// — or never, where the server has no editors. Until it comes the text went
// on to the face of the Latin font named before it, a sans (light.css), so a
// letter set in a serif read as one in a sans for as long as the faces took.
// Each list that names such a font gets the computer's own face of its kind
// and country ahead of the others instead (light.css: Batang, AppleMyungjo,
// Hiragino Mincho, Songti …), for its East Asian letters alone; the editor's
// face goes before it once it is there. A computer with none draws it as
// before.

/** What every family the light view adds for East Asian letters is called by first: none of them is a file's own font. */
export const ADDED = "Leafen East Asian";

// The fonts with serifs Office files name, by what their names say, and the family (light.css) that stands for each.
// Korean's after the others: 楷 and 宋 are in no Korean font's name.
const SERIFS = [
  { family: `${ADDED} Serif JP`, names: /明朝|mincho/iu },
  { family: `${ADDED} Serif TC`, names: /細明|標楷|mingliu|dfkai|kaiu/iu },
  { family: `${ADDED} Serif SC`, names: /宋|楷|simsun|fangsong|kaiti/iu },
  { family: `${ADDED} Serif KR`, names: /바탕|명조|궁서|batang|myeongjo|myungjo|gungsuh/iu },
];
const EAST_ASIAN_NAME = /[ᄀ-ᇿ぀-ヿ㐀-䶿一-鿿가-힣]|gulim|dotum|malgun|gothic|meiryo|jhenghei|yahei|simhei|dengxian/iu;
const serifOf = (name) => SERIFS.find(({ names }) => names.test(name))?.family;

/**
 * The font of a list its East Asian letters are set in. A list names the Latin letters' font first and the East Asian
 * ones' after it, and a font of both once: where the first is an East Asian font and another follows, that one is.
 */
export function eastAsianOf(families, isEastAsian) {
  const named = families.filter(isEastAsian);
  return named.length > 1 && named[0] === families[0] ? named[1] : named[0];
}

/** A font list's families, by their names alone. */
export const familiesOf = (list) => list.split(",").map((family) => family.trim().replace(/^["']|["']$/gu, "")).filter(Boolean);

/** A font list with the computer's own face with serifs ahead of it, where its East Asian letters are set in such a font; any other as it was. */
export function withSerif(list) {
  if (!list || list.includes(ADDED)) return list;
  const own = eastAsianOf(familiesOf(list), (name) => serifOf(name) !== undefined || EAST_ASIAN_NAME.test(name));
  const family = own && serifOf(own);
  return family ? `"${family}", ${list}` : list;
}
