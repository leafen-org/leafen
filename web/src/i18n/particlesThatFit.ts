import type { PostProcessorModule } from "i18next";
import { particlesOfLine } from "../../../shared-web/src/koreanParticles";

// A Korean line writes a particle after a value as its pair ("{{title}}을(를)",
// check-korean-copy.mjs); here the value is known, and the form that fits it is
// said ("회의록을").
export const particlesThatFit: PostProcessorModule = {
  type: "postProcessor",
  name: "particlesThatFit",
  process(value: string, _key: string | string[], options: Record<string, unknown> & { i18nResolved?: { usedLng?: string } }) {
    return options?.i18nResolved?.usedLng === "ko" ? particlesOfLine(value, Object.values({ ...options, ...(options.replace as object | undefined) })) : value;
  },
};
