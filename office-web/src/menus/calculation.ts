// What a workbook calculates by — by itself or when asked, going round a circle of cells and how far —, read and set for
// File › Settings and Tools › Calculation. The engine takes what it is told for a change of the workbook though it had it
// already, and the drive would keep a version for it: only what differs is told.
import { together } from "../engineCalls";
import type { Doing } from "./types";

export type Calculation = { mode: string; iterative: boolean; maxIterations: number; maxChange: number };

/** What the workbook calculates by, null where the engine doesn't say. It opens its own File › Options over the sheet as it answers: closed in the same frame, before it is drawn. */
export async function calculationOf(doing: Doing): Promise<Calculation | null> {
  const [answer] = await together({ execute: doing.run }, [["file.options"], ["ui.backstage", { page: "close" }]]);
  return (answer as { calculation?: Calculation } | undefined)?.calculation ?? null;
}

const unlike = (wanted: Partial<Calculation>, those: Partial<Calculation> | null): Partial<Calculation> =>
  Object.fromEntries(Object.entries(wanted).filter(([name, value]) => value !== those?.[name as keyof Calculation]));
const tell = async (doing: Doing, other: Partial<Calculation>) => {
  if (Object.keys(other).length) await doing.run("formulas.calculationOptions", other);
};

/**
 * What a window that `shown` the settings was given for them: what was changed in it, and nothing else — a setting that
 * became another meanwhile stays so —, where the workbook hasn't it already.
 */
export async function calculateBy(doing: Doing, given: Calculation, shown: Calculation | null): Promise<void> {
  const changed = unlike(given, shown);
  if (Object.keys(changed).length) await tell(doing, unlike(changed, await calculationOf(doing)));
}

/** Tools › Calculation › Automatic or Manual. */
export const calculates = (mode: "automatic" | "manual") => async (doing: Doing): Promise<void> => {
  const { calcMode } = ((await doing.run("document.inspect")) ?? {}) as { calcMode?: string };
  await tell(doing, unlike({ mode }, { mode: calcMode?.toLowerCase() }));
};
