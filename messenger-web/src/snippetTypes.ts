// The kinds a snippet may be, as Slack's "코드조각 생성" lists them, each
// with the ending its file is named with (what its kind is read from).
export const SNIPPET_TYPES: [string, string][] = [
  ["APL", "apl"], ["AppleScript", "applescript"], ["ASN.1", "asn1"], ["ASP.NET", "aspx"], ["Asterisk", "conf"], ["Bf", "bf"], ["C", "c"],
  ["C#", "cs"], ["C++", "cpp"], ["Clojure", "clj"], ["CMake", "cmake"], ["Cobol", "cob"], ["CoffeeScript", "coffee"], ["ColdFusion", "cfm"],
  ["Crystal", "cr"], ["CSS", "css"], ["CSV", "csv"], ["Cypher", "cypher"], ["D", "d"], ["Dart", "dart"], ["Diff", "diff"], ["Django", "djhtml"],
  ["Docker", "dockerfile"], ["DTD", "dtd"], ["Dylan", "dylan"], ["EBNF", "ebnf"], ["ECL", "ecl"], ["Eiffel", "e"], ["EJS", "ejs"],
  ["Elixir", "ex"], ["Elm", "elm"], ["ERB", "erb"], ["Erlang", "erl"], ["F#", "fs"], ["Factor", "factor"], ["FCL", "fcl"], ["Forth", "fth"],
  ["Fortran", "f90"], ["Gas", "s"], ["Gherkin", "feature"], ["Go", "go"], ["GraphQL", "graphql"], ["Groovy", "groovy"], ["GSS", "gss"],
  ["HAML", "haml"], ["Handlebars", "hbs"], ["Haskell", "hs"], ["Haxe", "hx"], ["HTML", "html"], ["HTTP", "http"], ["IDL", "idl"],
  ["INI", "ini"], ["Java", "java"], ["JavaScript", "js"], ["Jinja2", "j2"], ["JSON", "json"], ["JSON-LD", "jsonld"], ["JSP", "jsp"],
  ["JSX", "jsx"], ["Julia", "jl"], ["Kotlin", "kt"], ["LaTeX/sTeX", "tex"], ["LESS", "less"], ["LHS", "lhs"], ["Lisp", "lisp"],
  ["LiveScript", "ls"], ["Lua", "lua"], ["Markdown (raw)", "md"], ["Mathematica", "nb"], ["MATLAB", "m"], ["mbox", "mbox"], ["mIRC", "mrc"],
  ["Modelica", "mo"], ["MscGen", "msc"], ["MUMPS", "mps"], ["Nginx", "nginx"], ["NSIS", "nsi"], ["NTriples", "nt"], ["Objective-C", "mm"],
  ["OCaml", "ml"], ["Oz", "oz"], ["Pascal", "pas"], ["PEG.js", "pegjs"], ["Perl", "pl"], ["PGP", "asc"], ["PHP", "php"], ["Pig", "pig"],
  ["PowerShell", "ps1"], ["ProtoBuf", "proto"], ["Pug/Jade", "pug"], ["Puppet", "pp"], ["Python", "py"], ["Q", "q"], ["R", "r"],
  ["reStructuredText", "rst"], ["RPM", "spec"], ["Ruby", "rb"], ["Rust", "rs"], ["SAS", "sas"], ["Sass", "sass"], ["Scala", "scala"],
  ["Scheme", "scm"], ["SCSS", "scss"], ["Shell", "sh"], ["Sieve", "sieve"], ["Slim", "slim"], ["Smalltalk", "st"], ["Smarty", "tpl"],
  ["Solr", "solr"], ["Soy", "soy"], ["SPARQL", "rq"], ["Spreadsheet", "xlsx"], ["SQL", "sql"], ["SQLite", "sqlite"], ["Stylus", "styl"],
  ["Swift", "swift"], ["Tcl", "tcl"], ["Textile", "textile"], ["TiddlyWiki", "tid"], ["Tiki Wiki", "tiki"], ["TOML", "toml"],
  ["Tornado", "tornado"], ["Troff", "roff"], ["TSV", "tsv"], ["TSX", "tsx"], ["TTCN", "ttcn"], ["TTCN_CFG", "cfg"], ["Turtle", "ttl"],
  ["Twig", "twig"], ["TypeScript", "ts"], ["VB.NET", "vb"], ["VBScript", "vbs"], ["Velocity", "vm"], ["Verilog", "v"], ["VHDL", "vhd"],
  ["Vue.js", "vue"], ["Web IDL", "webidl"], ["XML", "xml"], ["XQuery", "xq"], ["Yacas", "ys"], ["YAML", "yaml"], ["Z80", "z80"],
];

/** A snippet's file name: its title, else "snippet", ending as its kind does where the title says no ending. */
export function snippetName(title: string, ending: string): string {
  const name = title.trim() || "snippet";
  return /\.[A-Za-z0-9]{1,12}$/.test(name) ? name : `${name}.${ending || "txt"}`;
}
