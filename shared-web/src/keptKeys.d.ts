/** A run of letters typed, a key that moves, breaks or takes away, or a place pressed: null where nothing tells which. */
export type Kept = string | { key: string; shiftKey: boolean } | { place: object | null };
/** A shortcut as it was pressed. */
export type Command = { key: string; code: string; shiftKey: boolean; altKey: boolean; ctrlKey: boolean; metaKey: boolean };
/** What an editor is given of it all, in its order: that, and the shortcuts pressed among it. */
export type Pressed = Kept | { command: Command };
/** What a key, a paste or a drop before the editor came did: kept to go in, or nothing; that no place for it is known; or that one is now. */
export type Told = "kept" | "nothing" | "where" | "placed";
/** Says it, with what was typed that waits for a place. */
export type Tell = (what: Told, words?: string) => void;
/** How it went in: whether the last place pressed is the editor's now, and what had none and wasn't written. */
export type Taken = { there: boolean; left: Pressed[] };

/** What is kept, also kept past the page (the office's typedAhead.ts), or told of as it changes. */
export type KeptAhead = {
  /** What is kept now, in place of what was before; nothing once it is empty. A shortcut is none of it. */
  keep: (kept: Kept[]) => void;
  /** Waits, where what earlier pages kept has a place in what is read, till that is `drawn`. */
  drawnFor?: (drawn: Promise<unknown>) => Promise<void>;
  /** Has what earlier pages kept put before what is kept here (`put`, which answers all of it then). */
  earlier?: (put: (before: Kept[]) => Kept[]) => Promise<void>;
  /** The editor has it all. */
  done: () => void;
  /** No more is kept here. */
  stop: () => void;
};

/** What the keys are kept over, each a selector within the page. */
export type KeptOver = {
  /** What is read, whose own places it tells itself (press). */
  read?: string;
  /** The editor, seen already where it may be under a cover still: a press on it is there. */
  shown?: string;
  /** The editor's canvas: pressed once words wait for a place, they go there. */
  canvas?: string;
  /** What stands over or beside it and has its own keys. */
  apart?: string;
  /** Whether keys are the person's for the editor alone where they go to `stage`, in a page that has more in it: its Escape is the page's own, and a Tab before anything is typed. */
  within?: boolean;
};

export type HeldKeys = {
  /** A place was pressed in what is read: what is typed from now on goes there. */
  press: (place: object | null) => void;
  /** Puts what was typed before this began first. */
  before: (kept: Kept[]) => void;
  /** Puts what was typed elsewhere since, told late, after that and before what was typed here. */
  after: (kept: Kept[]) => void;
  /** Whether anything typed is kept, or waits for a place. */
  waits: () => boolean;
  /** Has them written here again, as the page is given the keys back. */
  focus: () => void;
  /**
   * Has the editor take the keys: `take` gives it the keyboard and puts in what was kept, what is pressed meanwhile too,
   * as it is added. What has no place to be found, and what is typed from then on, waits until the editor is pressed, and
   * goes in there. `rests` answers once no key was pressed for a moment, nor a letter is being put together where they are
   * kept: the keyboard is taken then. `drawn` once what is read is, where a place pressed in an earlier page is looked for.
   */
  hand: (take: (kept: Pressed[], rests: () => Promise<void>) => Promise<Taken>, drawn?: Promise<unknown>) => Promise<void>;
  /** Lets go of the keys: once the editor has them, or where there will be none, whatever is kept. */
  release: (whole?: boolean) => void;
};

/** A press that tells no place, as before anything of the file is drawn: for the one there is, where a file has one alone (editorTakes.js). */
export const untold: { untold: true };

/** Words typed with no place for them, as they go where one is pressed: the words and their lines. What took away or moved did it among them. */
export function wordsOf(kept: Pressed[]): Kept[];

/**
 * Keeps the keys pressed over `stage` till an editor takes them (hand), telling what each did (`told`). `over` says what
 * is there, `label` names the field they are written in, `windowOver` whether something over the page has the keys, and
 * `view` what the keys that move scroll while nothing is typed or pressed yet; where none, they are kept too. `byKey` has
 * the field take the focus only as a letter is pressed, on a screen that brings its own keyboard up for it.
 * `commands` tells a shortcut the editor and its menus will answer, wherever on the page it is pressed: kept in its turn;
 * where none, no shortcut is.
 */
export function keepKeys(stage: HTMLElement, told: Tell, options?: {
  over?: KeptOver; label?: string; windowOver?: () => boolean; ahead?: KeptAhead | null; view?: () => HTMLElement | null; byKey?: boolean;
  commands?: (event: KeyboardEvent) => boolean;
}): HeldKeys;
