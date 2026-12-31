import type { BlockContent, BlockType } from "@/lib/types";
import type { CutBlock } from "./cutBlocksBack";
import type { BroughtFile } from "./pastedFileCopies";

export interface PastedBlock {
  type: BlockType;
  content?: BlockContent;
  plainText?: string;
  children?: PastedBlock[];
  /** The file it named in the workspace it was copied in, which a paste in another brings (pastedFileCopies.ts). */
  brings?: BroughtFile;
  /** The block it was, cut (cutBlocksBack.ts). */
  was?: CutBlock;
  /** The ID it is put in by, a block cut from the page it is pasted on; a new one otherwise. */
  id?: string;
}

export interface PastedEntry {
  depth: number;
  block: PastedBlock;
}
