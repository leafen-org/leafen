// Commands sent to an engine together. An engine answers as it draws its next
// frame everything asked of it by then, in the order it was asked: commands
// that follow one another and need no answer in between are sent at once, so
// that they take a frame whatever their number, and nothing a person types
// comes between them. No more than 64 may wait for an answer.
export type Control = { execute: (command: string, parameters?: object) => Promise<unknown> };
export type Call = [command: string, parameters?: object];

/** How many are sent to a frame: fewer than may wait, so that what else asks the engine meanwhile is heard too. */
export const perFrame = 48;

/** Sends commands in order, as many to a frame as may be; their answers, in that order. */
export async function together(control: Control, calls: Call[]): Promise<unknown[]> {
  const answers: unknown[] = [];
  for (let from = 0; from < calls.length; from += perFrame) {
    answers.push(...(await Promise.all(calls.slice(from, from + perFrame).map(([command, parameters]) => control.execute(command, parameters ?? {})))));
  }
  return answers;
}
