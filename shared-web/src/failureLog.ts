// What a service's screen leaves in the browser's log of a failure it has no
// words for. The reader is told only that it couldn't be done, in their
// language; the log names the failure for whoever looks into it: the
// service, the server's code for it, the kind of error, and where in the
// app's files it was thrown. The server's sentence and an error's own
// message stay out — they may hold a file's name, an address or what a
// person wrote, and a log is copied into reports. The pages write theirs
// down by the same rule (web/src/lib/safeErrorLog.ts).

const CODE = /^[A-Za-z][A-Za-z0-9_.:-]{0,63}$/;
const THROWN_AT = /\/(assets\/[A-Za-z0-9_.-]+\.js:[1-9][0-9]*:[1-9][0-9]*)(?=$|[)\s])/m;

/** Writes down a failure by its code, or by the error it is, or both; code is left out where it is a sentence. */
export function logFailure(service: "messenger" | "drive" | "office" | "platform", failure: { code?: string; error?: unknown }): void {
  const error = failure.error instanceof Error ? failure.error : undefined;
  const at = THROWN_AT.exec(error?.stack ?? "")?.[1];
  console.warn("[product-error]", {
    operation: `${service}.failure-without-words`,
    ...(failure.code && CODE.test(failure.code) ? { errorCode: failure.code } : {}),
    ...(error && CODE.test(error.name) ? { errorClass: error.name } : {}),
    ...(at ? { at } : {}),
  });
}
