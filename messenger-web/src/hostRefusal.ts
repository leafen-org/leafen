// Why a file another organization's server keeps doesn't open here, as this
// server says it on the first line of its refusal: an address read on the
// way, this server's or the other's (federation_plain.go's plainServed).
const PLAIN = new Set(["plain_address", "peer_plain_address"]);

/** The refusal's code where an answer for a file's bytes is one for an address read on the way, else "". */
export async function plainRefusalOf(answer: Response): Promise<string> {
  if (answer.status !== 403) return "";
  const code = (await answer.text()).split("\n", 1)[0]!.trim();
  return PLAIN.has(code) ? code : "";
}

/** Asks for a file's first byte only, to learn why it didn't open: "" where it isn't for an address read on the way. */
export async function whyFileWontOpen(url: string): Promise<string> {
  try {
    return await plainRefusalOf(await fetch(url, { credentials: "same-origin", headers: { Range: "bytes=0-0" } }));
  } catch {
    return "";
  }
}
