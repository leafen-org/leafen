// Gives the text in a PDF the spreadsheet engine prints or exports fonts that
// have its letters. The engine sets every character its standard fonts lack
// in one font it doesn't embed: a Type0 font of the Adobe-GB1 (Chinese)
// collection, addressed through the UniGB-UTF16-H map, every letter a full em
// wide — so a viewer drew none of the Hangul ("1분기" printed as "1"),
// dropped the kanji and traditional characters outside the simplified set,
// and spaced Cyrillic and Greek a full em apart.
//
// Handed fonts (withEmbeddedLetters — Noto Sans KR, the font the word
// processor and the presentations embed, then Noto Sans, Noto Sans Thai and
// Noto Sans Devanagari for the letters it lacks), each letter of the Chinese
// font's runs is set in the first of them that has it — the part of that
// font the text draws, embedded (pdf-embed.js) — at the font's own width; a
// word of Latin, Greek or Cyrillic letters stays in one font, the first that
// has every letter of it. A line that comes out narrower keeps its place in
// its cell, its underline and strikethrough going with its text
// (pdf-lines.js). Letters are set one after another as the fonts draw them
// on their own, but Devanagari and Thai, whose letters change shape, order
// and place by their neighbours, as the font's rules set them
// (pdf-shaping.js). The letters
// none has, and every letter without the fonts (withLetterFonts), are set in
// the collection of their run's language, through a UTF-16 map and not
// embedded (the viewer draws them with a font of the computer's for that
// language): a run with Hangul in Adobe-Korea1 (Hangul, hanja, kana and the
// Korean symbols), else a run with kana in Adobe-Japan1, as is a Japanese
// kanji the fonts lack. Other runs keep the Chinese font, whose collection
// has the simplified characters the other two lack. Each is full-width at
// the same advance, so that text keeps the engine's layout. Letters of
// scripts neither a font nor such a collection has stay as the engine left
// them, unprinted.
//
// The engine sets those letters in one face, a bold or italic cell's too.
// Where a run is bold (pdf-cells.js), its letters are set in the bold faces
// handed with the fonts, and those without one drawn bold: filled and
// outlined in their colour, a thirtieth of the size wide. Where it is
// italic, its letters are slanted as the engine's oblique faces are, 12°,
// by a text matrix of their own from where the run starts — read from the
// line's start and the widths of what comes before it on the line, so a run
// after a letter of unknown width stays upright.
//
// The fix is an update appended to the file, as PDF allows: the new fonts,
// and each page whose text changed with its content stream and its fonts
// written again. The engine's file is left as it is when it isn't one this
// knows — no such font, a cross-reference stream, a compressed page.

import { cellBlocks } from "./pdf-cells.js";
import { allFaces, embeddedObjects, facesOf, subsetOf } from "./pdf-embed.js";
import { byteText, codeUnits, contentTokens, pageOrder, readObject, readTable } from "./pdf-file.js";
import { givenWidth, lineAlong, lineShift, literalBytes, standardWidth } from "./pdf-lines.js";
import { isShaped, shapeIn, shownShaped } from "./pdf-shaping.js";

/** The collections a run may move to: the resource name, which runs, and the font's objects. */
const collections = [
  {
    name: "LeafenKorea1",
    holds: (unit) => (unit >= 0x1100 && unit <= 0x11ff) || (unit >= 0x3130 && unit <= 0x318f)
      || (unit >= 0x3200 && unit <= 0x321e) || (unit >= 0x3260 && unit <= 0x327f)
      || (unit >= 0xa960 && unit <= 0xa97f) || (unit >= 0xac00 && unit <= 0xd7ff)
      || (unit >= 0xffa0 && unit <= 0xffdc) || unit === 0xffe6,
    font: { base: "HYGoThic-Medium", map: "UniKS-UTF16-H", ordering: "Korea1", supplement: 2 },
  },
  {
    name: "LeafenJapan1",
    holds: (unit) => (unit >= 0x3040 && unit <= 0x30ff) || (unit >= 0x31f0 && unit <= 0x31ff) || (unit >= 0xff66 && unit <= 0xff9f),
    font: { base: "KozGoPr6N-Medium", map: "UniJIS-UTF16-H", ordering: "Japan1", supplement: 6 },
  },
];

