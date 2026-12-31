import { createHash } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gofmt } from './gofmt.mjs'

const scriptsRoot = dirname(fileURLToPath(import.meta.url))
const productRoot = resolve(scriptsRoot, '..')

function parseArgs(argv) {
  const options = {
    check: false,
    contract: resolve(productRoot, 'contracts/file-security-policy.json'),
    goOutput: resolve(productRoot, 'internal/app/file_security_policy.generated.go'),
    servedOutput: resolve(productRoot, 'internal/servedfiles/policy.generated.go'),
    tsOutput: resolve(productRoot, 'web/src/fileSecurityPolicy.generated.ts'),
  }
  for (let index = 0; index < argv.length; index += 1) {
    const argument = argv[index]
    if (argument === '--check') {
      options.check = true
      continue
    }
    const key = {
      '--contract': 'contract',
      '--go-output': 'goOutput',
      '--served-output': 'servedOutput',
      '--ts-output': 'tsOutput',
    }[argument]
    if (!key || !argv[index + 1]) throw new Error(`unknown or incomplete argument: ${argument}`)
    options[key] = resolve(productRoot, argv[index + 1])
    index += 1
  }
  return options
}

function assertStringList(values, label) {
  if (!Array.isArray(values) || values.length === 0 || values.some((value) => typeof value !== 'string' || !value)) {
    throw new Error(`${label} must be a nonempty string list`)
  }
  if (new Set(values).size !== values.length) throw new Error(`${label} contains duplicates`)
  if ([...values].sort().join('\n') !== values.join('\n')) throw new Error(`${label} must be sorted`)
}

// What a browser runs or draws as a document of Leafen's own: a script (the
// JavaScript types WHATWG's MIME Sniffing names, which a script tag loads
// even under nosniff), a style sheet, HTML or XML. None may be served as it
// is; the allow list below is checked against them so it never grows into one.
const runnableContentTypes = new Set([
  'application/ecmascript', 'application/javascript', 'application/x-ecmascript', 'application/x-javascript',
  'text/ecmascript', 'text/javascript', 'text/javascript1.0', 'text/javascript1.1', 'text/javascript1.2',
  'text/javascript1.3', 'text/javascript1.4', 'text/javascript1.5', 'text/jscript', 'text/livescript',
  'text/x-ecmascript', 'text/x-javascript', 'text/css', 'text/html', 'application/xhtml+xml', 'application/xml',
  'text/xml', 'text/xsl', 'image/svg+xml',
])

function runnableContentType(value) {
  return runnableContentTypes.has(value) || value.endsWith('+xml') || value.endsWith('/xml')
}

