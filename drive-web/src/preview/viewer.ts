// What the preview asks of each kind's view, and what a view tells it.
import type { HangulHeld } from "@leafen/shared-web/hangulShut";
import { ApiError, type DriveFile } from "../api";
import { saidOf } from "../refusals";

export type ViewerProps = {
  file: DriveFile;
  /** Percent: 100 is the kind's own size. */
  zoom: number;
  /** The document is drawn, or drawn anew: its pages are marked data-page, a text's root data-text. */
  onDrawn: () => void;
  /** It can't be shown; nothing said is a kind with no view of it. */
  onFailed: (failure?: Failure) => void;
  /** What whoever made the file holds back of it, saving it for distribution; null for nothing. */
  onHeld?: (held: HangulHeld | null) => void;
};

/**
 * Why a file couldn't be shown, as the server said; shut where it said the
 * file isn't there or isn't the person's to take — nothing else of it they
 * opened it with, its download, would be either.
 */
export type Failure = { message?: string; shut?: boolean };

/** One place in a document's text that the Find bar goes to. */
export type Finder = {
  /** Where the words are, page by page: how many on each. */
  count: (words: string) => Promise<number[]>;
  /** Draws a page the words are on and gives the part that holds its text. */
  reveal: (page: number) => Promise<HTMLElement | null>;
};

/** Why a file couldn't be shown, where the server said: a drawing that broke off says nothing to the person. */
export const failureOf = (error: unknown): Failure | undefined =>
  error instanceof ApiError ? { message: saidOf(error), shut: error.status === 403 || error.status === 404 } : undefined;
