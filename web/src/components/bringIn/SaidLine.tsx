import type { Said } from "@/bringInWire.generated";
import { useAskedWords } from "@/lib/useAskedWords";
import { askedPieces } from "../../../../shared-web/src/askedWords";

/** Why something of an import didn't go as asked, each name in it kept apart from the words around it; the server's own words where this screen hasn't its line. */
export function SaidLine({ said }: { said: Said }) {
  const words = useAskedWords();
  const pieces = askedPieces(said, words);
  return <>{pieces?.map((piece, at) => typeof piece === "string" ? piece : <bdi key={at}>{piece.name}</bdi>) ?? said.text}</>;
}
