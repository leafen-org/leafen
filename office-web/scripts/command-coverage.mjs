// Makes src/menus/command-coverage.json: each command of the three engines,
// as each engine lists them (engine.commands — read in a browser with a file
// open, and given here as files), with where the office reaches it, or why
// it is left out. The office shows its own menus and toolbar in place of the
// engines' ribbons, so no ribbon command may be left out unsaid (the user's
// choices, 2026-12-14): one the office has a place for is there — its menu bar
// and toolbar (src/menus/reach.ts) —, or the engine's own shortcut reaches it,
// or it is done in the file itself with the pointer and keys ("canvas"), or,
// one of Word's, Excel's and PowerPoint's own, the menus' search finds it by
// the name their ribbons call it, in English or Korean ("search"); those left
// out say why (`omitted`, by the rules below). A check that every command an
// engine lists is in the table, every menu or tool place is still in the menus
// and every searched one is found keeps it so.
//
// A command's Korean name is the one Craft's own Korean catalog gives its
// English label (storytold/craft-i18n at the commit the engines were built
// with, Apache-2.0 or MIT: locales/ko/common.tsv and wordcraft.tsv), else the
// one written in the table by hand, which stays when it is made again.
//
//   node scripts/command-coverage.mjs <docx.json> <xlsx.json> <pptx.json> [<ko catalog.tsv> …]
import { readFileSync, writeFileSync, existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { engineKeysOf, written } from './engine-keys.mjs'

const root = fileURLToPath(new URL('..', import.meta.url))
const out = `${root}/src/menus/command-coverage.json`
const [docx, xlsx, pptx, ...catalogs] = process.argv.slice(2)
if (!docx || !xlsx || !pptx) {
  console.error('usage: node scripts/command-coverage.mjs <docx.json> <xlsx.json> <pptx.json>')
  process.exit(2)
}
const kept = existsSync(out) ? JSON.parse(readFileSync(out, 'utf8')) : {}

// Craft's Korean catalogs: English source text → Korean, by the file's own columns (context, source, translation).
const korean = new Map()
for (const file of catalogs) {
  for (const line of readFileSync(file, 'utf8').split('\n')) {
    if (line.startsWith('#')) continue
    const [context, source, translation] = line.split('\t')
    if (source && translation && !context?.startsWith('@') && !korean.has(source)) korean.set(source, translation)
  }
}

/** The ribbons' places Craft's catalog has no Korean for, in Office's own Korean words (written for Leafen). */
const placesInKorean = {
  'Active Field': '활성 필드', 'Add-ins': '추가 기능', 'Advanced Animation': '고급 애니메이션', 'Align or Distribute': '맞춤 또는 배분', Analysis: '분석',
  Calculation: '계산', Calculations: '계산', 'Cell Controls': '셀 컨트롤', Cells: '셀', 'Chart Styles': '차트 스타일', Charts: '차트',
  'Conditional Formatting': '조건부 서식', 'Current Selection': '현재 선택 영역', 'Data Tools': '데이터 도구', 'Data Validation': '데이터 유효성 검사',
  'Defined Names': '정의된 이름', Designer: '디자이너', 'Draw Borders': '테두리 그리기', Drawing: '그리기', 'Edit Master': '마스터 편집',
  'Edit Shape': '도형 편집', Filters: '필터', 'Find & Select': '찾기 및 선택', Forecast: '예측', 'Formula Auditing': '수식 분석', Formulas: '수식',
  'Freeze Panes': '틀 고정', 'Function Library': '함수 라이브러리', 'Get & Transform Data': '데이터 가져오기 및 변환', 'Hide & Unhide': '숨기기 및 숨기기 취소',
  'Master Layout': '마스터 레이아웃', 'Master Views': '마스터 보기', 'Page Layout': '페이지 레이아웃', 'Paragraph Tools': '단락 도구', PivotTable: '피벗 테이블',
  'PivotTable Analyze': '피벗 테이블 분석', 'PivotTable Design': '피벗 테이블 디자인', 'PivotTable Styles': '피벗 테이블 스타일', Placeholders: '개체 틀',
  'Print Area': '인쇄 영역', 'Queries & Connections': '쿼리 및 연결', 'Rotate or Flip': '회전 또는 대칭', 'Scale to Fit': '크기 조정', 'Scripting Tools': '스크립팅 도구',
  'Set Up': '설정', 'Sheet Options': '시트 옵션', 'Slides From': '슬라이드 가져오기', 'Sort & Filter': '정렬 및 필터', Sparklines: '스파크라인',
  'Start Slide Show': '슬라이드 쇼 시작', 'Transition to This Slide': '이 슬라이드로 전환', 'Video Format': '비디오 형식', 'What-If Analysis': '가상 분석',
  'Workbook Views': '통합 문서 보기',
}

/**
 * The commands left out, and why: those the page around the engine does in
 * its own way, and those no person runs from a ribbon.
 */
const left = [
  [/^(file\.(new|open|save|saveAs|close|closeDocument|share|openBytes|saveBytes|info)|app\.backstage|ui\.backstage)$/, 'The office does this itself: its own File menu, its head and the drive open, save, share and close the file.'],
  [/^file\.export$/, 'The engine\'s Export window (app.exportDialog) asks for the format and hands the file over.'],
  [/^font\.(add|list|remove|loadSystem|missing|rescan|used)$/, 'The office hands the engine the fonts a file needs (catalog-apps/office-editor/ui/fonts.js); there are none of the person\'s to add.'],
  [/^ui\.print/, 'The office prints through its own File › Print, as a PDF the browser prints.'],
  [/^(ui\.window\.|app\.(about|checkForUpdates|checkUpdates)$|ui\.ribbonTab$|ui\.pythonMode$)/, 'The engine\'s own window, which the office\'s page stands in for: its title bar, ribbon and updates.'],
]
/**
 * The values a command can't run without, by its engine's own words for them (engine.commands' params): the
 * names at the top level of its braces with no "?" and no other way beside them ("a | b").
 */
function needs(params) {
  // The first group of braces alone: what follows it ("→ {…}") is what the command answers.
  const text = params ?? ''
  const open = text.indexOf('{')
  if (open < 0 || text.slice(0, open).trim()) return []
  let close = open
  for (let depth = 0; close < text.length; close++) {
    if (text[close] === '{') depth++
    if (text[close] === '}' && --depth === 0) break
  }
  const inner = text.slice(open + 1, close)
  if (!inner) return []
  const parts = []
  let depth = 0
  let part = ''
  let quoted = false
  for (const letter of inner) {
    // A comma inside an example's quotes ("B:B,D:F") parts nothing.
    if (letter === '"') quoted = !quoted
    if (!quoted && '{[('.includes(letter)) depth++
    if (!quoted && '}])'.includes(letter)) depth--
    if (letter === ',' && depth === 0 && !quoted) (parts.push(part), (part = ''))
    else part += letter
  }
  parts.push(part)
  // One whose value is one of a few words ("kind": "a|b") isn't asked: the engine takes its first; one of two that
  // may be given ("width: 64 (pixels) | chars: 8.43") is asked by the first.
  const words = (one) => /:\s*"?[A-Za-z][\w-]*(\s*\|\s*[A-Za-z][\w-]*)+"?\s*(\(.*)?$/u.test(one.trim())
  // A part that names no value ("one run of pages each") is the engine's words about the one before.
  return parts.map((one) => [one, /^\s*"?([A-Za-z_]\w*)"?(\?)?\s*(:|$)/.exec(one)]).filter(([one, found]) => found && !found[2] && !words(one))
    .map(([, found]) => found[1]).filter((name, at, all) => all.indexOf(name) === at)
}
/**
 * Other names people know a command by, past its ribbon's: Office's own Korean words where Craft's catalog says
 * another ("메일 병합" for its "편지 병합"), and the feature a group of commands makes up.
 */
const aka = [
  [/^mailings\.start$/, ['메일 병합', 'Mail Merge']],
  [/^mailings\.(?!start$)/, ['메일 병합 도구', 'Mail Merge tools']],
  [/^review\.trackChanges$/, ['수정 내용 추적', '제안 모드', 'Suggesting']],
  [/^references\.(toc|updateToc|removeToc)$/, ['차례', 'TOC']],
  [/^(insert\.(header|footer|editHeader|editFooter)|hf\.)/, ['머리말', '꼬리말']],
  [/^view\.freeze|^view\.unfreeze/, ['고정', 'Freeze']],
  [/^(insert\.pivot|pivot\.)/, ['Pivot', '피벗']],
  [/^insert\.wordArt$/, ['WordArt', 'Word art', '워드아트']],
  [/^app\.exportDialog$/, ['다른 형식으로 다운로드', 'Download in another format', 'GIF']],
  [/^format\.fontDialog$/, ['글꼴 설정', 'Font settings']],
]
/** Commands the office names itself, whatever an engine or Craft's catalog calls them. */
const ownNames = { 'insert.wordArt': { label: 'Decorative text', ko: '꾸민 글자' } }
/** Not on the engine's ribbon, and found by the menus' search all the same: a window of the engine's own that no line opens. */
const windowed = new Set(['app.exportDialog'])
const ribbonless = 'Not on the engine\'s ribbon: a command for programs — agents and the page around the engine — not for a person.'
/** Done in the file itself, with the pointer and the keys. */
const inTheFile = new Set(['Navigation', 'Editing'])
/** Commands seen in the engines' own right-click menus in the file (a screenshot of each; the engines don't list their menus). */
const inEngineMenus = {
  // A sheet's tab, right-clicked (GridCraft 0.20.0, 2026-12-14).
  xlsx: new Set(['home.deleteSheet', 'sheet.rename', 'sheet.move', 'sheet.tabColor', 'sheet.hide', 'sheet.unhide']),
}
// The shared screens' code as the build finds it (vite.config.ts): the menus read the signed-in requests' module.
const server = await createServer({ configFile: false, root, server: { middlewareMode: true, hmr: false }, appType: 'custom', logLevel: 'error', optimizeDeps: { noDiscovery: true, include: [] },
  // What the shared code imports is this folder's, as the build has it.
  resolve: { alias: { '@leafen/shared-web': `${root}/../shared-web/src` }, dedupe: ['react', '@phosphor-icons/react'] } })
try {
  const { reachOf } = await server.ssrLoadModule('/src/menus/reach.ts')
  const word = await server.ssrLoadModule('/src/menus/word.ts')
  const sheets = await server.ssrLoadModule('/src/menus/sheets.ts')
  const slides = await server.ssrLoadModule('/src/menus/slides.ts')
  const equations = await server.ssrLoadModule('/src/menus/equationBar.ts')
  // The document's mode list stands at the toolbar's end, its equation toolbar under it (useMenus.tsx).
  const engines = {
    docx: { list: docx, reach: await reachOf(word.wordMenus, [...word.wordTools, { label: 'menu.mode', shown: () => '', width: 0, lines: word.wordModes }, ...equations.equationTools]) },
    xlsx: { list: xlsx, reach: await reachOf(sheets.sheetMenus, sheets.sheetTools) },
    pptx: { list: pptx, reach: await reachOf(slides.slideMenus, slides.slideTools) },
  }
  const table = {
    about: 'Each command of the three engines (engine.commands): `label` its English name and `ko` its Korean one, `ribbon` and `koRibbon` its place on the engine\'s ribbon, `aka` other names people know it by, and `reach` where the office reaches it — "menu:" a line of its menu bar and "tool:" its toolbar, by their label keys; "keys:" the engine\'s own shortcut; "canvas" in the file itself, with the pointer and the keys or the engine\'s own right-click menu; "search" the menus\' search, by those names (src/menus/searchIndex.ts) —, with `needs` what it can\'t run without, or `omitted` with why. Made by scripts/command-coverage.mjs; `ko` and `koRibbon` are Craft\'s own Korean catalog\'s (storytold/craft-i18n, Apache-2.0 or MIT) where it has them, else written for Leafen; `omitted` and the names written by hand are kept.',
  }
  for (const [kind, { list, reach }] of Object.entries(engines)) {
    const commands = JSON.parse(readFileSync(list, 'utf8'))
    const entries = {}
    for (const command of commands) {
      const ribbon = command.location ?? (command.menu?.length ? command.menu.join(' › ') : '')
      const places = [...(reach.get(command.id) ?? [])].sort()
      const shortcut = command.shortcut_mac ?? command.shortcut
      if (shortcut) places.push(`keys:${shortcut}`)
      const before = kept[kind]?.[command.id]
      const rule = left.find(([test]) => test.test(command.id))
      // What the menus, the toolbar or a shortcut reach is reached, whatever a rule says of the command.
      const omitted = places.length ? undefined : rule?.[1] ?? before?.omitted ?? (ribbon || windowed.has(command.id) ? undefined : ribbonless)
      if (inEngineMenus[kind]?.has(command.id)) places.push('canvas')
      if (!omitted && !places.length) places.push(inTheFile.has(ribbon) ? 'canvas' : 'search')
      const own = ownNames[command.id]
      const ko = own?.ko ?? korean.get(command.label) ?? before?.ko
      // The ribbon's place in Korean, each part as Craft's catalog says it, where it says all of them.
      const parts = ribbon ? ribbon.split(' › ').map((part) => korean.get(part) ?? placesInKorean[part]) : []
      const koRibbon = parts.length && parts.every(Boolean) ? parts.join(' › ') : before?.koRibbon
      const also = aka.filter(([test]) => test.test(command.id)).flatMap(([, names]) => names)
      entries[command.id] = {
        label: own?.label ?? command.label,
        ...(ko ? { ko } : {}),
        ...(ribbon ? { ribbon } : {}),
        ...(koRibbon ? { koRibbon } : {}),
        ...(also.length && !omitted ? { aka: also } : {}),
        ...(omitted ? { omitted } : { reach: places, ...(needs(command.params).length ? { needs: needs(command.params) } : {}) }),
      }
    }
    table[kind] = entries
    const tally = (test) => Object.values(entries).filter(test).length
    console.log(`${kind}: ${commands.length} commands — menu or tool ${tally((e) => e.reach?.some((p) => /^(menu|tool):/.test(p)))}, keys only ${tally((e) => e.reach?.every((p) => p.startsWith('keys:')))}, canvas ${tally((e) => e.reach?.includes('canvas'))}, search ${tally((e) => e.reach?.includes('search'))}, left out ${tally((e) => e.omitted)}; no Korean name ${tally((e) => !e.omitted && !e.ko)}`)
  }
  writeFileSync(out, `${JSON.stringify(table, null, 1)}\n`)
  // The engines' own shortcuts for the Keyboard shortcuts window, in step with the table.
  writeFileSync(`${root}/src/menus/engine-keys.json`, written(engineKeysOf(table)))
} finally {
  await server.close()
}
