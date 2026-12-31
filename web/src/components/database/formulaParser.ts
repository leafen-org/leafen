import { formulaAdd, formulaDivide, formulaMultiply, formulaPower, formulaRemainder, formulaSubtract } from "./formulaDecimal";
import { EMPTY_FORMULA_NODE, parseFormulaTokens, type FormulaNode } from "./formulaAst";
import { formulaSpans, richValue } from "./formulaRichText";
import { dateFunction, formulaTimeZone, parseFormulaDate } from "./formulaDates";
import { formulaFunction } from "./formulaFunctions";
import { sortedFormulaList } from "./formulaSort";
import { FormulaEmptiedError, FormulaRunError, FormulaWorkError } from "./formulaRunError";
import { formulaLanguage, formulaLocale, type FormulaLocale, type FormulaViewer } from "./formulaLocales";
import { FORMULA_NAME, MAX_FORMULA_STEPS, type FormulaReference, type FormulaToken, type FormulaValue } from "./formulaSyntax";
import {
  arithmeticNumber, type FormulaPropertyResult, formulaListItemsRead, formulaPropertyValue, formulaValueBudget, isBlankFormulaValue, isFormulaReference, isFormulaText,
  listValue, requireList, sameFormulaValue, toBoolean, toNumber, toText, wellFormedValue
} from "./formulaValues";

export interface FormulaEvaluationOptions {
  now?: () => Date;
  // The IANA zone dates are read in; the viewer's zone when left out.
  timeZone?: string;
  // The language dates are written in as text; the page's when left out.
  language?: string;
  // The words and layouts dates are written in, in place of the language's.
  locale?: FormulaLocale;
  // The row the formula belongs to, which id() without an argument returns.
  pageId?: string;
  // Reads a property of a related page, for .prop() on it; left out, related
  // pages read as empty.
  resolveRelatedProp?: (page: FormulaReference, name: string) => FormulaValue | FormulaPropertyResult;
}

type Scope = Map<string, FormulaValue>;

const LAZY_LIST_FUNCTIONS = new Set(["map", "filter", "find", "findIndex", "some", "every", "count", "sort"]);
const DATE_SHAPE = /^\d{4}-\d{2}-\d{2}/;

// Parser evaluates a formula's tokens. The server evaluates formulas the same
// way (database_formula_evaluator.go), and the two must agree.
export class Parser {
  private steps = 0;
  private readonly viewer: FormulaViewer;
  private clock: Date | undefined;

  constructor(
    private readonly tokens: FormulaToken[],
    private readonly resolveProp: (name: string) => FormulaValue | FormulaPropertyResult,
    private readonly options: FormulaEvaluationOptions = {},
  ) {
    this.viewer = { timeZone: formulaTimeZone(options.timeZone), locale: options.locale ?? formulaLocale(options.language) };
  }

  parse(): FormulaValue {
    return formulaListItemsRead(() => formulaValueBudget(this.evaluate(parseFormulaTokens(this.tokens), new Map())));
  }

  private now() {
    this.clock ??= this.options.now?.() ?? new Date();
    return this.clock;
  }

  private evaluate(node: FormulaNode, scope: Scope): FormulaValue {
    this.steps += 1;
    if (this.steps > MAX_FORMULA_STEPS) throw new Error("Formula evaluation is too long");
    switch (node.kind) {
      case "number":
      case "string":
        return node.value;
      case "identifier":
        if (node.name === "true") return true;
        if (node.name === "false") return false;
        if (node.name === "null") return null;
        return scope.has(node.name) ? (scope.get(node.name) ?? null) : "";
      case "list":
        return listValue(this.each(node.items.map((item) => () => this.evaluate(item, scope))));
      case "unary": {
        const value = this.evaluate(node.operand, scope);
        if (node.operator === "!") return !toBoolean(value);
        // Of an empty property it fails the formula.
        if (value == null) throw new FormulaEmptiedError("- takes only numbers");
        return -arithmeticNumber(value);
      }
      case "ternary":
        return toBoolean(this.evaluate(node.condition, scope))
          ? this.evaluate(node.whenTrue, scope)
          : this.evaluate(node.whenFalse, scope);
      case "binary":
        return this.binary(node.operator, node.left, node.right, scope);
      case "call":
        return formulaValueBudget(this.call(node.name, node.args, undefined, false, scope, node));
      case "method": {
        let receiver: FormulaValue;
        try {
          receiver = this.evaluate(node.receiver, scope);
        } catch (error) {
          // A value after it that fails too is the one named (each).
          const lazy = node.name === "prop" || LAZY_LIST_FUNCTIONS.has(node.name) || ["if", "ifs", "and", "or", "let", "lets"].includes(node.name);
          const failed = () => { throw error; };
          return lazy ? failed() : this.each([failed, ...node.args.map((arg) => () => this.evaluate(arg, scope))]);
        }
        if (node.name === "prop") {
          // Only a page has properties: page.prop("Name") reads a related page.
          if (!isFormulaReference(receiver) || receiver.kind !== "page") throw new Error("prop() needs a page");
          const name = toText(node.args[0] ? this.evaluate(node.args[0], scope) : "");
          if (!receiver.databaseId || !this.options.resolveRelatedProp) return "";
          return formulaValueBudget(formulaPropertyValue(receiver.id, name, this.options.resolveRelatedProp(receiver, name)));
        }
        return formulaValueBudget(this.call(node.name, node.args, receiver, true, scope, node));
      }
      // Only the editor's reading of a formula that doesn't read has it (formulaAst.ts).
      case "called":
        throw new Error("A value can't be called");
    }
  }

