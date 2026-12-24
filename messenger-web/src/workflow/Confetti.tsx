// Bits of colored paper that fall once over the screen as a workflow is published; none for who asked for less motion.
const PIECES = Array.from({ length: 28 }, (_, at) => ({
  insetInlineStart: `${(at * 37) % 100}%`,
  animationDelay: `${(at * 53) % 400}ms`,
}));

export function Confetti() {
  return <span className="m-wf-confetti" aria-hidden="true">{PIECES.map((style, at) => <span key={at} style={style} />)}</span>;
}
