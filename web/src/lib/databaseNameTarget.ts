/** Whose name a database's name is, as the steps of its typing know it (nameRunSteps.ts): its source's, or its block's own — a linked database's, one of several sources'. */
export const sourceNameTarget = (sourceId: string) => `source:${sourceId}`;
export const blockNameTarget = (blockId: string) => `block:${blockId}`;