function assertContract(contract) {
  if (contract?.schemaVersion !== 2 || contract?.name !== 'file-security-policy') {
    throw new Error('file security policy must use schemaVersion 2')
  }
  if (contract.defaultContentType !== 'application/octet-stream') {
    throw new Error('file security policy must retain the binary fallback')
  }
  if (!Number.isSafeInteger(contract.maxContentTypeLength) || contract.maxContentTypeLength < 1) {
    throw new Error('file security policy requires a positive MIME length bound')
  }
  for (const key of ['invalidContentType', 'unsafeType']) {
    if (!/^LEAFEN_[A-Z0-9_]+$/u.test(contract.errors?.[key] ?? '')) {
      throw new Error(`file security policy requires ${key}`)
    }
  }
  // The allow list: the types Leafen serves a stored file as, from its own
  // origin; any other is served as the binary fallback, to save.
  assertStringList(contract.servedContentTypes, 'servedContentTypes')
  if (!contract.servedContentTypes.includes(contract.defaultContentType)) {
    throw new Error('servedContentTypes must hold the binary fallback')
  }
  for (const value of contract.servedContentTypes) {
    if (value !== value.toLowerCase() || !/^[a-z0-9][a-z0-9.+-]*\/[a-z0-9][a-z0-9.+-]*$/u.test(value)) {
      throw new Error(`servedContentTypes ${value} must be a lowercase media type`)
    }
    if (runnableContentType(value)) throw new Error(`servedContentTypes ${value} is a type a browser runs`)
  }
  // The type a file stored without one is served as, by its name's extension.
  const extensions = Object.keys(contract.extensionContentTypes ?? {})
  assertStringList(extensions, 'extensionContentTypes')
  for (const [extension, value] of Object.entries(contract.extensionContentTypes)) {
    if (!/^[a-z0-9]+$/u.test(extension)) throw new Error(`extensionContentTypes ${extension} must be a lowercase extension`)
    if (!contract.servedContentTypes.includes(value)) throw new Error(`extensionContentTypes ${extension} must name a served type`)
  }
  // HTML a build with the app platform keeps, to open only in a frame with no
  // origin (docs/app-platform.md 14): served only as an attachment with no
  // origin and no scripts, never inline from Leafen's origin.
  if (contract.sandboxedHtml?.contentType !== 'text/html') throw new Error('sandboxedHtml must name text/html')
  assertStringList(contract.sandboxedHtml.extensions, 'sandboxedHtml.extensions')
  // An SVG drawing is served as the drawing the server cleaned of what could
  // run or reach out, under a policy with no origin; saved, as its bytes, to
  // save.
  if (contract.cleanedSvg?.contentType !== 'image/svg+xml') throw new Error('cleanedSvg must name image/svg+xml')
  // What cleaning a drawing takes out of it whole, the pictures it may hold
  // as data, and the functions of a style that take an address as a plain
  // string: one table for the drawings the server cleans (drawing.go) and the
  // diagrams the page draws (web/src/lib/cleanDrawing.ts).
  for (const part of ['extensions', 'leftOut', 'heldPictures', 'styleAddressFunctions']) {
    assertStringList(contract.cleanedSvg[part], `cleanedSvg.${part}`)
  }
}

// What the documents keep a file as (product_file_security.go).
function renderGo(contract, digest) {
  return formattedGo([
    ...goHead('app', digest),
    'const (',
    `\tdefaultFileContentType = ${JSON.stringify(contract.defaultContentType)}`,
    `\tmaxFileContentTypeLength = ${contract.maxContentTypeLength}`,
    `\terrorCodeFileContentTypeInvalid = ${JSON.stringify(contract.errors.invalidContentType)}`,
    `\terrorCodeFileUnsafeType = ${JSON.stringify(contract.errors.unsafeType)}`,
    ')',
    '',
    `const sandboxedHTMLContentType = ${JSON.stringify(contract.sandboxedHtml.contentType)}`,
    '',
    'var sandboxedHTMLExtensions = map[string]struct{}{',
    ...contract.sandboxedHtml.extensions.map((value) => `\t${JSON.stringify(value)}: {},`),
    '}',
    '',
    `const cleanedSVGContentType = ${JSON.stringify(contract.cleanedSvg.contentType)}`,
    '',
    'var cleanedSVGExtensions = map[string]struct{}{',
    ...contract.cleanedSvg.extensions.map((value) => `\t${JSON.stringify(value)}: {},`),
    '}',
    '',
  ])
}

