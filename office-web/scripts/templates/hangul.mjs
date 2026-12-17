// The Hangul templates: the papers Korean offices and schools write, in
// Korean and, for those who work with them in English, in English.
import { head } from "./hwpx.mjs";
import { looks } from "./looks.mjs";

const centred = (text) => ({ text, align: "CENTER" });
const right = (text) => ({ text, align: "RIGHT" });

export const hangul = [
  {
    id: "official-letter", category: "letters", look: looks.slate, name: ["공문", "Official letter"],
    blocks: (t) => [
      ["title", t("[기관 이름]", "[Organization]")], ["p", t("수신  [받는 기관] ([받는 부서])", "To: [organization] ([department])")], ["p", t("(경유)", "Via:")], ["p", t("**제목  [무엇에 관한 공문인지]**", "**Subject: [what the letter is about]**")],
      ["table", [1], [{ height: 100, cells: [{ text: "", sides: "T", size: 1 }] }]],
      ["items", t(["1. 귀 기관의 무궁한 발전을 기원합니다.", "2. [관련 근거: 문서 번호, 날짜]와 관련하여 다음과 같이 알려 드리니 협조하여 주시기 바랍니다."], ["1. We refer to [document number, date].", "2. Please note the following, and give us your cooperation."])],
      ["center", t("- 다  음 -", "- Details -")], ["gap"],
      ["items", t(["  - 일시: [날짜] [시각]", "  - 장소: [곳]", "  - 대상: [누구]", "  - 내용: [무엇]"], ["  - Date: [date], [time]", "  - Place: [place]", "  - For: [whom]", "  - About: [what]"])], ["gap"],
      ["p", t("붙임  1. [붙임 이름] 1부.  끝.", "Enclosed: 1. [document], one copy.")], ["gap"], ["gap"],
      ["center", t("[기관장 직함]  [이름]  (직인)", "[Title]  [Name]  (seal)"), 14], ["gap"],
      ["table", [16, 34, 16, 34], [[head(t("담당", "Officer")), t("[이름]", "[Name]"), head(t("결재", "Approved")), t("[이름]", "[Name]")], [head(t("시행", "Issued")), t("[부서]-[번호] ([날짜])", "[Dept]-[number] ([date])"), head(t("연락처", "Contact")), t("[전화] / [메일]", "[phone] / [mail]")]]],
    ],
  },
  {
    id: "draft", category: "work", look: looks.blue, name: ["기안서", "Request for approval"],
    blocks: (t) => [
      ["table", [40, 12, 16, 16, 16], [[{ text: t("기 안 서", "Request for approval"), down: 2, align: "CENTER", bold: true, size: 18 }, { ...head(t("결\n재", "Sign")), down: 2 }, head(t("담당", "Officer")), head(t("팀장", "Lead")), head(t("대표", "Head"))], { height: 4200, cells: [false, false, "", "", ""] }]], ["gap"],
      ["fields", t([["문서 번호", "[번호]"], ["기안일", "[날짜]"], ["부서", "[부서]"], ["기안자", "[이름]"], ["시행일", "[날짜]"], ["보존 기한", "[햇수]년"]], [["Number", "[number]"], ["Date", "[date]"], ["Team", "[team]"], ["Written by", "[name]"], ["Effective", "[date]"], ["Kept for", "[n] years"]]), 2],
      ["fields", t([["제목", "**[무엇을 하려는지]**"]], [["Subject", "**[what is asked]**"]])],
      ["h1", t("1. 목적", "1. Purpose")], ["p", t("왜 필요한지, 하지 않으면 어떤 일이 생기는지 씁니다.", "Why it is needed, and what happens without it.")],
      ["h1", t("2. 내용", "2. What is proposed")], ["items", t(["가. [하려는 일]", "나. [방법과 일정]", "다. [맡을 사람]"], ["a. [The work]", "b. [How and when]", "c. [Who]"])],
      ["h1", t("3. 드는 비용", "3. Cost")],
      ["table", [34, 16, 22, 28], [[head(t("항목", "Item")), head(t("수량", "Qty")), head(t("단가", "Unit price")), head(t("금액", "Amount"))], ["", "", "", ""], ["", "", "", ""], [{ ...head(t("합계", "Total")), span: 3 }, false, false, right("")]]],
      ["h1", t("4. 기대 효과", "4. What it brings")], ["p", t("[숫자로 말할 수 있는 효과부터]", "[First what can be put in figures]")], ["p", t("붙임  [자료 이름] 1부.  끝.", "Enclosed: [document], one copy.")],
    ],
  },
  {
    id: "report", category: "work", look: looks.blue, name: ["보고서", "Report"],
    blocks: (t) => [
      ["bar", t("[보고서 제목]", "[Report title]")], ["right", t("[날짜] · [부서] [이름]", "[Date] · [Team], [Name]")], ["gap"],
      ["table", [1], [{ height: 4200, cells: [{ text: t("◇ 보고의 핵심을 두 줄로 씁니다.\n◇ 무엇을 결정해 주면 되는지 먼저 밝힙니다.", "◇ The heart of the report in two lines.\n◇ Say first what needs deciding."), sides: "TB" }] }]],
      ["h1", t("Ⅰ. 추진 배경", "I. Background")], ["items", t(["□ [배경 한 문장]", "  - [근거가 되는 숫자나 일]", "  - [근거가 되는 숫자나 일]"], ["□ [The background in a sentence]", "  - [A figure or event behind it]", "  - [A figure or event behind it]"])],
      ["h1", t("Ⅱ. 현황과 문제", "II. Where things stand")], ["items", t(["□ [현황]", "□ [문제와 원인]"], ["□ [Today]", "□ [The problem and its cause]"])],
      ["table", [28, 24, 24, 24], [[head(t("구분", "Item")), head(t("지난해", "Last year")), head(t("올해", "This year")), head(t("증감", "Change"))], [centred(t("[항목]", "[item]")), centred(""), centred(""), centred("")], [centred(t("[항목]", "[item]")), centred(""), centred(""), centred("")]]],
      ["h1", t("Ⅲ. 추진 계획", "III. Plan")], ["items", t(["□ [할 일 하나] (~[월])", "  - [방법]", "□ [할 일 둘] (~[월])"], ["□ [First] (by [month])", "  - [How]", "□ [Second] (by [month])"])],
      ["h1", t("Ⅳ. 건의 사항", "IV. Requests")], ["items", t(["□ [결정하거나 도와주셔야 할 것]"], ["□ [What to decide or help with]"])],
    ],
  },
  {
    id: "minutes", category: "work", look: looks.green, name: ["회의록", "Minutes"],
    blocks: (t) => [
      ["title", t("회  의  록", "Minutes")],
      ["fields", t([["회의명", "[회의 이름]"], ["일시", "[날짜] [시각]"], ["장소", "[곳]"], ["작성자", "[이름]"]], [["Meeting", "[name]"], ["Date", "[date], [time]"], ["Place", "[place]"], ["Written by", "[name]"]]), 2],
      ["fields", t([["참석자", "[이름], [이름], [이름]"], ["안건", "1. [안건]\n2. [안건]"]], [["Present", "[name], [name], [name]"], ["Agenda", "1. [item]\n2. [item]"]])], ["gap"],
      ["table", [20, 80], [{ height: 14000, cells: [head(t("회의 내용", "Discussion")), t("1. [안건]\n  - [나온 말]\n\n2. [안건]\n  - [나온 말]", "1. [item]\n  - [what was said]\n\n2. [item]\n  - [what was said]")] }, { height: 6000, cells: [head(t("결정 사항", "Decisions")), t("- [정한 것]", "- [decided]")] }]], ["gap"],
      ["table", [46, 18, 18, 18], [[head(t("할 일", "Task")), head(t("담당", "Owner")), head(t("기한", "Due")), head(t("비고", "Notes"))], ["", "", "", ""], ["", "", "", ""], ["", "", "", ""]]],
    ],
  },
  {
    id: "estimate", category: "work", look: looks.teal, name: ["견적서", "Quotation"],
    blocks: (t) => [
      ["title", t("견  적  서", "Quotation")],
      ["table", [14, 30, 14, 42], [[head(t("견적일", "Date")), t("[날짜]", "[date]"), { ...head(t("공급자", "From")), down: 3 }, t("상호  [회사 이름]", "[company]")], [head(t("받는 곳", "To")), t("[고객] 귀하", "[customer]"), false, t("등록번호  [번호]", "Registration [number]")], [head(t("유효 기간", "Valid for")), t("견적일부터 30일", "30 days"), false, t("연락처  [전화] / [메일]", "[phone] / [mail]")]]], ["gap"],
      ["table", [24, 76], [{ height: 2800, cells: [head(t("합계 금액", "Total")), { text: t("일금 [금액] 원정 (₩ [금액]) · 부가세 포함", "[amount], tax included"), bold: true, size: 12 }] }]], ["gap"],
      ["table", [8, 30, 14, 10, 18, 20], [[head(t("번호", "No.")), head(t("품목", "Item")), head(t("규격", "Size")), head(t("수량", "Qty")), head(t("단가", "Unit price")), head(t("금액", "Amount"))], ...Array.from({ length: 8 }, (_, at) => [centred(String(at + 1)), "", "", "", right(""), right("")]),
        [{ ...head(t("공급가액", "Subtotal")), span: 5 }, false, false, false, false, right("")], [{ ...head(t("부가세", "Tax")), span: 5 }, false, false, false, false, right("")], [{ ...head(t("합계", "Total")), span: 5 }, false, false, false, false, right("")]]], ["gap"],
      ["p", t("※ 납기: [날짜]   ※ 결제: [조건]   ※ 계좌: [은행] [번호] [예금주]", "Delivery: [date]   Payment: [terms]   Account: [bank, number, name]")],
    ],
  },
  {
    id: "resume", category: "resume", look: looks.slate, name: ["이력서", "Resume"],
    blocks: (t) => [
      ["title", t("이  력  서", "Resume")],
      ["table", [22, 16, 24, 14, 24], [[{ text: t("사진\n(3×4)", "Photo\n(3×4)"), down: 4, align: "CENTER" }, head(t("이름", "Name")), "", head(t("한자", "Chinese")), ""], [false, head(t("생년월일", "Born")), "", head(t("전화", "Phone")), ""], [false, head(t("메일", "Mail")), { text: "", span: 3 }, false, false], [false, head(t("주소", "Address")), { text: "", span: 3 }, false, false]], { height: 2600 }], ["gap"],
      ["table", [26, 34, 22, 18], [[{ ...head(t("학력", "Education")), span: 4 }, false, false, false], [head(t("기간", "Dates")), head(t("학교", "School")), head(t("전공", "Subject")), head(t("졸업", "Finished"))], ["", "", "", ""], ["", "", "", ""]]], ["gap"],
      ["table", [26, 34, 18, 22], [[{ ...head(t("경력", "Experience")), span: 4 }, false, false, false], [head(t("기간", "Dates")), head(t("회사", "Company")), head(t("직위", "Post")), head(t("맡은 일", "Work"))], ["", "", "", ""], ["", "", "", ""], ["", "", "", ""]]], ["gap"],
      ["table", [26, 44, 30], [[{ ...head(t("자격·어학", "Certificates and languages")), span: 3 }, false, false], [head(t("딴 날", "Date")), head(t("이름", "Name")), head(t("점수·급수", "Level"))], ["", "", ""], ["", "", ""]]], ["gap"],
      ["center", t("위 내용은 사실과 다름이 없습니다.", "The above is true and correct.")], ["gap"], ["center", t("[연도]년  [월]월  [일]일", "[Date]")], ["right", t("지원자  [이름]  (서명)", "[Name]  (signature)")],
    ],
  },
  {
    id: "lesson-plan", category: "education", look: looks.violet, name: ["교수·학습 과정안", "Lesson plan"],
    blocks: (t) => [
      ["bar", t("교수·학습 과정안", "Lesson plan")],
      ["fields", t([["일시", "[날짜] [교시]"], ["대상", "[학년] [반]"], ["단원", "[단원 이름]"], ["차시", "[몇]/[모두]"], ["장소", "[교실]"], ["지도 교사", "[이름]"]], [["Date", "[date, period]"], ["Class", "[year, class]"], ["Unit", "[unit]"], ["Lesson", "[n] of [m]"], ["Room", "[room]"], ["Teacher", "[name]"]]), 2],
      ["fields", t([["학습 목표", "[~할 수 있다.]"], ["준비물", "교사: [자료]   학생: [교과서, 활동지]"]], [["Aim", "[Students can …]"], ["Material", "Teacher: [material]   Students: [book, worksheet]"]])], ["gap"],
      ["table", [12, 34, 34, 8, 12], [[head(t("단계", "Part")), head(t("교사 활동", "Teacher")), head(t("학생 활동", "Students")), head(t("시간", "Min")), head(t("유의점", "Notes"))],
        { height: 5200, cells: [head(t("도입", "Open")), t("· 지난 시간 떠올리기\n· 학습 목표 알리기", "· Recall last time\n· Tell the aim"), t("· 묻고 답하기", "· Answer"), centred("5"), ""] },
        { height: 12000, cells: [head(t("전개", "Main")), t("· 개념 설명\n· 활동 안내\n· 둘러보며 돕기", "· Explain the idea\n· Set the task\n· Go round and help"), t("· 듣고 정리하기\n· 모둠 활동\n· 발표하기", "· Take notes\n· Work in groups\n· Present"), centred("35"), ""] },
        { height: 5200, cells: [head(t("정리", "Close")), t("· 배운 것 정리\n· 다음 차시 알리기", "· Sum up\n· Next lesson"), t("· 한 줄 쓰기", "· Write one line"), centred("10"), ""] }]],
    ],
  },
];
