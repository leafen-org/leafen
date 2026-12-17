// The word processor's equation toolbar, as the original's View › Show
// equation toolbar: a row under the toolbar with New equation and the
// symbols and structures an equation is written with, greyed where the
// caret isn't in one. Whether it shows is this browser's (as the original
// keeps it for the person).
import { useSyncExternalStore } from "react";
import type { Line, Tool } from "./types";

const kept = "leafen:office:equationBar";
let shown = (() => {
  try {
    return window.localStorage.getItem(kept) === "1";
  } catch {
    return false;
  }
})();
const watching = new Set<() => void>();

export const equationBarShown = () => shown;

export function showEquationBar(on: boolean) {
  shown = on;
  window.localStorage.setItem(kept, on ? "1" : "0");
  watching.forEach((told) => told());
}

export const useEquationBar = () =>
  useSyncExternalStore((told) => (watching.add(told), () => watching.delete(told)), () => shown);

const symbols = (chars: string): Line => ({
  label: "menu.item", symbols: { chars: [...chars].map((char) => [char, char]), pick: (char) => (doing) => doing.run("equation.insertSymbol", { char }) },
});

/** The original's lists, by their own order: Greek letters, other operations, relations, math operations and arrows. */
const greek = "αβγδϵεζηθϑικλμνξπϖρϱσςτυϕφχψωΓΔΘΛΞΠΣΥΦΨΩ";
const operations = "×÷⋅±∓∗⋆∘∙⊕⊖⊘⊗⊙†‡∨∧∩∪ℵℜℑ⊤⊥∞∂∀∃¬△⋄";
const relations = "≤≥≺≻⪯⪰≪≫≡∼≃≍≈≠⊂⊃⊆⊇∈∋∉";
const arrows = "←→↔⇐⇒⇔↑↓↕⇑⇓⇕";
/** Each a structure with its places to fill, as the engine takes it in LaTeX; shown as what it makes. */
const structures: [string, string][] = [
  ["a⁄b", "\\frac{}{}"], ["√x", "\\sqrt{}"], ["ⁿ√x", "\\sqrt[]{}"], ["xᵃᵦ", "{}_{}^{}"], ["xₐ", "{}_{}"], ["xᵃ", "{}^{}"], ["x̄", "\\overline{}"],
  ["x̂", "\\widehat{}"], ["⋂", "\\bigcap_{}^{}"], ["⋃", "\\bigcup_{}^{}"], ["∏", "\\prod_{}^{}"], ["∐", "\\coprod_{}^{}"], ["(x)", "\\left(\\right)"],
  ["[x]", "\\left[\\right]"], ["{x}", "\\left\\{\\right\\}"], ["|x|", "\\left|\\right|"], ["∫", "\\int_{}^{}"], ["∮", "\\oint_{}^{}"], ["∑", "\\sum_{}^{}"], ["lim", "\\lim_{}"],
];

const outside = (here: { equation?: boolean }) => !here.equation;

export const equationTools: Tool[] = [
  { word: "eq.new", label: "eq.new", width: 72, do: (doing) => doing.run("insert.equation", {}) },
  { word: "eq.greekMark", label: "eq.greek", width: 52, lines: [symbols(greek)], off: outside },
  { word: "eq.operationsMark", label: "eq.operations", width: 52, lines: [symbols(operations)], off: outside },
  { word: "eq.relationsMark", label: "eq.relations", width: 52, lines: [symbols(relations)], off: outside },
  {
    word: "eq.structuresMark", label: "eq.structures", width: 52, off: outside,
    lines: [{ label: "menu.item", symbols: { chars: structures, pick: (latex) => (doing) => doing.run("equation.insertStructure", { latex }) } }],
  },
  { word: "eq.arrowsMark", label: "eq.arrows", width: 52, lines: [symbols(arrows)], off: outside },
];

/** The row's far end: Hide equation toolbar. */
export const equationEnd: Tool = { word: "eq.hideMark", label: "eq.hide", width: 32, do: () => showEquationBar(false) };
