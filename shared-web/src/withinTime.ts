// What a page asks of the browser itself — its caches, its workers, its push
// service, what the person lets it do, the store on the disk — is answered in
// milliseconds, but a browser at times answers slowly, and at times never: a
// service worker that never got ready, a phone whose push service never
// started, a store whose opening stays unanswered. What a person waits for,
// signing out before all, goes on without the answer past a while, taken as
// unknown and never as none.

/**
 * What `work` comes to, or a TimeoutError saying `what` once it took longer
 * than that. The work itself goes on: only what waits for it doesn't.
 */
export function within<T>(work: Promise<T>, milliseconds: number, what: string): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const past = new Promise<never>((_, refuse) => {
    timer = setTimeout(() => refuse(new DOMException(what, "TimeoutError")), milliseconds);
  });
  return Promise.race([work, past]).finally(() => clearTimeout(timer));
}
