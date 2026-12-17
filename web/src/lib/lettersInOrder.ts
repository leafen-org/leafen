/**
 * Whether what is typed finds a text in a menu's search that looks for its
 * letters in order — the view's property list and "속성 편집", the property
 * picker of a filter, a sort or a grouping (over the name and its type's
 * name), a dashboard's property filter, a page layout's property groups, the
 * phone's property sheets and the sidebar's "섹션 추가" and "단축키 추가":
 * every letter typed, case aside, stands in the text in the order typed, with
 * anything between them. "Prop 1" finds "Prop 01", "Prop 10" and "Xprop 1";
 * "prt" finds "Priority"; "즐기" finds "즐겨찾기"; "alphabeta" finds "Alpha
 * Beta" and "beta alpha" does not. A space typed is a letter like any other,
 * so "ga 1" finds no "Gamma1"; letters are read whole, so a lone consonant
 * finds no syllable it begins and "cafe" no "Café". Nothing typed finds every
 * text. The list keeps its own order.
 */
export function lettersInOrder(text: string, typed: string): boolean {
  const line = text.toLocaleLowerCase(), wanted = typed.toLocaleLowerCase();
  let at = 0;
  for (let index = 0; index < line.length && at < wanted.length; index++) if (line[index] === wanted[at]) at++;
  return at === wanted.length;
}
