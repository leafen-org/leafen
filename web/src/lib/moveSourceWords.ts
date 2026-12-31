// A move from another tool's bundle names that tool where a move from Notion
// names Notion: the import window's lines, by the rule the server's words —
// the report, the check against the source, the inbox — follow too
// (internal/app/bundle_source_words.go moveSourceSentence). A Korean
// "Notion이 …" (what Notion gives or doesn't) becomes what the tool's export
// gives; elsewhere a Korean particle written for "Notion" is written after
// the tool's name as the one that fits it, both forms ("와(과)", "을(를)") where
// the name is in Latin letters (koreanParticles.ts), as the tool's name needn't
// end in the same sound ("Evernote과").
import { followed } from "../../../shared-web/src/koreanParticles";

const named = /Notion(으로|과|을|은|이)?/gu;

const particlePairs: Record<string, string> = { 으로: "(으)로", 과: "와(과)", 을: "을(를)", 은: "은(는)", 이: "이(가)" };

/** One line of a move's words, naming the tool it moves from; as it is for a move from Notion (no tool). */
export function moveSourceSentence(text: string, tool: string | undefined): string {
  if (!tool?.trim()) return text;
  return text.replaceAll("Notion이 ", `${tool} 내보내기가 `)
    .replace(named, (_found, particle: string | undefined) => tool + (particle ? followed(particlePairs[particle] ?? particle, tool) : ""));
}
