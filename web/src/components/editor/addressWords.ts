/**
 * An address as it reads: its letters in place of their percent codes
 * ("…/wiki/불국사", not "…/wiki/%EB%B6%88…"), a space too. A code stays where
 * its letter would change what the address says ("%2F", "%25", and "%5C",
 * whose "\" is read as "/"), and where it would show as nothing or turn the
 * words around (a line break, a mark of direction, a wide space); an address
 * whose codes are no letters stays whole.
 */
export function addressWords(address: string) {
  try {
    return decodeURI(address.replace(/%25/gu, "%2525"))
      .replace(/ $|\\|[\p{Cc}\p{Zl}\p{Zp}]|(?! )\p{Zs}|(?![\u200c\u200d])\p{Cf}/gu, encodeURIComponent);
  } catch {
    return address;
  }
}

/**
 * A link's words as a copy gives them in plain text, wherever it is copied
 * from: those of a link that stands as its address with a space among them
 * have it as its code, since an address read again would end there.
 */
export function copiedLinkWords(words: string, link: unknown) {
  return typeof link === "string" && words.includes(" ") && words === addressWords(link) ? words.replace(/ /gu, "%20") : words;
}

/** Text as a copy gives it in plain text, each link in it by copiedLinkWords. */
export function copiedSpansWords(spans: readonly { text: string; link?: string }[]) {
  return spans.map((span) => copiedLinkWords(span.text, span.link)).join("");
}