// How a stored file of the documents or a service goes out (internal/servedfiles).
function renderServedGo(contract, digest) {
  return formattedGo([
    ...goHead('servedfiles', digest),
    'const (',
    `\tdefaultType = ${JSON.stringify(contract.defaultContentType)}`,
    `\thtmlType = ${JSON.stringify(contract.sandboxedHtml.contentType)}`,
    `\tdrawingType = ${JSON.stringify(contract.cleanedSvg.contentType)}`,
    ')',
    '',
    // A list, not a map: gofmt releases align a map's long keys differently.
    'var servedTypeList = []string{',
    ...contract.servedContentTypes.map((value) => `\t${JSON.stringify(value)},`),
    '}',
    '',
    'var extensionTypes = map[string]string{',
    ...Object.entries(contract.extensionContentTypes).map(([extension, value]) => `\t${JSON.stringify(extension)}: ${JSON.stringify(value)},`),
    '}',
    '',
    '// drawingLeftOut are the elements a cleaned drawing is written without, with',
    '// all they hold: what runs, embeds another document, or changes a link as it',
    '// plays.',
    `var drawingLeftOut = []string{${contract.cleanedSvg.leftOut.map((value) => JSON.stringify(value)).join(', ')}}`,
    '',
    '// heldPictureKinds are the raster pictures a drawing may hold as data.',
    `var heldPictureKinds = []string{${contract.cleanedSvg.heldPictures.map((value) => JSON.stringify(value)).join(', ')}}`,
    '',
    '// styleStringAddresses are the functions that may take an address as a',
    '// plain string, by their names as nextStyleReach finds them.',
    `var styleStringAddresses = []string{${contract.cleanedSvg.styleAddressFunctions.map((value) => JSON.stringify(`${value}(`)).join(', ')}}`,
    '',
  ])
}

function goHead(name, digest) {
  return [
    '// Code generated by scripts/generate-file-security-policy.mjs. DO NOT EDIT.',
    `// Contract SHA-256: ${digest}`,
    '',
    `package ${name}`,
    '',
  ]
}

function formattedGo(lines) {
  const formatted = gofmt(lines.join('\n'))
  if (formatted.status !== 0) throw new Error(formatted.stderr || 'gofmt failed')
  return formatted.stdout
}

function renderTypeScript(contract, digest) {
  return [
    '// Code generated by scripts/generate-file-security-policy.mjs. DO NOT EDIT.',
    `// Contract SHA-256: ${digest}`,
    '',
    `export const defaultFileContentType = ${JSON.stringify(contract.defaultContentType)};`,
    `export const maxFileContentTypeLength = ${contract.maxContentTypeLength};`,
    'export const fileSecurityErrorCodes = {',
    `  invalidContentType: ${JSON.stringify(contract.errors.invalidContentType)},`,
    `  unsafeType: ${JSON.stringify(contract.errors.unsafeType)},`,
    '} as const;',
    '',
    `export const sandboxedHtmlContentType = ${JSON.stringify(contract.sandboxedHtml.contentType)};`,
    `export const sandboxedHtmlExtensions = ${JSON.stringify(contract.sandboxedHtml.extensions)} as const;`,
    '',
    '// What a cleaned drawing is written without (internal/servedfiles/drawing.go, lib/cleanDrawing.ts).',
    `export const drawingLeftOut: readonly string[] = ${JSON.stringify(contract.cleanedSvg.leftOut)};`,
    `export const drawingHeldPictures: readonly string[] = ${JSON.stringify(contract.cleanedSvg.heldPictures)};`,
    `export const drawingStyleAddressFunctions: readonly string[] = ${JSON.stringify(contract.cleanedSvg.styleAddressFunctions)};`,
    '',
  ].join('\n')
}

function checkOrWrite(path, expected, check) {
  if (check) {
    let actual = ''
    try {
      actual = readFileSync(path, 'utf8')
    } catch (error) {
      if (error?.code !== 'ENOENT') throw error
    }
    if (actual !== expected) {
      process.stderr.write(`stale generated output: ${relative(productRoot, path)}\n`)
      process.exitCode = 1
    }
    return
  }
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, expected)
}

function main() {
  const options = parseArgs(process.argv.slice(2))
  const source = readFileSync(options.contract, 'utf8')
  const contract = JSON.parse(source)
  assertContract(contract)
  const digest = createHash('sha256').update(source).digest('hex')
  checkOrWrite(options.goOutput, renderGo(contract, digest), options.check)
  checkOrWrite(options.servedOutput, renderServedGo(contract, digest), options.check)
  checkOrWrite(options.tsOutput, renderTypeScript(contract, digest), options.check)
}

try {
  main()
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`)
  process.exitCode = 1
}