  // each works out every value, and when some fail the last one's failure is
  // theirs; a bound passed stops at once. They fail on an empty value
  // (FormulaEmptiedError) only when nothing else failed them.
  private each(steps: readonly (() => FormulaValue)[]): FormulaValue[] {
    let failed = false, emptied = true, last: unknown;
    const values = steps.map((step) => {
      try {
        return step();
      } catch (error) {
        if (error instanceof RangeError) throw error;
        failed = true;
        emptied &&= error instanceof FormulaEmptiedError;
        last = error;
        return null;
      }
    });
    if (failed) throw last instanceof FormulaEmptiedError && !emptied ? new Error(last.message) : last;
    return values;
  }

  private binary(operator: string, leftNode: FormulaNode, rightNode: FormulaNode, scope: Scope): FormulaValue {
    if (operator === "&&" || operator === "||") {
      const left = this.evaluate(leftNode, scope);
      if (operator === "&&" && !toBoolean(left)) return false;
      if (operator === "||" && toBoolean(left)) return true;
      return toBoolean(this.evaluate(rightNode, scope));
    }
    const [left, right] = this.each([() => this.evaluate(leftNode, scope), () => this.evaluate(rightNode, scope)]);
    switch (operator) {
      case "==": return sameFormulaValue(left, right);
      case "!=": return !sameFormulaValue(left, right);
      case ">": return this.compare(left, right) === 1;
      case ">=": return [0, 1].includes(this.compare(left, right));
      case "<": return this.compare(left, right) === -1;
      case "<=": return [0, -1].includes(this.compare(left, right));
      case "+": return this.add(left, right);
      // Arithmetic (formulaDecimal.ts), of numbers alone (arithmeticNumber).
      case "-": return formulaSubtract(arithmeticNumber(left), arithmeticNumber(right));
      case "*": return formulaMultiply(arithmeticNumber(left), arithmeticNumber(right));
      case "/": return left == null && right == null ? 0 : formulaDivide(arithmeticNumber(left), arithmeticNumber(right));
      case "%": return formulaRemainder(arithmeticNumber(left), arithmeticNumber(right));
      case "^": return left == null || right == null ? null : formulaPower(arithmeticNumber(left), arithmeticNumber(right));
    }
    throw new Error("Unknown formula operator");
  }

  // add joins text, a date as a mention of it, and true or false as its word,
  // and otherwise adds numbers.
  private add(left: FormulaValue, right: FormulaValue): FormulaValue {
    const joins = (value: FormulaValue) => isFormulaText(value) || Array.isArray(value) || isFormulaReference(value) || typeof value === "boolean";
    if (joins(left) || joins(right)) return richValue([...formulaSpans(left, this.viewer), ...formulaSpans(right, this.viewer)]);
    return formulaAdd(toNumber(left), toNumber(right));
  }

  // compare orders dates by time, text by character, and anything else by
  // number. NaN and an empty property are unordered (2), even with each other;
  // empty text is text.
  private compare(left: FormulaValue, right: FormulaValue): number {
    if (isBlankFormulaValue(left) || isBlankFormulaValue(right)) return 2;
    if (isFormulaText(left) && isFormulaText(right)) {
      const [leftText, rightText] = [toText(left), toText(right)];
      if (DATE_SHAPE.test(leftText) && DATE_SHAPE.test(rightText)) {
        const leftDate = parseFormulaDate(leftText, this.viewer.timeZone);
        const rightDate = parseFormulaDate(rightText, this.viewer.timeZone);
        if (leftDate && rightDate) return order(leftDate.instant, rightDate.instant);
      }
      if (Number.isNaN(Number(leftText)) || Number.isNaN(Number(rightText))) {
        return leftText < rightText ? -1 : leftText > rightText ? 1 : 0;
      }
    }
    return order(toNumber(left), toNumber(right));
  }