/**
 * The kanji of Japan's standard set (JIS X 0208) that neither the simplified
 * Chinese one (GB 2312) nor the embedded Noto Sans KR has: a run's letter of
 * these the fonts lack is set in Adobe-Japan1, not left in the Chinese
 * collection, which a viewer draws only the simplified set of.
 */
const japaneseKanji = new Set([
  "丗両丼乕乢亊仏仭伜併価侫侭俤俥倶倹偐偽働僣儖冐冦冨冩冴処凧凪凾刄刋刔剏剣剤剰剱剳劔労劵劼勗勧匳卆単厰収叺呉咾哘哢唖唸啅啌啝営嗹噐",
  "噛嚊嚔嚠嚢囎囓囘囲圀圏圦圧圷圸坿垉垪垰垳埀埓埖埣堽塁塰塲増墸墹壊壌壗壥壱壷壼変夘奨妛姶娚娯婬嫐嬢嬬嬶宍寉寳対専尓尭屓屶岶岻岼峅峇",
  "峺崋崚嵒嵜嵳嵶嶌嶐嶬巌巣帋帯帰幗幤幵庁廃廰廸廼弉弌弍弐弖弸彁彜徃従徴忰怐怱怺恷悩惣愡愽慥慯憇懍懐懴戉戝戯戸戻払扠抂抜択拝拠挙挧挿",
  "捜掫掲掵掻揺摂摎摶撃撹擶擽攅攜斈斎旙旛昿暁暃暦暼曵曽朏朖朷朸朿杁杙杢杣杤枅枠枡枦枩枴枹柆柎柤柧柮栂栫桍桙桜桝桟梍梹梺梼棆棔棡棯椈",
  "椌椚椛椡椢椣椥椦椨椪楜楴楾榁榊榠様槙槝槞槫樌樢樮樶橸檪檸櫁櫑櫺欅欝欟歓歳歴殕殱殻毎毟汢汳沺浄涙涜淕渇渉渋渓渕渮湶満溂溌滝潅澀澑瀬",
  "焔焼熕燗燵爼犠犲狆狛猟猯獏獣珎珱璢瓧瓰瓱瓸甅甼畄畆畉畍畩畭畳畷疂疉痩痾癪皰皷皹眤瞶砕砠砿硲硴碆碕碪碯碵磆礇礦秡稲稾穃穏穐穣窰竃竍",
  "竏竒竓竕竚竡竰笂笶筰筴筺箆箘箟篏篭篶簍簑簓簔簗簣籏籖籘籵粂粋粐粛粡粫粭糀糂糎糒糘紿絋絎絏絽綉継綛綟綯緑緒緕緤緲縁縄縅縒縦縺繊繋繍",
  "繝繦繧繻繿纃纉纎纐纒罧羃羣羮翆聟聢聨聴聹肬脳腟膓膕膤臈臉臓舉舎舗舩舮艝艢苙茖茘荅荘荵莇莵菎菷萓萠萢萪葎葢葮葹蒄蓙蔵蕀蕚蕷薈薐薬藾",
  "蘓蘰蚫蛍蛯蝋蝪蝿蟐蟶蠎蠏蠧衂衵袙袮袰袵袿裃裄裲褝褞襃襌襷覊覦覧詒説読諌諚諢謡譛譲讙谺豼貎貭貮賍賎賺赱跿蹐躄躰軅軈軛軣軽輊輌輙轌轜",
  "辧辷辺込迚迯逓逧逹遅遖邉郤郷酔酘酳醂醗醤醸釈釖釛釟釡釶釼鈎鈩鈬鉈鉚鉱銭鋩鋭鋳録錵錺錻鍄鍖鍠鎮鎹鏐鏥鐇鐚鐡鑁鑓鑚钁閂閇閖閙閧閲闘陏",
  "陥陦険隠隲雑雫霊霤靤靫靱靹鞆鞐鞜鞳韈頚頬頴頽顏顛颪飃飩飲餅餝餡餤餾馼駆駲騒験騨驫骭髄髞髢髪髱髷鮖鮠鮴鯀鯏鯑鯒鯡鯣鯰鯱鯲鯵鰄鰆鰉鰔",
  "鰛鰡鰰鱆鱈鱚鱶鳫鳬鳰鴎鴪鴫鴬鴾鴿鵆鵈鵐鵙鵜鵤鵺鶇鶏鶫鶲鶺鷆鷏鷭鷯鹸麁麕麭麹麺麼黒黙鼕鼡齏齢齣",
].join(""));

