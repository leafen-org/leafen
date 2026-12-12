import { parseFormulaTokensRecovering, type FormulaNode } from "./formulaAst";
import { formulaBlankInvalidCharacters, formulaCommentEnd, formulaNameCalled, tokenizeFormula, type FormulaToken } from "./formulaSyntax";
import type { FormulaValueKind } from "./formulaFunctionCatalog";
import { formulaPropertyShape, formulaValueTypeOf, type FormulaPropertyType, type FormulaValueType } from "./formulaTypes";
import { formulaScopeNameType, type FormulaScopeName } from "./formulaScopeNames";

// Where the caret stands, as the formula editor's helper tells it apart to
// choose its suggestions (formulaEditorModel.ts formulaSuggestions).

/**
 * Where an expression starts (nothing yet, or after "(", "," or "["), after
 * an operator, or after a value — right after it, after a space, or after its
 * "." — with the kinds of value the operators offered take (`operators`) and
 * the kinds the functions offered take (`of`); null where the value's type is
 * not known, which takes no operator and only the functions that take any
 * value. `spaced` offers the properties first and every function but let()
 * and lets(); `operatorsOnly` offers the operators alone; `unchained` names
 * the comparisons left out because one of their kind is still open there.
 */
export type FormulaHelperContext =
  | { kind: "none" }
  // values: which of not, true and false stand there with no name typed (formulaStartValues).
  | { kind: "start" | "operand"; values: readonly string[] }
  | {
    kind: "value"; spaced: boolean; dotted: boolean; operatorsOnly?: true;
    of: readonly FormulaValueKind[] | null; operators: readonly FormulaValueKind[] | null;
    unchained: readonly string[];
    // page: the database a page before the "." or the caret is of, whose properties come first there.
    page?: string;
  };

/**
 * The context of the text before the name being typed (`before`). A
 * character no token starts with is passed over as a space is ("1 + @" is
 * after an operator). Right after a value (no space) the helper reads the
 * deepest part of the formula ending at the caret:
 *  - a call, a method's too: the functions that take what it gives, and the
 *    operators that take its last value — dateBetween(…, "days") offers "+"
 *    first and the number functions, length("ab") the text operators and the
 *    number functions, format(1) the number operators and the text
 *    functions; a call of no values ("ab".length(), now()) offers both by
 *    what it gives;
 *  - two values an operator joins, the last in parentheses (1 + (2),
 *    "a" + (1)): only the operators that take that last value;
 *  - nothing ending there — a value in parentheses at the start, after "-"
 *    or "not" ((1), -(1), not (true)) — as after a value and a space: the
 *    properties, the operators that take it, every function but let() and
 *    lets();
 *  - anything else (a value, a list, a call left open): by what it gives.
 * Where what comes before can't be read but for its end — a value or close
 * still to come — there is nothing ("none": "1 2", "1 2 + ", "abs(1 2", "1
 * + * 2" are "결과 없음"). After a value or a space, a comparison still open
 * there leaves its own kind out (formulaOpenComparisons).
 */
