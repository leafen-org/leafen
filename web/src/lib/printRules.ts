/** A document's rules for paper alone, as text, to lay it out on screen as it prints. */
export function printRules(printed: Document): string {
  const rules: string[] = [];
  for (const sheet of Array.from(printed.styleSheets)) {
    let own: CSSRuleList;
    try {
      own = sheet.cssRules;
    } catch {
      continue;
    }
    for (const rule of Array.from(own)) {
      const media = (rule as CSSMediaRule).media?.mediaText ?? "";
      if (!/\bprint\b/u.test(media) || !("cssRules" in rule)) continue;
      for (const inner of Array.from((rule as CSSMediaRule).cssRules)) rules.push(inner.cssText);
    }
  }
  return rules.join("\n");
}