const japan1 = collections.find((collection) => collection.name === "LeafenJapan1");

/** How far an italic run's letters lean: the tangent of the standard oblique faces' 12°. */
const SLANT = "0.2126";

/** The letters of the scripts one font draws alike, Latin, Greek and Cyrillic, and the marks they take. */
const alike = /[\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}\p{Script=Inherited}]/u;

/**
 * A run's letters in pieces of one face each and pieces no face has, in
 * order: each piece's letters, and for one a face has the face and their
 * glyphs, or as the face shapes them (`shaped`, pdf-shaping.js) where it
 * shapes them and they're Devanagari or Thai. A letter goes to the first face
 * that has it, but a word of Latin, Greek or Cyrillic letters to the first
 * face that has them all.
 */
function piecesOf(faces, units) {
  const letters = [...String.fromCharCode(...units)];
  const chosen = letters.map((letter) => {
    for (const face of faces) {
      const glyph = face.font.glyphOf(letter.codePointAt(0));
      if (glyph) return { face, glyph };
    }
    return null;
  });
  for (let start = 0; start < letters.length;) {
    let end = start;
    while (end < letters.length && alike.test(letters[end])) end += 1;
    const word = letters.slice(start, end);
    if (new Set(chosen.slice(start, end).map((one) => one?.face)).size > 1) {
      const whole = faces.find((face) => word.every((letter) => face.font.glyphOf(letter.codePointAt(0))));
      if (whole) word.forEach((letter, at) => { chosen[start + at] = { face: whole, glyph: whole.font.glyphOf(letter.codePointAt(0)) }; });
    }
    start = Math.max(end, start + 1);
  }
  const pieces = [];
  letters.forEach((letter, at) => {
    const { face = null, glyph } = chosen[at] ?? {}, last = pieces.at(-1);
    if (last && last.face === face) {
      last.letters.push(letter);
      if (face) last.glyphs.push(glyph);
    } else pieces.push({ letters: [letter], face, glyphs: face ? [glyph] : null });
  });
  for (const piece of pieces) if (piece.face?.shape && piece.letters.some(isShaped)) piece.shaped = piece.face.shape(piece.letters);
  return pieces;
}

const decimal = (value) => String(Number(value.toFixed(3)));

/** A fill colour's operator as the stroke colour of the same, or null for one this doesn't read. */
function strokeOf(word, operands) {
  const stroke = { rg: "RG", g: "G", k: "K" }[word], count = { rg: 3, g: 1, k: 4 }[word];
  return stroke && operands.length >= count ? `${operands.slice(-count).map((operand) => operand.word).join(" ")} ${stroke}` : null;
}

/**
 * The content stream with each `<hex> Tj` in font `name` set in the
 * embedded font or the collection of its language, the font set back after
 * it, each line that came out narrower kept in its place in its cell with
 * the underline and strikethrough drawn along it, and what it used; null
 * when nothing changed. Literal strings are skipped whole, so what they
 * hold is never read as an operator. `standard` names the page's standard
 * fonts by resource name, and `given` the widths the file gives of its
 * other simple fonts (pagesOf); `faces` (pdf-embed.js facesOf) collect the
 * embedded fonts' glyphs, and their bold faces'. `styles` says, run by run,
 * which are bold and which italic (pdf-cells.js cellBlocks counts them); a
 * bold one's letters are set in the bold faces, and those without one drawn
 * bold, within the `q` they stand in (which sets the outline back after it);
 * an italic one's are slanted where the line says where it starts.
 */