export function formulaHelperContext(
  before: string, propertyType: (name: string) => string | undefined, names: readonly FormulaScopeName[] = [],
  shapes: FormulaPropertyType = (name) => formulaPropertyShape(propertyType(name)),
): FormulaHelperContext {
  const text = formulaBlankInvalidCharacters(before);
  const trimmed = text.trimEnd();
  const reading = formulaReading(trimmed);
  if (reading === null || reading.faults.some((fault) => !fault.ended)) return { kind: "none" };
  if (trimmed === "" || /[(,[]$/.test(trimmed)) return { kind: "start", values: formulaStartValues(trimmed) };
  if (/[-+*/%^=!<>&|?:]$/.test(trimmed) || /\b(?:and|or|not)$/.test(trimmed)) return { kind: "operand", values: formulaStartValues(trimmed) };
  const kinds = (source: string, inside = false) => formulaTrailingKinds(source, propertyType, names, inside, shapes);
  if (trimmed.endsWith(".")) {
    const found: { source?: string } = {};
    const of = formulaTrailingKinds(trimmed.slice(0, -1), propertyType, names, false, shapes, found);
    // current in a function for each item over a relation's pages is one of them (prop("Rel").map(current. lists
    // their properties).
    const current = found.source ? undefined : formulaCurrentPage(trimmed.slice(0, -1), propertyType, names, shapes);
    const page = found.source ?? current, kinds: FormulaValueKind[] | null = current ? ["page"] : of;
    return { kind: "value", spaced: false, dotted: true, of: kinds, operators: kinds, unchained: [], ...(page ? { page } : {}) };
  }
  const found: { source?: string } = {};
  const of = formulaTrailingKinds(trimmed, propertyType, names, false, shapes, found), page = found.source ? { page: found.source } : {};
  const unchained = formulaOpenComparisons(reading.node, trimmed.length);
  if (trimmed.length < text.length) {
    const joined = formulaJoinedInParentheses(reading.node, trimmed.length);
    const operators = joined ? formulaOperandKinds(trimmed.slice(joined.start ?? 0, joined.end), propertyType, names, shapes) : kinds(trimmed, true);
    return { kind: "value", spaced: true, dotted: false, of, operators, unchained };
  }
  const node = formulaNodeEndingAt(reading.node, trimmed.length);
  if (!node) return { kind: "value", spaced: true, dotted: false, of, operators: kinds(trimmed, true), unchained };
  const slice = (part: FormulaNode) => kinds(trimmed.slice(part.start ?? 0, part.end ?? trimmed.length));
  // An operation or ?: whose last value is in parentheses ("1 + (2)", "true ? 1 : (false ? 2 : 3)") takes operators alone.
  if (node.kind === "binary" || node.kind === "ternary") {
    const right = node.kind === "binary" ? node.right : node.whenFalse;
    return { kind: "value", spaced: false, dotted: false, operatorsOnly: true, of: null, operators: slice(right), unchained };
  }
  // A call's operators take its last value, but one giving a list a list's
  // and let or lets what they give, their last value as they read it; a
  // property read by prop("Name") is its value (its chip), one it can't
  // read a call like any other; a value called with parentheses is of no
  // type known.
  const last = (node.kind === "call" || node.kind === "method" || node.kind === "called") ? node.args.at(-1) : undefined;
  if (node.kind === "called") return { kind: "value", spaced: false, dotted: false, of: null, operators: last ? slice(last) : null, unchained };
  if ((node.kind === "call" || node.kind === "method") && last && !(node.name === "prop" && of)) {
    const result = of?.includes("list") || node.name === "let" || node.name === "lets";
    return { kind: "value", spaced: false, dotted: false, of, operators: result ? of : slice(last), unchained, ...page };
  }
  return { kind: "value", spaced: false, dotted: false, of, operators: of, unchained, ...page };
}

/**
 * A name left last before the caret by a space or a line, in a formula read
 * no further than it ("none" above): what its letters but the last find is
 * still offered — every property and function, let() and lets() too, and no
 * operator or value. "2 l" and a line offers them all, "2 abs " what "ab"
 * finds. Null where no such name stands last ("1 2 " offers none) and for the
 * words that are values or operators (true, false, and, or, not).
 */
export function formulaStrandedName(before: string): string | null {
  const text = formulaBlankInvalidCharacters(before);
  const name = /(?:^|[^\p{L}\p{N}_.])([\p{L}_][\p{L}\p{N}_]*)\s+$/u.exec(text)?.[1];
  return !name || /^(?:true|false|and|or|not)$/.test(name) ? null : name.slice(0, -1);
}

// Which of not, true and false stand where a value starts with no name typed:
// all three where the formula or a parenthesis starts and after == or !=;
// true and false after a sign or not, which no other sign or not may follow;
// none after a comma, a list's "[" or any other operator ("1 + ", "true and
// ", "1 < ").
function formulaStartValues(trimmed: string): readonly string[] {
  if (trimmed === "" || trimmed.endsWith("(") || /(?:==|!=)$/.test(trimmed)) return ["not", "true", "false"];
  if (/(?:^|[-+*/%^=!<>&|?:(,[]\s*)(?:-|!)$/.test(trimmed) || /(?:^|[^\p{L}\p{N}_])not$/u.test(trimmed)) return ["true", "false"];
  return [];
}

/**
 * The text before the caret with its comments as spaces (formulaSyntax.ts
 * formulaCommentEnd), and whether one closed right before the caret: the
 * helper reads a comment as a space, but after a closed one offers no
 * operator.
 */
export function formulaBlankComments(text: string): { text: string; closed: boolean } {
  let out = "", closed = false;
  for (let index = 0; index < text.length;) {
    if (text[index] === "\"") {
      let end = index + 1;
      while (end < text.length && text[end] !== "\"") end += text[end] === "\\" ? 2 : 1;
      out += text.slice(index, end + 1);
      index = end + 1;
      closed = false;
      continue;
    }
    const end = text.startsWith("/*", index) ? formulaCommentEnd(text, index) : -1;
    if (end > index) {
      out += " ".repeat(end - index);
      closed = text.slice(index + 2, end).endsWith("*/");
      index = end;
      continue;
    }
    out += text[index];
    if (text[index].trim()) closed = false;
    index += 1;
  }
  return { text: out, closed };
}

// Comparisons don't chain (formulaAst.ts):
// "1 > 2 > 3" and "true == false == true" stop at the second. So
// where the formula ends in the right side of a comparison, that comparison's
// kind is not offered after it — 1 > 2, 1 > -2, 1 > 2 + 3, 1 > (2), abs(1 > 2
// and true ? 1 : 2 > 3 offer == and != but not > >= < <=; true == false,
// "a" == "b" and 1 < 2 == true not == and != — while 1 + 2, true and false
// and (1 > 2) offer them all, after the value and after a space alike.
const COMPARISON_KINDS: readonly (readonly string[])[] = [[">", ">=", "<", "<="], ["==", "!="]];

function formulaOpenComparisons(root: FormulaNode, length: number): string[] {
  const open: string[] = [];
  for (let node: FormulaNode | undefined = root; node && node.missingAt === undefined && formulaNodeEnd(node) === length;) {
    if (node.kind === "binary") {
      const { operator } = node;
      open.push(...COMPARISON_KINDS.find((kind) => kind.includes(operator)) ?? []);
    }
    node = formulaNodeChildren(node).at(-1);
  }
  return open;
}

// After a space, a value in parentheses an operator joins at the end is read
// with the operation: the operators take what the operation gives: "1 + (2 >
// 3) ", "1 + (true) ", "(1) + (2 > 3) " and "now + (1) " offer the text
// operators, "1 - (2 > 3) " and "1 + (2 + 3) " the number ones, "true and (2 >
// 3) " the true or false ones, "1 == (2 > 3) " and and or. One at the start,
// or after "-" or "not", is still read by the last value in it ("(1 > 2) ",
// "not (2 > 3) " offer the number operators), and right after the parenthesis
// it is that last value ("1 + (true)" the true or false ones).
function formulaJoinedInParentheses(root: FormulaNode, length: number): FormulaNode | null {
  for (let node: FormulaNode | undefined = root; node && node.missingAt === undefined && node.end === length;) {
    if (node.kind === "binary" && node.right.missingAt === undefined && formulaNodeEnd(node.right) !== length) return node;
    node = formulaNodeChildren(node).at(-1);
  }
  return null;
}

// The text read on past what it can't read, or null when it is too deep to read.
function formulaReading(text: string) {
  try {
    return parseFormulaTokensRecovering(tokenizeFormula(text), text.length);
  } catch {
    return null;
  }
}

// The deepest part of a formula that ends at `length`, or null. A minus or
// "not" ends where its value does, its closing parenthesis left out; a value
// in parentheses keeps its own place without them (formulaAst.ts).
function formulaNodeEndingAt(root: FormulaNode, length: number): FormulaNode | null {
  const deepest = (node: FormulaNode): FormulaNode | null => {
    for (const child of formulaNodeChildren(node)) {
      const found = child.missingAt === undefined ? deepest(child) : null;
      if (found) return found;
    }
    return node.missingAt === undefined && formulaNodeEnd(node) === length ? node : null;
  };
  return deepest(root);
}

const formulaNodeEnd = (node: FormulaNode): number | undefined => node.kind === "unary" ? formulaNodeEnd(node.operand) : node.end;

function formulaNodeChildren(node: FormulaNode): FormulaNode[] {
  switch (node.kind) {
    case "list": return node.items;
    case "call": return node.args;
    case "method": return [node.receiver, ...node.args];
    case "called": return [node.callee, ...node.args];
    case "unary": return [node.operand];
    case "binary": return [node.left, node.right];
    case "ternary": return [node.condition, node.whenTrue, node.whenFalse];
    default: return [];
  }
}

const KIND_OF_TYPE: Partial<Record<FormulaValueType, FormulaValueKind>> = {
  number: "number", text: "text", boolean: "boolean", date: "date", array: "list", block: "page", person: "person", undefined: "undefined",
};

// The kinds of the value the text ends with: the last operand, with the
// calls and methods written on it. `inside` reads a last operand in
// parentheses by the last operand in them, as the operators after a
// space or after one at the start do ((1 > 2) ((1 > 2)) ("a" + 1) and (1 >
// 2) and a space offer the number operators (format(1)) the text ones) where
// its functions after a "." take the whole ((1 > 2). offers the true or
// false ones).
function formulaTrailingKinds(
  text: string, propertyType: (name: string) => string | undefined, names: readonly FormulaScopeName[] = [], inside = false,
  shapes: FormulaPropertyType = (name) => formulaPropertyShape(propertyType(name)), found: { source?: string; items?: string } = {},
): FormulaValueKind[] | null {
  let tokens: FormulaToken[];
  try {
    tokens = tokenizeFormula(text);
  } catch {
    return null;
  }
  let index = tokens.length - 1;
  // Where the parenthesis the text ends with opens.
  let lastOpen = -1;
  for (;;) {
    const token = tokens[index];
    if (!token) return null;
    if (token.type === "paren" && token.value === ")" || token.type === "bracket" && token.value === "]") {
      let depth = 0;
      for (; index >= 0; index -= 1) {
        const { type, value } = tokens[index];
        if (type === "paren" || type === "bracket") depth += value === ")" || value === "]" ? 1 : -1;
        if (depth === 0) break;
      }
      if (index < 0) return null;
      if (lastOpen < 0 && token === tokens[tokens.length - 1] && token.value === ")") lastOpen = index;
      index -= 1;
      if (formulaNameCalled(tokens, index)) index -= 1;
      // A value called with parentheses is of no type known (abs(1)(2)).
      else if (token.value === ")" && (["number", "string"].includes(tokens[index]?.type ?? "") || [")", "]"].includes(tokens[index]?.value ?? ""))) return null;
    } else if (token.type === "number" || token.type === "string" || token.type === "identifier") {
      index -= 1;
    } else {
      return null;
    }
    if (tokens[index]?.type !== "dot") break;
    index -= 1;
  }
  const operand = text.slice(tokens[index + 1]?.start ?? 0);
  if (inside && lastOpen >= 0 && index + 1 === lastOpen) {
    return formulaTrailingKinds(text.slice(tokens[lastOpen].end ?? 0, tokens[tokens.length - 1].start), propertyType, names, true, shapes);
  }
  return formulaOperandKinds(operand, propertyType, names, shapes, found);
}

// The kinds of a value written as `operand`, read with its properties' shapes
// (a person property's first is a person, a related page's prop of its
// database's property). A value of no type, as empty, takes == and != alone.
function formulaOperandKinds(
  operand: string, propertyType: (name: string) => string | undefined, names: readonly FormulaScopeName[],
  shapes: FormulaPropertyType = (name) => formulaPropertyShape(propertyType(name)), found: { source?: string; items?: string } = {},
): FormulaValueKind[] | null {
  const name = names.find((candidate) => candidate.name === operand.trim());
  if (name && !name.shape) return name.page ? ["page"] : name.type === "person" ? ["person"] : propertyKind(name.type);
  const named = /^prop\(("(?:[^"\\]|\\.)*")\)$/.exec(operand.trim());
  if (named) {
    const kind = propertyKind(propertyType(JSON.parse(named[1]) as string));
    const held = shapes(JSON.parse(named[1]) as string);
    if (held && typeof held === "object" && held.item?.type === "block" && held.item.source) found.items = held.item.source;
    if (kind) return kind;
  }
  // A name holding what its type doesn't say (an automation's variable) is read as it holds it.
  const shape = formulaValueTypeOf(operand, shapes, formulaScopeNameType(names));
  if (!shape) return null;
  if (shape.type === "block" && shape.source) found.source = shape.source;
  if (shape.type === "array" && shape.item?.type === "block" && shape.item.source) found.items = shape.item.source;
  const kind = KIND_OF_TYPE[shape.type];
  if (!kind) return null;
  if (kind === "undefined") return ["undefined", "unknown"];
  return kind === "list" && shape.items === "number" ? ["list", "numbers"] : [kind];
}

// A property's values as the helper tells them apart: a created or edited
// by is one person, where a people property is a list of them.
function propertyKind(type: string | undefined): FormulaValueKind[] | null {
  switch (type) {
    case "created_by": case "last_edited_by": return ["person"];
    case "number": return ["number"];
    case "checkbox": return ["boolean"];
    case "date": case "created_time": case "last_edited_time": return ["date"];
    case "multi_select": case "relation": case "person": return ["list"];
    case "title": case "rich_text": case "url": case "email": case "phone": case "select": case "status": case "files":
      return ["text"];
    default: return null;
  }
}

/**
 * The function whose parentheses the caret is in, the innermost, or "": its
 * help stays beside an empty list (lower(" shows lower's help,
 * upper(lower("x lower's, dateBetween(1, "da dateBetween's).
 */
export function formulaEnclosingCall(expression: string, cursor: number): string {
  const tokens = tokenizeFormula(expression.slice(0, cursor));
  const open: string[] = [];
  tokens.forEach((token, index) => {
    if (token.type === "paren" || token.type === "bracket") {
      if (token.value === "(" || token.value === "[") {
        open.push(token.value === "(" && formulaNameCalled(tokens, index - 1) ? tokens[index - 1].value : "");
      } else open.pop();
    }
  });
  return open.reverse().find(Boolean) ?? "";
}

const EACH_ITEM = new Set(["map", "filter", "find", "findIndex", "some", "every", "count", "sort"]);

/**
 * The names a value may use where the caret is, the last given first, as
 * the helper lists them under "변수": the names of the let and lets it is
 * in, each with its value before the caret's place ("let(x, 1, " x, "lets(a,
 * 1, b, 2, " b and a, in a call in their last value too), and current and
 * index right in a function that runs for each item ("[1].map(" and
 * "[1].map(current + ", but not "[1].map(abs(").
 */
export function formulaVariablesAt(before: string): string[] {
  let tokens: FormulaToken[];
  try {
    tokens = tokenizeFormula(before);
  } catch {
    return [];
  }
  type Open = { name: string; method: boolean; args: FormulaToken[][] };
  const open: Open[] = [];
  tokens.forEach((token, index) => {
    const top = open.at(-1);
    if ((token.type === "paren" && token.value === "(") || (token.type === "bracket" && token.value === "[")) {
      top?.args.at(-1)?.push(token);
      const called = token.value === "(" && formulaNameCalled(tokens, index - 1);
      open.push({ name: called ? tokens[index - 1].value : "", method: called && tokens[index - 2]?.type === "dot", args: [[]] });
    } else if (token.type === "paren" || token.type === "bracket") {
      open.pop();
      open.at(-1)?.args.at(-1)?.push(token);
    } else if (token.type === "comma" && top) top.args.push([]);
    else top?.args.at(-1)?.push(token);
  });
  const names: string[] = [];
  for (const call of open) {
    if (call.name !== "let" && call.name !== "lets") continue;
    const at = call.args.length - 1;
    for (let index = 0; index + 1 < at; index += 2) {
      const [name, ...rest] = call.args[index];
      if (name?.type === "identifier" && !rest.length) names.unshift(name.value);
    }
  }
  const innermost = open.at(-1);
  if (innermost && EACH_ITEM.has(innermost.name) && innermost.args.length - 1 === (innermost.method ? 0 : 1)) names.unshift("current", "index");
  return [...new Set(names)];
}

// The database of the pages current goes through where the text ends with
// current right in a function for each item over a relation's pages.
function formulaCurrentPage(
  text: string, propertyType: (name: string) => string | undefined, names: readonly FormulaScopeName[], shapes: FormulaPropertyType,
): string | undefined {
  if (!/(?:^|[^\p{L}\p{N}_.])current$/u.test(text)) return undefined;
  let tokens: FormulaToken[];
  try {
    tokens = tokenizeFormula(text);
  } catch {
    return undefined;
  }
  const open: { at: number; name: string; method: boolean }[] = [];
  tokens.forEach((token, index) => {
    if (token.type === "paren" && token.value === "(") {
      const called = formulaNameCalled(tokens, index - 1);
      open.push({ at: index, name: called ? tokens[index - 1].value : "", method: called && tokens[index - 2]?.type === "dot" });
    } else if (token.type === "paren" && token.value === ")") open.pop();
  });
  const call = open.at(-1);
  if (!call || !EACH_ITEM.has(call.name)) return undefined;
  const comma = tokens.findIndex((token, index) => index > call.at && token.type === "comma");
  const list = call.method ? text.slice(0, tokens[call.at - 2].start) : text.slice(tokens[call.at].end, comma < 0 ? undefined : tokens[comma].start);
  const found: { items?: string } = {};
  formulaTrailingKinds(list.trim(), propertyType, names, false, shapes, found);
  return found.items;
}
