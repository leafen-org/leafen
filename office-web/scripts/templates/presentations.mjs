// The PowerPoint templates, in Korean and English: `t` gives the words of the
// language being made. A shape is [kind, [x, y, width, height] in inches, ground, text, style].
import { looks } from "./looks.mjs";

const card = (at, head, lines, colour = "accent") => [
  ["roundRect", at, "light"], ["rect", [at[0], at[1] + 0.35, 0.07, 0.5], colour],
  ["text", [at[0] + 0.3, at[1] + 0.3, at[2] - 0.6, 0.6], null, head, { size: 20, bold: true, colour: "dark", anchor: "ctr" }],
  ["text", [at[0] + 0.3, at[1] + 1.05, at[2] - 0.6, at[3] - 1.3], null, lines, { size: 16 }],
];
const picture = (at, words) => ["rect", at, "light", words, { size: 14, colour: "7A7A7A", align: "ctr", line: "accent2" }];
const figure = ([x, y, w], value, words) => [["text", [x, y, w, 1], null, value, { size: 48, bold: true, colour: "accent" }], ["text", [x, y + 1.05, w, 0.9], null, words, { size: 16, colour: "dark" }]];

export const presentations = [
  {
    id: "pitch", category: "work", look: { ...looks.blue, cover: "tower" }, name: ["사업 소개", "Pitch"],
    slides: (t) => [
      { layout: "title", title: t("[회사 이름]", "[Company]"), body: t("한 문장으로 무엇을 하는 회사인지 말합니다", "What you do, in one sentence") },
      { layout: "content", title: t("어떤 문제를 푸나요", "The problem"), body: t(["누가 이 문제를 겪는지", "지금은 어떻게 버티고 있는지", "그래서 무엇을 잃고 있는지"], ["Who has it", "How they get by today", "What that costs them"]) },
      { layout: "only", title: t("우리의 답", "Our answer"), shapes: [picture([0.8, 1.7, 6.4, 4.9], t("제품 화면이나 사진", "A picture of the product")), ["text", [7.6, 1.7, 4.9, 4.9], null, t(["**하나.** 가장 큰 차이 한 가지", "**둘.** 쓰는 사람이 얻는 것", "**셋.** 왜 지금 되는지"], ["**One.** The biggest difference", "**Two.** What people get from it", "**Three.** Why it works now"]), { size: 20, anchor: "ctr" }]] },
      { layout: "only", title: t("숫자로 본 지금", "Where we are"), shapes: [...figure([0.8, 2.4, 3.7], "1,200", t("쓰는 곳", "customers")), ...figure([4.8, 2.4, 3.7], "96%", t("다음 달에도 쓰는 비율", "stay the next month")), ...figure([8.8, 2.4, 3.7], "3.4×", t("지난해보다 늘어난 매출", "revenue on last year")), ["text", [0.8, 6.2, 11.7, 0.5], null, t("~숫자는 보기입니다. 우리 것으로 바꾸고 기준 날짜를 적으세요.~", "~Example figures. Put in your own, with the date they are from.~"), { size: 12 }]] },
      { layout: "only", title: t("시장과 경쟁", "Market"), shapes: [...card([0.8, 1.7, 3.7, 4.6], t("시장 크기", "Size"), t(["[금액]", "어떻게 셈했는지"], ["[Amount]", "How you counted it"])), ...card([4.8, 1.7, 3.7, 4.6], t("다른 선택지", "Alternatives"), t(["[경쟁사]", "그대로 두기"], ["[Competitor]", "Doing nothing"])), ...card([8.8, 1.7, 3.7, 4.6], t("우리가 다른 점", "Why us"), t(["따라 하기 어려운 한 가지"], ["One thing hard to copy"]))] },
      { layout: "content", title: t("함께하고 싶은 것", "What we ask"), body: t(["필요한 금액과 쓸 곳", "열두 달 뒤의 모습", "연락: [이름] · [메일]"], ["How much, and what for", "Where we will be in twelve months", "Contact: [Name] · [Mail]"]) },
    ],
  },
  {
    id: "status", category: "work", look: { ...looks.teal, cover: "ground" }, name: ["프로젝트 현황", "Project status"],
    slides: (t) => [
      { layout: "title", title: t("[프로젝트] 현황", "[Project] status"), body: t("[날짜] · [이름]", "[Date] · [Name]") },
      { layout: "only", title: t("한눈에 보기", "At a glance"), shapes: [...card([0.8, 1.7, 3.7, 4.6], t("일정", "Schedule"), t(["계획대로", "다음 마디: [날짜]"], ["On track", "Next milestone: [date]"])), ...card([4.8, 1.7, 3.7, 4.6], t("예산", "Budget"), t(["쓴 돈 62%", "남은 돈 [금액]"], ["62% spent", "[Amount] left"])), ...card([8.8, 1.7, 3.7, 4.6], t("걱정거리", "Risks"), t(["부품 납품이 늦어질 수 있음"], ["Parts may come late"]), "accent2")] },
      { layout: "content", title: t("지난번 뒤로 한 일", "Done since last time"), body: t(["[끝낸 일과 결과]", "[끝낸 일과 결과]", "[달라진 계획과 까닭]"], ["[What was finished, and the result]", "[What was finished, and the result]", "[What changed in the plan, and why]"]) },
      { layout: "only", title: t("일정", "Timeline"), shapes: [["rect", [0.8, 3.7, 11.7, 0.06], "accent2"], ...t(["조사", "설계", "만들기", "시험", "공개"], ["Research", "Design", "Build", "Test", "Launch"]).flatMap((name, at) => [
        ["ellipse", [1.4 + at * 2.5, 3.58, 0.3, 0.3], at < 3 ? "accent" : "accent2"], ["text", [0.6 + at * 2.5, 2.8, 1.9, 0.6], null, name, { size: 18, bold: true, align: "ctr", colour: "dark" }], ["text", [0.6 + at * 2.5, 4.1, 1.9, 0.6], null, t("[월]", "[Month]"), { size: 14, align: "ctr", colour: "7A7A7A" }]])] },
      { layout: "content", title: t("다음에 할 일과 필요한 결정", "Next, and decisions needed"), body: t(["[할 일] — [이름], [날짜]", "[할 일] — [이름], [날짜]", "**정해 주세요:** [결정할 것]"], ["[Task] — [Name], [date]", "[Task] — [Name], [date]", "**Please decide:** [what]"]) },
    ],
  },
  {
    id: "case-study", category: "work", look: { ...looks.green, cover: "side" }, name: ["사례 소개", "Case study"],
    slides: (t) => [
      { layout: "title", title: t("[고객]은 어떻게 했을까요", "How [customer] did it"), body: t("사례 소개", "Case study") },
      { layout: "only", title: t("처음의 어려움", "The start"), shapes: [picture([7.4, 1.7, 5.1, 4.9], t("고객 사진", "A picture of the customer")), ["text", [0.8, 1.7, 6.2, 4.9], null, t(["고객이 누구인지 한 문장", "무엇이 어려웠는지", "그 전에 해 본 것"], ["Who they are, in a sentence", "What was hard", "What they had tried"]), { size: 20, bullets: true }]] },
      { layout: "section", title: t("무엇을 바꿨나요", "What changed"), body: t("함께 한 일을 세 단계로", "The work, in three steps") },
      { layout: "only", title: t("세 단계", "Three steps"), shapes: [0, 1, 2].flatMap((at) => [["ellipse", [0.8 + at * 4, 1.9, 0.9, 0.9], "accent", String(at + 1), { size: 24, bold: true, colour: "white", align: "ctr" }], ["text", [0.8 + at * 4, 3.1, 3.6, 0.6], null, t("[단계 이름]", "[Step]"), { size: 20, bold: true, colour: "dark" }], ["text", [0.8 + at * 4, 3.8, 3.5, 2.4], null, t("무엇을 했고 얼마나 걸렸는지", "What was done, and how long it took"), { size: 16 }]]) },
      { layout: "only", title: t("결과", "Results"), shapes: [...figure([0.8, 1.9, 5.5], "-40%", t("걸리는 시간", "time spent")), ...figure([0.8, 4.2, 5.5], "2×", t("한 주에 처리하는 건수", "cases handled a week")), ["roundRect", [6.8, 1.9, 5.7, 4.2], "light", t(["“고객의 한마디를 여기에 옮깁니다.”", "~[이름], [직함]~"], ["“A line from the customer goes here.”", "~[Name], [title]~"]), { size: 22, colour: "dark" }]] },
    ],
  },
  {
    id: "portfolio", category: "personal", look: { ...looks.slate, cover: "circles" }, name: ["포트폴리오", "Portfolio"],
    slides: (t) => [
      { layout: "title", title: t("[이름]", "[Your name]"), body: t("[하는 일] · [연도]", "[What you do] · [Year]") },
      { layout: "only", title: t("소개", "About"), shapes: [picture([0.8, 1.7, 3.6, 4.6], t("내 사진", "Your picture")), ["text", [4.9, 1.7, 7.6, 4.6], null, t(["어떤 일을 해 왔고 무엇을 좋아하는지 세 문장으로 씁니다.", "**잘하는 것** [기술], [기술], [기술]", "**연락** [메일] · [누리집]"], ["Three sentences on what you have done and what you like.", "**Good at** [skill], [skill], [skill]", "**Contact** [Mail] · [Site]"]), { size: 20 }]] },
      { layout: "only", title: t("[작업 이름]", "[Work]"), shapes: [picture([0.8, 1.7, 8, 4.9], t("작업 그림", "The work")), ["text", [9.2, 1.7, 3.3, 4.9], null, t(["**해** [연도]", "**맡은 일** [역할]", "**함께** [이름]", "무엇을 풀었고 무엇이 달라졌는지"], ["**Year** [year]", "**Role** [role]", "**With** [names]", "What it solved, and what changed"]), { size: 16 }]] },
      { layout: "only", title: t("더 많은 작업", "More work"), shapes: [0, 1, 2, 3, 4, 5].flatMap((at) => { const [x, y] = [0.8 + (at % 3) * 4, 1.6 + Math.floor(at / 3) * 2.7]; return [picture([x, y, 3.7, 2], t("그림", "Picture")), ["text", [x, y + 2.08, 3.7, 0.4], null, t("[작업 이름], [연도]", "[Work], [year]"), { size: 14 }]]; }) },
      { layout: "section", title: t("고맙습니다", "Thank you"), body: t("[메일] · [전화]", "[Mail] · [Phone]") },
    ],
  },
  {
    id: "photo-album", category: "personal", look: { ...looks.ochre, cover: "ground" }, name: ["사진 앨범", "Photo album"],
    slides: (t) => [
      { layout: "title", title: t("[여행지], [연도]", "[Place], [year]"), body: t("[함께한 사람들]", "[Who was there]") },
      { layout: "only", title: t("첫날", "Day one"), shapes: [picture([0.8, 1.6, 7.6, 5.1], t("큰 사진", "A large photo")), picture([8.7, 1.6, 3.8, 2.4], t("사진", "Photo")), picture([8.7, 4.3, 3.8, 2.4], t("사진", "Photo"))] },
      { layout: "only", title: t("[장소]", "[Place]"), shapes: [0, 1, 2].flatMap((at) => [picture([0.8 + at * 4, 1.6, 3.7, 4.2], t("사진", "Photo")), ["text", [0.8 + at * 4, 5.95, 3.7, 0.6], null, t("사진에 얽힌 한마디", "A word about it"), { size: 14 }]]) },
      { layout: "only", title: t("또 가고 싶은 곳", "Next time"), shapes: [picture([0.8, 1.6, 5.7, 5.1], t("사진", "Photo")), ["text", [7, 1.6, 5.5, 5.1], null, t(["좋았던 것 셋", "아쉬웠던 것 하나", "다음에는 [곳]"], ["Three things we loved", "One thing we missed", "Next: [place]"]), { size: 22, anchor: "ctr", bullets: true }]] },
    ],
  },
  {
    id: "lesson", category: "education", look: { ...looks.violet, cover: "circles" }, name: ["수업 자료", "Lesson"],
    slides: (t) => [
      { layout: "title", title: t("[단원 이름]", "[Unit]"), body: t("[과목] · [학년] · [선생님]", "[Subject] · [Year] · [Teacher]") },
      { layout: "content", title: t("오늘 배울 것", "Today"), body: t(["[할 수 있게 되는 것]", "[할 수 있게 되는 것]", "마지막에 확인 문제 하나"], ["[What you will be able to do]", "[What you will be able to do]", "One question at the end"]) },
      { layout: "section", title: t("생각해 보기", "Think"), body: t("답이 하나가 아닌 질문을 던집니다", "Ask a question with more than one answer") },
      { layout: "only", title: t("[핵심 개념]", "[The idea]"), shapes: [["roundRect", [0.8, 1.7, 11.7, 1.5], "light", t("한 문장 정의", "The idea in one sentence"), { size: 24, bold: true, colour: "dark", align: "ctr" }], ...card([0.8, 3.5, 5.7, 3.1], t("맞는 보기", "An example"), t(["보기와 그 까닭"], ["The example, and why"])), ...card([6.8, 3.5, 5.7, 3.1], t("아닌 보기", "Not an example"), t(["헷갈리기 쉬운 것과 그 까닭"], ["A common mistake, and why"]), "accent2")] },
      { layout: "content", title: t("함께 해 보기", "Try it together"), body: t(["둘씩 짝을 지어 5분", "활동지 1번과 2번", "서로 설명하고 답 맞추기"], ["In pairs, five minutes", "Questions 1 and 2", "Explain your answer to each other"]) },
      { layout: "content", title: t("확인 문제", "Check"), body: t(["[문제]", "다음 시간까지: [읽을 것]"], ["[Question]", "For next time: [reading]"]) },
    ],
  },
  {
    id: "book-report", category: "education", look: { ...looks.clay, cover: "side" }, name: ["독서 기록", "Book report"],
    slides: (t) => [
      { layout: "title", title: t("[책 이름]", "[Book]"), body: t("[지은이] · 읽은 사람 [이름]", "[Author] · read by [Name]") },
      { layout: "only", title: t("어떤 책인가요", "About the book"), shapes: [picture([0.8, 1.7, 3.4, 4.8], t("표지", "Cover")), ["text", [4.7, 1.7, 7.8, 4.8], null, t(["어떤 이야기인지 세 문장", "때와 곳", "나오는 사람들"], ["The story in three sentences", "When and where", "Who is in it"]), { size: 22, bullets: true }]] },
      { layout: "section", title: t("마음에 남은 문장", "A line to keep"), body: t("“여기에 짧게 옮기고 쪽수를 적습니다.” ([쪽])", "“Copy a short line here, with its page.” (p. [n])") },
      { layout: "content", title: t("내 생각", "What I think"), body: t(["가장 좋았던 장면과 그 까닭", "궁금하거나 다르게 생각한 것", "누구에게 권하고 싶은지"], ["The scene I liked best, and why", "What I would ask the author", "Who should read it"]) },
    ],
  },
];