  private call(name: string, args: FormulaNode[], receiver: FormulaValue | undefined, hasReceiver: boolean, scope: Scope, at: FormulaNode): FormulaValue {
    const count = args.length + (hasReceiver ? 1 : 0);
    const argument = (index: number): FormulaValue => {
      if (hasReceiver) {
        if (index === 0) return receiver ?? null;
        index -= 1;
      }
      return index < args.length ? this.evaluate(args[index], scope) : "";
    };
    if (!hasReceiver && (name === "let" || name === "lets")) return this.let(args, scope);
    if (name === "if") return toBoolean(argument(0)) ? argument(1) : argument(2);
    if (name === "ifs") {
      for (let index = 0; index + 1 < count; index += 2) {
        if (toBoolean(argument(index))) return argument(index + 1);
      }
      // With no condition met and nothing else to give, nothing.
      return count % 2 === 1 ? argument(count - 1) : null;
    }
    if (name === "and" || name === "or") {
      for (let index = 0; index < count; index += 1) {
        if (toBoolean(argument(index)) === (name === "or")) return name === "or";
      }
      return name === "and";
    }
    // count() counts every item, or with a condition the items it holds for.
    if (name === "count" && !args[hasReceiver ? 0 : 1]) return requireList(argument(0), name).length;
    if (LAZY_LIST_FUNCTIONS.has(name)) {
      const expression = args[hasReceiver ? 0 : 1] ?? EMPTY_FORMULA_NODE;
      return this.eachItem(name, argument(0), expression, scope);
    }
    const values = this.each(Array.from({ length: count }, (_, index) => () => argument(index)));
    if (name === "prop") {
      const property = toText(values[0] ?? "");
      return formulaPropertyValue(this.options.pageId ?? "", property, this.resolveProp(property));
    }
    // An id written as a UUID is given without its dashes; the server's databaseFormulaID is the same.
    if (name === "id") return formulaID(!values.length ? this.options.pageId ?? "" : isFormulaReference(values[0]) ? values[0].id : "");
    let result: { value: FormulaValue } | undefined;
    try {
      result = dateFunction(name, values, this.now(), this.viewer) ?? formulaFunction(name, values, this.viewer);
    } catch (error) {
      throw placedRunError(error, name, at);
    }
    return result ? wellFormedValue(result.value) : "";
  }

  // let and lets read alike: names and values in turn, each name holding its value in all that follows it, then
  // what they give.
  private let(args: FormulaNode[], scope: Scope): FormulaValue {
    if (args.length < 3 || args.length % 2 === 0) return "";
    let bound = scope;
    for (let index = 0; index + 1 < args.length; index += 2) {
      const nameNode = args[index];
      const name = nameNode.kind === "identifier" ? nameNode.name : nameNode.kind === "string" ? nameNode.value : "";
      if (!FORMULA_NAME.test(name)) return "";
      const value = this.orEmptied(args[index + 1], bound) ?? null;
      bound = new Map(bound).set(name, value);
    }
    return this.evaluate(args[args.length - 1], bound);
  }

  // orEmptied is a value, or undefined when it fails on an empty one.
  private orEmptied(node: FormulaNode, scope: Scope): FormulaValue | undefined {
    try {
      return this.evaluate(node, scope);
    } catch (error) {
      if (error instanceof FormulaEmptiedError) return undefined;
      throw error;
    }
  }

  // eachItem works an expression out for each item. One failing on an empty
  // value — year(current) of a page with no date — is that item's alone: map
  // keeps its place with no value, sort leaves it out, and the others read it
  // as false.
  private eachItem(name: string, value: FormulaValue, expression: FormulaNode, scope: Scope): FormulaValue {
    const items = requireList(value, name);
    const results: FormulaValue[] = [], sorted: FormulaValue[] = [];
    for (let index = 0; index < items.length; index += 1) {
      const item = items[index];
      // sort() without an expression orders the items themselves (formulaSort.ts).
      const result = name === "sort" && expression === EMPTY_FORMULA_NODE ? item
        : this.orEmptied(expression, new Map(scope).set("current", item).set("index", index));
      const matched = result !== undefined && toBoolean(result);
      if (name === "map") results.push(result ?? null);
      else if (name === "sort") {
        if (result === undefined) continue;
        results.push(result);
        sorted.push(item);
      } else if ((name === "filter" || name === "count") && matched) results.push(item);
      else if (name === "find" && matched) return item;
      else if (name === "findIndex" && matched) return index;
      else if (name === "some" && matched) return true;
      else if (name === "every" && !matched) return false;
    }
    // No item found is nothing.
    if (name === "find") return null;
    if (name === "findIndex") return -1;
    if (name === "some") return false;
    if (name === "every") return true;
    if (name === "count") return results.length;
    if (name === "sort") return listValue(sortedFormulaList(sorted, results, this.viewer.timeZone, this.options.language ?? formulaLanguage()));
    return listValue(results);
  }
}

// placedRunError is a failure in a function's work as the editor names it:
// one of its own, or any other its work met, as the call's failure, placed on the
// call (formulaRunError.ts).
function placedRunError(error: unknown, name: string, at: FormulaNode) {
  const named = error instanceof FormulaWorkError ? new FormulaRunError("libraryCall", { name }) : error;
  if (!(named instanceof FormulaRunError) || named.start !== undefined) return named;
  named.start = at.start;
  named.end = at.end;
  return named;
}

function order(left: number, right: number) {
  if (Number.isNaN(left) || Number.isNaN(right)) return 2;
  return left < right ? -1 : left > right ? 1 : 0;
}

// formulaID is an id as id() gives it: a UUID's without its dashes.
function formulaID(id: string) {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu.test(id) ? id.replaceAll("-", "") : id;
}
