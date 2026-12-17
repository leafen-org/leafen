// A description as the details show it: its lines, its list, and its words
// bold, italic, underlined or a link that opens in a tab of its own.
import type { ReactNode } from "react";
import { grouped, linkAddress, plainLines, type DescriptionLine, type DescriptionRun } from "./descriptionLines";

function Run({ run }: { run: DescriptionRun }) {
  let said: ReactNode = run.text;
  if (run.underline) said = <u>{said}</u>;
  if (run.italic) said = <i>{said}</i>;
  if (run.bold) said = <b>{said}</b>;
  const link = run.link && linkAddress(run.link);
  return link ? <a href={link} target="_blank" rel="noopener noreferrer nofollow">{said}</a> : said;
}

const Line = ({ line }: { line: DescriptionLine }) => (line.runs?.length ? line.runs.map((run, index) => <Run key={index} run={run} />) : <br />);

export function DescriptionShown({ words, lines }: { words: string; lines?: DescriptionLine[] }) {
  return (
    <div className="description-shown">
      {grouped(lines ?? plainLines(words)).map((group, index) =>
        group.listed ? (
          <ul key={index}>{group.lines.map((line, at) => <li key={at}><Line line={line} /></li>)}</ul>
        ) : (
          group.lines.map((line, at) => <div key={`${index}.${at}`}><Line line={line} /></div>)
        ),
      )}
    </div>
  );
}