function setRuns(content, name, standard, given, faces, styles) {
  const edits = [], used = new Set(), operands = [], saved = [], set = new Set();
  let font = "", size = "", rectangle = null, clip = null, line = null, outlined = false, slanted = false;
  let fill = "0 G", run = -1, ended = [], segment = null, group = null;
  // A printed line: its text objects — one, or one for each run of a cell formatted in part, each where the one
  // before it ends — moved as one, each as much further as those before it came out narrower.
  const endGroup = () => {
    if (!group) return;
    const { pieces, end } = group, first = pieces[0];
    const whole = lineShift({ x: first.x, clip: first.clip, measured: end.map((x) => x - first.x), narrower: pieces.reduce((sum, one) => sum + one.narrower, 0) });
    let before = 0;
    for (const piece of pieces) {
      piece.shift = whole - before;
      before += piece.narrower;
      if (piece.shift) edits.push([piece.at, piece.at + piece.word.length, decimal(piece.x + piece.shift)]);
      // Each italic run in a matrix of its own, slanted from where it starts, and the line's back after it.
      for (const { before: at, after, from: [least, most], width } of piece.slants) {
        if (most - least > 0.01) continue;
        const x = piece.x + piece.shift + least;
        edits.push([at, at, `1 0 ${SLANT} 1 ${decimal(x)} ${piece.y} Tm\n`], [after, after, `\n1 0 0 1 ${decimal(x + width)} ${piece.y} Tm`]);
        slanted = true;
      }
    }
    // The underlines and strikethroughs drawn after its text objects, now that they know where those are set.
    for (const settle of group.drawn) settle();
    group = null;
  };
  const endLine = () => {
    if (line && !line.unknown) {
      const joins = group && group.clip === line.clip && group.y === line.y && line.x >= group.end[0] - 0.05 && line.x <= group.end[1] + 0.05;
      if (!joins) endGroup();
      group ??= { clip: line.clip, y: line.y, pieces: [], end: [line.x, line.x], drawn: [] };
      group.pieces.push(line);
      group.end = [line.x + line.measured[0], line.x + line.measured[1]];
      // The lines the text object drew, for the underline and strikethrough drawn after it.
      ended.push(line);
    }
    line = null;
  };
  const token = contentTokens();
  for (let found = token.exec(content); found; found = token.exec(content)) {
    const word = found[0];
    if (/^\s/u.test(word) || word.startsWith("%")) continue;
    const numbers = word === "re" || word === "Tm" ? operands.map((operand) => Number(operand.word)) : [];
    // A straight line being drawn: its `m`, then its one `l` before its `S`.
    const drawn = segment;
    if (/^[A-Za-z]/u.test(word) && word !== "l") segment = null;
    if (word === "q" || word === "Q") {
      endGroup();
      ended = [];
    }
    if (word === "q") saved.push([clip, fill]);
    else if (word === "Q") [clip, fill] = saved.length ? saved.pop() : [null, null];
    else if (word === "re" && numbers.length === 4) rectangle = [Math.min(numbers[0], numbers[0] + numbers[2]), Math.max(numbers[0], numbers[0] + numbers[2])];
    else if (word === "W" || word === "W*") clip = rectangle;
    else if (/^(rg|g|k|sc|scn|cs)$/u.test(word)) fill = strokeOf(word, operands);
    else if (word === "BT" || word === "ET") {
      endLine();
      if (word === "BT") ended = [];
    } else if (word === "m" && operands.length >= 2) segment = { from: operands.slice(-2) };
    else if (word === "l") segment = segment && !segment.to && operands.length >= 2 ? { ...segment, to: operands.slice(-2) } : null;
    else if (word === "S" && drawn?.to && ended.length) {
      // An underline or strikethrough of the text before it: its ends where that text is set now, once its line is.
      const lines = ended, ends = [drawn.from, drawn.to].map((end) => end.map((operand) => Number(operand.word)));
      const settle = () => {
        const along = lineAlong(lines.filter((one) => one.shift || one.narrower), ...ends);
        [drawn.from[0], drawn.to[0]].forEach((operand, index) => {
          if (along && along[index] !== Number(operand.word)) edits.push([operand.at, operand.at + operand.word.length, decimal(along[index])]);
        });
      };
      if (group) group.drawn.push(settle);
      else settle();
    } else if (word === "Tf" && operands.length >= 2) {
      font = operands.at(-2).word;
      size = operands.at(-1).word;
    } else if (word === "Tm") {
      endLine();
      const [a, b, c, d] = numbers.slice(-6);
      line = numbers.length === 6 && a === 1 && b === 0 && c === 0 && d === 1
        ? { x: numbers[4], y: operands[5].word, size: Number(size), at: operands[4].at, word: operands[4].word, clip, measured: [0, 0], narrower: 0, slants: [] }
        : { unknown: true, measured: [0, 0], narrower: 0 };
    } else if (/^(Td|TD|T\*|TJ|'|"|Tc|Tw|Tz|TL|Ts)$/u.test(word)) {
      if (line) line.unknown = true;
    } else if (word === "Tj" && operands.length >= 1) {
      const string = operands.at(-1), points = Number(size);
      const hex = string.word.startsWith("<") && !string.word.startsWith("<<");
      if (font === `/${name}` && hex) {
        run += 1;
        // A bold run: its faces, and how its letters outside a bold face are drawn bold, inside a `q` whose colour is known.
        const bold = Boolean(styles?.[run]?.bold);
        const outline = bold && saved.length && fill ? [`${fill} ${decimal(points / 30)} w 2 Tr\n`, "\n0 Tr"] : ["", ""];
        const units = codeUnits(string.word.slice(1, -1)), letters = [...String.fromCharCode(...units)].length;
        const collection = collections.find((one) => units.some(one.holds));
        const pieces = faces ? piecesOf(faces.map((face) => (bold && face.bold ? face.bold : face)), units)
          : [{ letters: [...String.fromCharCode(...units)], glyphs: null }];
        // Where letters the fonts lack go: their run's language, or Japan1 for a Japanese kanji (with the fonts only).
        const placeOf = (own) => collection ?? (faces && own.every((letter) => japaneseKanji.has(letter)) ? japan1 : null);
        // Where the run starts on the line as it is set now: what the engine measured before it, less what came out narrower.
        const start = line && !line.unknown ? { from: line.measured.map((width) => width - line.narrower), narrower: line.narrower } : null;
        if (line) line.measured = line.measured.map((width) => width + letters * points);
        const end = found.index + word.length;
        if (pieces.length === 1 && !pieces[0].glyphs) {
          const where = placeOf(pieces[0].letters);
          if (where || outline[0]) {
            edits.push([string.at, string.at, `${where ? `/${where.name} ${size} Tf\n` : ""}${outline[0]}`], [end, end, `${outline[1]}${where ? `\n/${name} ${size} Tf` : ""}`]);
            if (where) used.add(where);
            outlined ||= Boolean(outline[0]);
          }
        } else {
          // The letters a font has in it, the others where they would go without the fonts.
          const pieceSet = pieces.map(({ letters: own, face, glyphs, shaped }) => {
            if (shaped) {
              // As the face's rules set them: each glyph for the text it stands for, at the width so set.
              for (const { glyph, text } of shaped.glyphs) if (!face.glyphs.get(glyph)) face.glyphs.set(glyph, text);
              if (line) line.narrower += ((own.length * 1000 - shaped.width) * points) / 1000;
              set.add(face);
              return `/${face.name} ${size} Tf\n${shownShaped(face, shaped.glyphs, Number(size), own.join(""), face.isBold ? ["", ""] : outline)}`;
            }
            if (!glyphs) {
              const where = placeOf(own);
              if (where) used.add(where);
              const digits = own.join("").split("").map((char) => char.charCodeAt(0).toString(16).toUpperCase().padStart(4, "0")).join("");
              return `/${where ? where.name : name} ${size} Tf\n${outline[0]}<${digits}> Tj${outline[1]}`;
            }
            glyphs.forEach((glyph, index) => {
              if (!face.glyphs.has(glyph)) face.glyphs.set(glyph, own[index]);
            });
            const width = glyphs.reduce((sum, glyph) => sum + face.font.advance(glyph), 0);
            if (line) line.narrower += ((own.length * 1000 - width) * points) / 1000;
            const cids = `<${glyphs.map((glyph) => face.font.cid(glyph).toString(16).toUpperCase().padStart(4, "0")).join("")}> Tj`;
            set.add(face);
            return face.isBold ? `/${face.name} ${size} Tf\n${cids}` : `/${face.name} ${size} Tf\n${outline[0]}${cids}${outline[1]}`;
          });
          edits.push([string.at, end, `${pieceSet.join("\n")}\n/${name} ${size} Tf`]);
          outlined ||= Boolean(outline[0]);
        }
        if (start && styles?.[run]?.italic) {
          line.slants.push({ before: string.at, after: end, from: start.from, width: letters * points - (line.narrower - start.narrower) });
        }
      } else if (line && (standard.has(font) || given?.has(font))) {
        const codes = hex ? (string.word.slice(1, -1).replace(/\s+/gu, "").match(/../gu) ?? []).map((pair) => Number.parseInt(pair, 16))
          : literalBytes(string.word.slice(1, -1));
        const [least, most] = given?.has(font) ? givenWidth(given.get(font), codes) : standardWidth(standard.get(font), codes);
        line.measured = [line.measured[0] + (least * points) / 1000, line.measured[1] + (most * points) / 1000];
      } else if (line) line.unknown = true;
    }
    if (/^[A-Za-z'"*]/u.test(word) && !/^(true|false|null)$/u.test(word)) operands.length = 0;
    else operands.push({ word, at: found.index });
  }
  endLine();
  endGroup();
  if (!used.size && !set.size && !outlined && !slanted) return null;
  edits.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const parts = [];
  let from = 0;
  for (const [start, end, text] of edits) {
    parts.push(content.slice(from, start), text);
    from = end;
  }
  parts.push(content.slice(from));
  return { content: parts.join(""), used, faces: set };
}

/** A collection's font: its Type0 font, descendant font and descriptor, as objects from `number` on. */
function fontObjects({ base, map, ordering, supplement }, number) {
  return [
    [number, `<< /Type /Font /Subtype /Type0 /BaseFont /${base} /Encoding /${map} /DescendantFonts [${number + 1} 0 R] >>`],
    [number + 1, `<< /Type /Font /Subtype /CIDFontType0 /BaseFont /${base} /CIDSystemInfo << /Registry (Adobe) /Ordering (${ordering}) /Supplement ${supplement} >> /FontDescriptor ${number + 2} 0 R /DW 1000 >>`],
    [number + 2, `<< /Type /FontDescriptor /FontName /${base} /Flags 4 /FontBBox [-200 -200 1200 1000] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 700 /StemV 93 >>`],
  ];
}

/**
 * The PDF with its Korean and Japanese text in collections that have it, or
 * as it was where it has none of the engine's Chinese-collection text or
 * isn't a file this reads.
 */
export function withLetterFonts(bytes) {
  try {
    const pages = pagesOf(bytes), planned = pages && plan(pages, null, null);
    return planned ? written(planned, null) : bytes;
  } catch {
    return bytes;
  }
}

/**
 * The PDF with the text `fonts` (cff-font.js readFont; one, or several in the
 * order a letter looks for itself in them) have set in them, embedded, and
 * the rest as withLetterFonts sets it; that alone where no font can be used.
 * `weigh`, given each page's cells (pdf-cells.js cellBlocks), may answer
 * which runs are bold or italic and the fonts' bold faces: `{ styles, bold }`,
 * `bold` one face or one for each font in the same order, null where one
 * can't be had.
 */
export async function withEmbeddedLetters(bytes, fonts, weigh = null) {
  try {
    const pages = pagesOf(bytes), list = [fonts].flat();
    if (!pages) return bytes;
    if (!list[0]) return withLetterFonts(bytes);
    const cells = () => pages.pages.map((page) => (page.content ? cellBlocks(page.content.data, page.name, page.standard, page.extended) : { blocks: [], styles: [] }));
    const weighed = weigh ? await Promise.resolve().then(() => weigh(cells())).catch(() => null) : null;
    const bolds = [weighed?.bold ?? null].flat();
    const faces = facesOf(...[list, bolds].map((given) => given.filter((_, index) => list[index])));
    await shapeIn(faces, pages.pages);
    const planned = plan(pages, faces, weighed);
    if (!planned) return bytes;
    const streams = new Map();
    for (const face of allFaces(planned.faces)) streams.set(face, await subsetOf(face));
    return written(planned, streams);
  } catch {
    return withLetterFonts(bytes);
  }
}

/**
 * The file's parts a change needs, and its pages in the order they print:
 * each with its Chinese-collection font's name, its standard fonts and its
 * content where it has text this can change; null where the file has no
 * such font or isn't one this reads.
 */
function pagesOf(bytes) {
  const text = byteText(bytes);
  if (!text.includes("/UniGB-UTF16-H")) return null;
  const last = /startxref\s+(\d+)\s+%%EOF\s*$/u.exec(text);
  if (!last) return null;
  const table = readTable(text, Number(last[1]));
  if (!table) return null;
  const size = Number(/\/Size\s+(\d+)/u.exec(table.trailer)?.[1]);
  const root = /\/Root\s+\d+\s+\d+\s+R/u.exec(table.trailer)?.[0];
  if (!size || !root) return null;
  // The engine's Chinese-collection fonts, its standard ones, and the widths of the simple fonts it gives them of
  // (its Helvetica for the letters outside the standard encoding), by object number.
  const chinese = new Set(), standards = new Map(), extended = new Map(), widths = new Map();
  for (const [number] of table.offsets) {
    const object = readObject(text, table.offsets, number);
    if (!object || object.dictionary || !/\/Type\s*\/Font\b/u.test(object.body)) continue;
    if (/\/Subtype\s*\/Type0\b/u.test(object.body) && /\/Encoding\s*\/UniGB-UTF16-H\b/u.test(object.body)) chinese.add(number);
    const standard = /\/BaseFont\s*\/((?:Helvetica|Times|Courier)[-A-Za-z]*)/u.exec(object.body);
    if (standard && /\/Subtype\s*\/Type1\b/u.test(object.body) && !/\/FontDescriptor\b/u.test(object.body)) standards.set(number, standard[1]);
    // Its Latin Extended-A letters (ā, ă, ő …), set in the same standard face by a /Differences from 128.
    else if (standard && /\/Subtype\s*\/Type1\b/u.test(object.body) && /\/Differences\s*\[\s*128\s*\/Amacron\b/u.test(object.body)) extended.set(number, standard[1]);
    const first = /\/Subtype\s*\/(?:Type1|TrueType)\b/u.test(object.body) && /\/FirstChar\s+(\d+)/u.exec(object.body);
    const list = first && /\/Widths\s*\[([^\]]*)\]/u.exec(object.body);
    if (list) widths.set(number, { first: Number(first[1]), widths: list[1].trim().split(/\s+/u).map(Number) });
  }
  if (!chinese.size) return null;
  const order = pageOrder(text, table.offsets, table.trailer);
  const pages = (order.length ? order : [...table.offsets.keys()]).map((number) => {
    const page = readObject(text, table.offsets, number);
    if (!page || page.dictionary || !/\/Type\s*\/Page\b/u.test(page.body)) return null;
    const fonts = /\/Font\s*<<([^<>]*)>>/u.exec(page.body);
    const contents = /\/Contents\s+(\d+)\s+0\s+R/u.exec(page.body);
    if (!fonts || !contents) return { number };
    const entries = [...fonts[1].matchAll(/\/([^\s/<>()[\]{}%]+)\s+(\d+)\s+0\s+R/gu)];
    const name = entries.find((entry) => chinese.has(Number(entry[2])))?.[1];
    if (!name) return { number };
    const byName = (from) => new Map(entries.filter((entry) => from.has(Number(entry[2]))).map((entry) => [`/${entry[1]}`, from.get(Number(entry[2]))]));
    const content = readObject(text, table.offsets, Number(contents[1]));
    if (!content?.dictionary || content.data === null || /\/Filter\b/u.test(content.dictionary)) return { number };
    return { number, page, fonts, name, standard: byName(standards), extended: byName(extended), given: byName(widths), contents: Number(contents[1]), content };
  }).filter(Boolean);
  return { bytes, text, last: last[1], table, size, root, pages };
}

/** What changes: each page's new content and fonts, and the fonts they use; `faces` as pdf-embed.js facesOf makes them, `weighed` as withEmbeddedLetters' `weigh` answers. */
function plan({ pages: all, ...file }, faces, weighed) {
  const written = [], used = new Set(), pages = [];
  all.forEach(({ number, page, fonts, name, standard, given, contents, content }, index) => {
    if (!content) return;
    const changed = setRuns(content.data, name, standard, given, faces, weighed?.styles?.[index] ?? null);
    if (!changed) return;
    for (const collection of changed.used) used.add(collection);
    const dictionary = content.dictionary.replace(/\/Length\s+\d+/u, `/Length ${changed.content.length}`);
    written.push([contents, `${dictionary}\nstream\n${changed.content}\nendstream`]);
    pages.push({ number, page, fonts, used: changed.used, faces: changed.faces });
  });
  if (!written.length) return null;
  return { ...file, written, used, pages, faces };
}

/** The file with the update after it: the objects, a table of where each starts, and a trailer pointing at the table before. */
function written({ bytes, text, last, table, size, root, written: objects, used, pages, faces }, streams) {
  const all = [...objects];
  // Each font used takes new objects, numbered on from the file's.
  const numbers = new Map(collections.filter((collection) => used.has(collection)).map((collection, index) => [collection, size + index * 3]));
  // Then the embedded faces that set glyphs, each regular one before its bold one, five each.
  const embedded = new Map(allFaces(faces ?? []).filter((face) => streams?.get(face)).map((face, index) => [face, size + numbers.size * 3 + index * 5]));
  for (const { number, page, fonts, used: theirs, faces: set } of pages) {
    let added = [...theirs].map((collection) => `/${collection.name} ${numbers.get(collection)} 0 R `).join("");
    for (const [face, at] of embedded) if (set?.has(face)) added += `/${face.name} ${at} 0 R `;
    all.push([number, page.body.replace(fonts[0], `/Font <<${fonts[1]}${added}>>`)]);
  }
  for (const [collection, number] of numbers) all.push(...fontObjects(collection.font, number));
  for (const [face, at] of embedded) all.push(...embeddedObjects(face, streams.get(face), at));
  all.sort((a, b) => a[0] - b[0]);
  let update = text.endsWith("\n") ? "" : "\n";
  const at = new Map();
  for (const [number, body] of all) {
    at.set(number, text.length + update.length);
    update += `${number} 0 obj\n${body}\nendobj\n`;
  }
  const xref = text.length + update.length;
  update += "xref\n";
  for (let index = 0; index < all.length;) {
    let end = index + 1;
    while (end < all.length && all[end][0] === all[end - 1][0] + 1) end += 1;
    update += `${all[index][0]} ${end - index}\n`;
    for (; index < end; index += 1) update += `${String(at.get(all[index][0])).padStart(10, "0")} 00000 n \n`;
  }
  const kept = ["/Info", "/ID"].map((key) => new RegExp(`\\${key}\\s+(\\d+\\s+\\d+\\s+R|\\[[^\\]]*\\])`, "u").exec(table.trailer)?.[0]).filter(Boolean);
  update += `trailer\n<< /Size ${size + numbers.size * 3 + embedded.size * 5} ${root} ${kept.join(" ")} /Prev ${last} >>\nstartxref\n${xref}\n%%EOF\n`;
  const out = new Uint8Array(bytes.length + update.length);
  out.set(bytes);
  for (let index = 0; index < update.length; index += 1) out[bytes.length + index] = update.charCodeAt(index);
  return out;
}
