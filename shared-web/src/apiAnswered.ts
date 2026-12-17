// Whether the server answered a request to one of its APIs, and not something
// in its place: a network's own page, a proxy's refusal. The apps that read
// such an answer judge it here, the drive's screens and the office's.

/**
 * Whether an API of the server's answered: in JSON, or with nothing to say; and a refusal, whoever on the server made it,
 * in JSON that says so in `error`. A guest network's sign-in page at 200 reads as done otherwise, and its 403 as the
 * person's lack of leave.
 */
export async function apiAnswered(response: Response): Promise<boolean> {
  const json = /\bjson\b/iu.test(response.headers.get("content-type") ?? "");
  if (response.ok) return json || response.status === 204;
  // Too large for something on the way stays a refusal: no other time of sending it makes it smaller.
  if (response.status === 413) return true;
  const said = json ? ((await response.clone().json().catch(() => null)) as { error?: unknown } | null) : null;
  return said?.error !== undefined;
}
