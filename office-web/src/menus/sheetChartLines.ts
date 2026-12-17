// A document's and a presentation's lines for charts from a spreadsheet of
// the drive: Insert › Chart › From spreadsheet, which chooses a spreadsheet
// and then one of its charts (ChartImport.tsx), and Tools › Linked objects,
// the side sheet of those kept linked (LinkedObjects.tsx).
import type { Doing, Line } from "./types";

const xlsx = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet";

/** The spreadsheet chosen in the drive, then its charts; Back comes here again. */
const choose = (doing: Doing): void =>
  doing.driveFile?.([xlsx], "chartImport.choose", (file, bytes) => doing.chips?.importChart?.(file, bytes, () => choose(doing)));

export const chartFromSheet: Line = { label: "chart.fromSheet", do: choose };
export const linkedObjectsLine: Line = { label: "tools.linkedObjects", do: (doing) => doing.chips?.panel("linkedObjects") };
