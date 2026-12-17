// The Excel templates, in Korean and English: `t` gives the words of the language being made.
import { looks } from "./looks.mjs";
import { column, day, sheet } from "./xlsx.mjs";

const title = { size: 20, bold: true, colour: "accent" };
const muted = { colour: "767676" };
const head = { bold: true, colour: "FFFFFF", fill: "accent", align: "center", line: "all" };
const label = { bold: true, fill: "light", colour: "dark", line: "all" };
const cell = { line: "all" };
const middle = { line: "all", align: "center" };
const total = { bold: true, fill: "light", line: "all" };
const sum = (values) => values.reduce((all, one) => all + one, 0);
const money = (t) => t('#,##0"원"', '"$"#,##0.00');
const date = (t) => t("yyyy-mm-dd", "mmm d, yyyy");

/** A day as month/day. */
const slashed = (at) => { const on = new Date(Date.UTC(1899, 11, 30) + at * 86_400_000); return `${on.getUTCMonth() + 1}/${on.getUTCDate()}`; };

/** A table under its head: rows of cells from `ref`'s row on, as many more left empty, each column of its style. */
function listed(made, row, heads, rows, empty, styles) {
  made.row(`A${row}`, heads, head).tall(row, 24);
  for (let at = 0; at < rows.length + empty; at++) heads.forEach((_, col) => made.put(`${column(col)}${row + 1 + at}`, rows[at]?.[col] ?? null, styles[col] ?? cell));
  return row + rows.length + empty;
}

export const spreadsheets = [
  {
    id: "invoice", category: "work", look: looks.blue, name: ["청구서", "Invoice"],
    sheets: (t) => {
      const won = { line: "all", format: money(t) };
      const made = sheet(t("청구서", "Invoice"), [34, 10, 16, 18], {});
      made.put("A1", t("청구서", "Invoice"), { ...title, size: 26 }).tall(1, 40).put("D1", t("번호 2026-001", "No. 2026-001"), { ...muted, align: "right" });
      made.row("A3", [t("보내는 곳", "From"), null, t("받는 곳", "Bill to")], { bold: true, colour: "accent" });
      made.row("A4", [t("[회사 이름]", "[Your company]"), null, t("[고객 이름]", "[Customer]")]).row("A5", [t("[주소]", "[Address]"), null, t("[주소]", "[Address]")]).row("A6", [t("[전화] · [메일]", "[Phone] · [Mail]"), null, t("[메일]", "[Mail]")]);
      made.row("A8", [t("발행한 날", "Issued"), null, t("낼 날", "Due")], { bold: true, colour: "accent" }).put("A9", day("2026-01-05"), { align: "left", format: date(t) }).formula("C9", "A9+30", day("2026-01-05") + 30, { align: "left", format: date(t) });
      const items = t([["디자인 작업", 12, 60000], ["인쇄", 200, 450], ["배송", 1, 35000]], [["Design work", 12, 65], ["Printing", 200, 0.4], ["Delivery", 1, 35]]);
      made.row("A11", [t("내용", "Description"), t("수량", "Qty"), t("단가", "Unit price"), t("금액", "Amount")], head).tall(11, 24);
      for (let at = 0; at < 8; at++) {
        const row = 12 + at;
        const [what = null, count = null, price = null] = items[at] ?? [];
        made.row(`A${row}`, [what, count, price], [cell, middle, won]).formula(`D${row}`, `IF(B${row}="","",B${row}*C${row})`, count === null ? "" : count * price, won);
      }
      const net = sum(items.map(([, count, price]) => count * price));
      made.put("C21", t("공급가액", "Subtotal"), label).formula("D21", "SUM(D12:D19)", net, won).put("C22", t("부가세 10%", "Tax 10%"), label).formula("D22", "D21*0.1", net * 0.1, won);
      made.put("C23", t("합계", "Total"), { ...head, align: "left" }).formula("D23", "D21+D22", net * 1.1, { ...won, ...total }).tall(23, 26);
      made.put("A25", t("입금 계좌: [은행] [계좌번호] [예금주]", "Pay to: [bank], [account], [name]")).put("A26", t("고맙습니다.", "Thank you for your business."), muted);
      return [made];
    },
  },
  {
    id: "purchase-order", category: "work", look: looks.slate, name: ["구매 주문서", "Purchase order"],
    sheets: (t) => {
      const won = { line: "all", format: money(t) };
      const made = sheet(t("주문서", "Order"), [16, 32, 10, 16, 18], {});
      made.put("A1", t("구매 주문서", "Purchase order"), { ...title, size: 24 }).tall(1, 38);
      const fields = t([["주문 번호", "PO-2026-014", "주문한 날", day("2026-02-02")], ["파는 곳", "[업체 이름]", "받을 날", day("2026-02-16")], ["담당", "[이름]", "받을 곳", "[주소]"]], [["Order no.", "PO-2026-014", "Ordered", day("2026-02-02")], ["Supplier", "[Supplier]", "Deliver by", day("2026-02-16")], ["Contact", "[Name]", "Deliver to", "[Address]"]]);
      fields.forEach(([a, b, c, d], at) => made.put(`A${3 + at}`, a, label).put(`B${3 + at}`, b, cell).merge(`C${3 + at}:D${3 + at}`, c, label).put(`E${3 + at}`, d, { ...cell, align: "left", ...(typeof d === "number" ? { format: date(t) } : {}) }));
      const items = t([["A-102", "복사 용지 A4", 20, 4500], ["B-311", "사무용 의자", 4, 128000], ["C-077", "책상 등", 4, 32000]], [["A-102", "Copy paper, A4", 20, 4.5], ["B-311", "Office chair", 4, 120], ["C-077", "Desk lamp", 4, 32]]);
      made.row("A7", [t("품번", "Item no."), t("품목", "Item"), t("수량", "Qty"), t("단가", "Unit price"), t("금액", "Amount")], head).tall(7, 24);
      for (let at = 0; at < 10; at++) {
        const row = 8 + at;
        const [code = null, what = null, count = null, price = null] = items[at] ?? [];
        made.row(`A${row}`, [code, what, count, price], [middle, cell, middle, won]).formula(`E${row}`, `IF(C${row}="","",C${row}*D${row})`, count === null ? "" : count * price, won);
      }
      made.merge("A18:D18", t("합계", "Total"), { ...total, align: "right" }).formula("E18", "SUM(E8:E17)", sum(items.map(([, , count, price]) => count * price)), { ...won, ...total }).tall(18, 26);
      made.merge("A20:E22", t("덧붙임: 깨지기 쉬운 물건은 따로 포장해 주세요.", "Notes: please pack fragile items separately."), { ...cell, wrap: true, top: true });
      made.row("A24", [t("주문한 사람", "Ordered by"), t("[이름·서명]", "[Name, signature]"), null, t("승인", "Approved"), t("[이름·서명]", "[Name, signature]")], [label, cell, {}, label, cell]).tall(24, 34);
      return [made];
    },
  },
  {
    id: "timesheet", category: "work", look: looks.teal, name: ["근무 시간표", "Timesheet"],
    sheets: (t) => {
      const clock = { ...middle, format: "h:mm" };
      const made = sheet(t("근무 시간", "Hours"), [14, 10, 12, 12, 14, 12, 30], { freeze: "A7" });
      made.put("A1", t("근무 시간표", "Timesheet"), title).tall(1, 34).row("A3", [t("이름", "Name"), t("[이름]", "[Name]"), null, t("주 시작", "Week of"), day("2026-03-02")], [label, cell, cell, label, { ...cell, align: "left", format: date(t) }]);
      made.put("A4", t("한 주 목표", "Weekly hours"), label).put("B4", 40, middle);
      made.row("A6", [t("날짜", "Date"), t("요일", "Day"), t("시작", "Start"), t("끝", "End"), t("쉰 시간(분)", "Break (min)"), t("시간", "Hours"), t("한 일", "Work")], head).tall(6, 24);
      const days = t(["월", "화", "수", "목", "금", "토", "일"], ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]);
      const times = [[9, 18, 60], [9, 18, 60], [9.5, 18.5, 60], [9, 17, 30], [9, 18, 60]];
      const hours = [];
      days.forEach((name, at) => {
        const row = 7 + at;
        const [start, end, rest] = times[at] ?? [];
        const worked = start === undefined ? "" : end - start - rest / 60;
        if (worked !== "") hours.push(worked);
        made.formula(`A${row}`, at ? `A${row - 1}+1` : "E3", day("2026-03-02") + at, { ...middle, format: t('m"월" d"일"', "mmm d") }).put(`B${row}`, name, middle);
        made.row(`C${row}`, [start === undefined ? null : start / 24, end === undefined ? null : end / 24, rest ?? null], [clock, clock, middle]);
        made.formula(`F${row}`, `IF(OR(C${row}="",D${row}=""),"",ROUND((D${row}-C${row})*24-E${row}/60,2))`, worked, { ...middle, format: "0.00" }).put(`G${row}`, null, cell);
      });
      made.merge("A14:E14", t("합계", "Total"), { ...total, align: "right" }).formula("F14", "SUM(F7:F13)", sum(hours), { ...total, align: "center", format: "0.00" }).put("G14", null, total);
      made.merge("A15:E15", t("목표와의 차이", "Against the week's hours"), { ...label, align: "right" }).formula("F15", "F14-B4", sum(hours) - 40, { ...middle, format: "+0.00;-0.00;0.00" }).put("G15", null, cell);
      return [made];
    },
  },
  {
    id: "expenses", category: "work", look: looks.green, name: ["경비 보고서", "Expense report"],
    sheets: (t) => {
      const won = { line: "all", format: money(t) };
      const kinds = t(["교통", "숙박", "식사", "회의", "기타"], ["Travel", "Lodging", "Meals", "Meetings", "Other"]);
      const rows = t([["2026-04-06", "서울 – 부산 기차", 0, 59800, "있음"], ["2026-04-06", "숙소 1박", 1, 98000, "있음"], ["2026-04-07", "거래처 점심", 2, 46000, "있음"], ["2026-04-07", "택시", 0, 14200, "없음"]],
        [["2026-04-06", "Train to the client", 0, 84, "Yes"], ["2026-04-06", "Hotel, one night", 1, 132, "Yes"], ["2026-04-07", "Lunch with the client", 2, 46.5, "Yes"], ["2026-04-07", "Taxi", 0, 18.2, "No"]]);
      const last = 30;
      const made = sheet(t("경비", "Expenses"), [14, 32, 12, 16, 10, 3, 14, 16], { freeze: "A7", choices: [{ range: `C7:C${last}`, of: kinds }, { range: `E7:E${last}`, of: t(["있음", "없음"], ["Yes", "No"]) }] });
      made.put("A1", t("경비 보고서", "Expense report"), title).tall(1, 34).row("A3", [t("이름", "Name"), t("[이름]", "[Name]"), t("부서", "Team"), t("[부서]", "[Team]")], [label, cell, label, cell]).row("A4", [t("까닭", "Purpose"), t("[출장 이름]", "[Trip]"), t("기간", "Dates"), t("[날짜]", "[dates]")], [label, cell, label, cell]);
      made.row("A6", [t("날짜", "Date"), t("쓴 곳", "Description"), t("종류", "Kind"), t("금액", "Amount"), t("영수증", "Receipt")], head).row("G6", [t("종류", "Kind"), t("합계", "Total")], head).tall(6, 24);
      for (let row = 7; row <= last; row++) {
        const [when, what = null, kind, amount = null, receipt = null] = rows[row - 7] ?? [];
        made.row(`A${row}`, [when ? day(when) : null, what, kind === undefined ? null : kinds[kind], amount, receipt], [{ ...middle, format: date(t) }, cell, middle, won, middle]);
      }
      kinds.forEach((kind, at) => made.put(`G${7 + at}`, kind, cell).formula(`H${7 + at}`, `SUMIF($C$7:$C$${last},G${7 + at},$D$7:$D$${last})`, sum(rows.filter((row) => row[2] === at).map((row) => row[3])), won));
      made.put("G12", t("모두", "All"), total).formula("H12", "SUM(H7:H11)", sum(rows.map((row) => row[3])), { ...won, ...total });
      return [made];
    },
  },
  {
    id: "gantt", category: "work", look: looks.violet, name: ["간트 차트", "Gantt chart"],
    sheets: (t) => {
      const tasks = t([["계획 세우기", "[이름]", 0, 5, 1], ["디자인 초안", "[이름]", 3, 8, 0.6], ["개발", "[이름]", 9, 14, 0.2], ["시험과 고치기", "[이름]", 20, 7, 0], ["공개 준비", "[이름]", 25, 5, 0]], [["Planning", "[Name]", 0, 5, 1], ["First designs", "[Name]", 3, 8, 0.6], ["Build", "[Name]", 9, 14, 0.2], ["Test and fix", "[Name]", 20, 7, 0], ["Get ready to launch", "[Name]", 25, 5, 0]]);
      const from = 6;
      const span = 35;
      const first = day("2026-05-04");
      const lastCol = column(from + span - 1);
      const made = sheet(t("일정", "Schedule"), [26, 12, 12, 8, 12, 8, ...Array(span).fill(2.8)], { landscape: true, freeze: "G6", rules: [
        { range: `G6:${lastCol}17`, formula: "AND($A6<>\"\",G$5>=$C6,G$5<$C6+ROUND($D6*$F6,0))", fill: "accent" },
        { range: `G6:${lastCol}17`, formula: "AND($A6<>\"\",G$5>=$C6,G$5<=$E6)", fill: "accent2" },
        { range: `G5:${lastCol}17`, formula: "WEEKDAY(G$5,2)>5", fill: "F1F1F1" }] });
      made.put("A1", t("[프로젝트] 일정", "[Project] schedule"), title).tall(1, 34).row("A3", [t("시작하는 날", "Start date"), first], [label, { ...middle, format: date(t) }]);
      made.row("A5", [t("할 일", "Task"), t("맡은 사람", "Owner"), t("시작", "Start"), t("날수", "Days"), t("끝", "End"), t("진행", "Done")], head).tall(5, 30);
      for (let at = 0; at < span; at++) {
        const col = column(from + at);
        made.formula(`${col}5`, at ? `${column(from + at - 1)}5+1` : "$B$3", first + at, { ...head, size: 8, format: "d" });
        if (at % 7 === 0) made.formula(`${col}4`, `MONTH(${col}5)&"/"&DAY(${col}5)`, slashed(first + at), { size: 9, colour: "767676" });
      }
      for (let at = 0; at < 12; at++) {
        const row = 6 + at;
        const [what = null, who = null, starts, days = null, done = null] = tasks[at] ?? [];
        made.row(`A${row}`, [what, who], [cell, middle]).tall(row, 22);
        if (starts === undefined) made.put(`C${row}`, null, { ...middle, format: t("m/d", "mmm d") });
        else made.formula(`C${row}`, `$B$3+${starts}`, first + starts, { ...middle, format: t("m/d", "mmm d") });
        made.put(`D${row}`, days, middle).formula(`E${row}`, `IF(C${row}="","",C${row}+D${row}-1)`, starts === undefined ? "" : first + starts + days - 1, { ...middle, format: t("m/d", "mmm d") }).put(`F${row}`, done, { ...middle, format: "0%" });
        for (let n = 0; n < span; n++) made.put(`${column(from + n)}${row}`, null, cell);
      }
      return [made];
    },
  },
  {
    id: "todo", category: "personal", look: looks.clay, name: ["할 일 목록", "To-do list"],
    sheets: (t) => {
      const states = t(["할 일", "하는 중", "끝남"], ["To do", "Doing", "Done"]);
      const ranks = t(["높음", "보통", "낮음"], ["High", "Medium", "Low"]);
      const rows = t([["치과 예약하기", 0, "2026-06-03", 2], ["여권 갱신 서류 챙기기", 0, "2026-06-10", 1], ["책장 정리", 2, null, 0], ["엄마 생신 선물 고르기", 1, "2026-06-20", 0]], [["Book the dentist", 0, "2026-06-03", 2], ["Papers for the passport", 0, "2026-06-10", 1], ["Sort the bookshelf", 2, null, 0], ["Choose a present for Mum", 1, "2026-06-20", 0]]);
      const last = 40;
      const made = sheet(t("할 일", "To do"), [42, 12, 16, 12, 34], { freeze: "A6", choices: [{ range: `B6:B${last}`, of: ranks }, { range: `D6:D${last}`, of: states }],
        rules: [{ range: `A6:E${last}`, formula: `$D6="${states[2]}"`, colour: "9A9A9A", strike: true }, { range: `B6:B${last}`, formula: `$B6="${ranks[0]}"`, colour: "accent", fill: "light" }] });
      made.put("A1", t("할 일 목록", "To-do list"), title).tall(1, 34);
      made.put("A3", t("끝낸 일", "Finished"), { bold: true }).formula("B3", `COUNTIF(D6:D${last},"${states[2]}")&" / "&COUNTA(A6:A${last})`, `1 / ${rows.length}`, { bold: true, colour: "accent", align: "center" });
      listed(made, 5, [t("할 일", "Task"), t("중요도", "Priority"), t("언제까지", "Due"), t("상태", "State"), t("메모", "Notes")], rows.map(([what, rank, when, state]) => [what, ranks[rank], when && day(when), states[state], null]), last - 5 - rows.length, [cell, middle, { ...middle, format: date(t) }, middle, cell]);
      return [made];
    },
  },
  {
    id: "budget", category: "personal", look: looks.green, name: ["한 달 예산", "Monthly budget"],
    sheets: (t) => {
      const won = { line: "all", format: money(t) };
      const lists = t([["들어오는 돈", [["월급", 3200000, 3200000], ["부수입", 200000, 150000]]], ["나가는 돈", [["집세·관리비", 750000, 750000], ["식비", 500000, 463000], ["교통", 120000, 131000], ["통신", 70000, 68000], ["여가", 200000, 185000], ["저축", 800000, 800000]]]],
        [["Money in", [["Salary", 3400, 3400], ["Other", 200, 150]]], ["Money out", [["Rent", 1200, 1200], ["Food", 450, 431.2], ["Transport", 120, 134.5], ["Phone", 40, 38.9], ["Fun", 180, 152], ["Savings", 600, 600]]]]);
      const made = sheet(t("예산", "Budget"), [26, 18, 18, 18], {});
      made.put("A1", t("[월] 예산", "Budget for [month]"), title).tall(1, 34);
      made.row("A3", [t("남는 돈", "Left over"), t("계획", "Planned"), t("실제", "Actual"), t("차이", "Difference")], head);
      let row = 6;
      const ends = lists.map(([name, items], which) => {
        made.row(`A${row}`, [name, t("계획", "Planned"), t("실제", "Actual"), t("차이", "Difference")], head).tall(row, 24);
        const starts = row + 1;
        for (let at = 0; at < items.length + 3; at++) {
          const on = starts + at;
          const [what = null, planned = null, spent = null] = items[at] ?? [];
          made.row(`A${on}`, [what, planned, spent], [cell, won, won]).formula(`D${on}`, `IF(A${on}="","",${which ? `B${on}-C${on}` : `C${on}-B${on}`})`, what === null ? "" : which ? planned - spent : spent - planned, won);
        }
        const end = starts + items.length + 3;
        const sums = [1, 2].map((n) => sum(items.map((item) => item[n])));
        made.put(`A${end}`, t("합계", "Total"), total);
        ["B", "C"].forEach((col, n) => made.formula(`${col}${end}`, `SUM(${col}${starts}:${col}${end - 1})`, sums[n], { ...won, ...total }));
        made.formula(`D${end}`, `SUM(D${starts}:D${end - 1})`, which ? sums[0] - sums[1] : sums[1] - sums[0], { ...won, ...total });
        row = end + 2;
        return { end, sums };
      });
      const left = [0, 1].map((n) => ends[0].sums[n] - ends[1].sums[n]);
      made.put("A4", t("들어온 돈 − 나간 돈", "In − out"), cell);
      ["B", "C"].forEach((col, n) => made.formula(`${col}4`, `${col}${ends[0].end}-${col}${ends[1].end}`, left[n], { ...won, bold: true, size: 13 }));
      made.formula("D4", "C4-B4", left[1] - left[0], won).tall(4, 28);
      return [made];
    },
  },
  {
    id: "week", category: "personal", look: looks.blue, name: ["주간 일정", "Weekly schedule"],
    sheets: (t) => {
      const made = sheet(t("이번 주", "This week"), [10, ...Array(7).fill(17)], { landscape: true, freeze: "B5" });
      made.put("A1", t("주간 일정", "Weekly schedule"), title).tall(1, 34).row("A2", [t("월요일", "Monday"), day("2026-07-06")], [label, { ...middle, format: date(t) }]);
      made.put("A4", t("시각", "Time"), head).tall(4, 30);
      const days = t(["월", "화", "수", "목", "금", "토", "일"], ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]);
      days.forEach((name, at) => {
        const on = day("2026-07-06") + at;
        made.formula(`${column(at + 1)}4`, `"${name} "&MONTH($B$2+${at})&"/"&DAY($B$2+${at})`, `${name} ${slashed(on)}`, head);
      });
      const held = t({ B7: "팀 회의", D12: "치과", F16: "저녁 약속", C6: "운동", E6: "운동" }, { B7: "Team meeting", D12: "Dentist", F16: "Dinner out", C6: "Gym", E6: "Gym" });
      for (let at = 0; at < 15; at++) {
        const row = 5 + at;
        made.put(`A${row}`, (7 + at) / 24, { ...label, align: "center", format: "h:mm" }).tall(row, 26);
        for (let col = 1; col <= 7; col++) {
          const ref = `${column(col)}${row}`;
          made.put(ref, held[ref] ?? null, held[ref] ? { ...cell, fill: "light", colour: "dark", bold: true, wrap: true } : { ...cell, wrap: true });
        }
      }
      return [made];
    },
  },
  {
    id: "travel", category: "personal", look: looks.ochre, name: ["여행 계획", "Trip planner"],
    sheets: (t) => {
      const won = { line: "all", format: money(t) };
      const plan = t([["2026-08-14", "10:00", "공항 도착, 짐 맡기기", "[주소]", 30000], ["2026-08-14", "14:00", "구시가지 걷기", "", 0], ["2026-08-15", "09:30", "박물관", "예약 번호 [번호]", 24000], ["2026-08-15", "18:00", "저녁", "[식당]", 60000]], [["2026-08-14", "10:00", "Arrive, leave the bags", "[Address]", 25], ["2026-08-14", "14:00", "Walk the old town", "", 0], ["2026-08-15", "09:30", "Museum", "Booking [number]", 18], ["2026-08-15", "18:00", "Dinner", "[Restaurant]", 55]]);
      const made = sheet(t("일정", "Plan"), [14, 10, 34, 30, 16], { freeze: "A4" });
      made.put("A1", t("[여행지] 여행", "Trip to [place]"), title).tall(1, 34);
      listed(made, 3, [t("날짜", "Date"), t("시각", "Time"), t("할 것", "What"), t("곳·예약", "Place, booking"), t("비용", "Cost")], plan.map(([when, at, ...more]) => [day(when), at, ...more]), 16, [{ ...middle, format: date(t) }, middle, cell, cell, won]);
      made.merge("A24:D24", t("합계", "Total"), { ...total, align: "right" }).formula("E24", "SUM(E4:E23)", sum(plan.map((row) => row[4])), { ...won, ...total });
      const things = t(["여권과 표", "충전기", "약", "우산", "갈아입을 옷", "세면도구", "카드와 현금", "보험 서류"], ["Passport and tickets", "Chargers", "Medicine", "Umbrella", "Clothes", "Wash bag", "Cards and cash", "Insurance papers"]);
      const packing = sheet(t("짐", "Packing"), [34, 12], { choices: [{ range: "B4:B30", of: ["✓"] }], rules: [{ range: "A4:B30", formula: '$B4="✓"', colour: "9A9A9A", strike: true }] });
      packing.put("A1", t("챙길 것", "Packing list"), title).tall(1, 34);
      listed(packing, 3, [t("물건", "Thing"), t("챙김", "Packed")], things.map((thing, at) => [thing, at < 2 ? "✓" : null]), 27 - things.length, [cell, middle]);
      return [made, packing];
    },
  },
  {
    id: "attendance", category: "education", look: looks.teal, name: ["출석부", "Attendance"],
    sheets: (t) => {
      const marks = t(["출", "지", "결"], ["P", "L", "A"]);
      const days = 20;
      const lastCol = column(days + 1);
      const made = sheet(t("출석", "Attendance"), [6, 18, ...Array(days).fill(5.5), 8, 8], { landscape: true, freeze: "C5", choices: [{ range: `C5:${lastCol}29`, of: marks }],
        rules: [{ range: `C5:${lastCol}29`, formula: `C5="${marks[2]}"`, fill: "F6D5CF", colour: "B5523B" }, { range: `C5:${lastCol}29`, formula: `C5="${marks[1]}"`, fill: "FAF0CF", colour: "96690B" }] });
      made.put("A1", t("[반] 출석부", "Attendance — [class]"), title).tall(1, 34).put("A2", t(`${marks[0]} 출석 · ${marks[1]} 지각 · ${marks[2]} 결석`, `${marks[0]} present · ${marks[1]} late · ${marks[2]} absent`), muted);
      made.row("A4", [t("번호", "No."), t("이름", "Name"), ...Array.from({ length: days }, (_, at) => at + 1), t("결석", "Absent"), t("지각", "Late")], head).tall(4, 24);
      const seen = [[0, 0, 0, 1, 0], [0, 0, 2, 0, 0], [0, 0, 0, 0, 0]];
      for (let at = 0; at < 25; at++) {
        const row = 5 + at;
        const given = seen[at] ?? [];
        made.row(`A${row}`, [at + 1, at < 3 ? t("[이름]", "[Name]") : null, ...Array.from({ length: days }, (_, n) => (given[n] === undefined ? null : marks[given[n]]))], [middle, cell, ...Array(days).fill(middle)]);
        [2, 1].forEach((mark, n) => made.formula(`${column(days + 2 + n)}${row}`, `IF(B${row}="","",COUNTIF(C${row}:${lastCol}${row},"${marks[mark]}"))`, at < 3 ? given.filter((one) => one === mark).length : "", { ...middle, bold: true }));
      }
      return [made];
    },
  },
  {
    id: "grades", category: "education", look: looks.violet, name: ["성적 기록부", "Grade book"],
    sheets: (t) => {
      const weights = [0.2, 0.2, 0.3, 0.3];
      const scores = [[88, 92, 79, 90], [75, 81, 88, 84], [95, 90, 93, 97]];
      const mean = (row) => Math.round(sum(row.map((score, at) => score * weights[at])) * 10) / 10;
      const made = sheet(t("성적", "Grades"), [6, 20, 12, 12, 12, 12, 14, 10], { freeze: "C6", rules: [{ range: "G6:G35", formula: "AND(G6<>\"\",G6<60)", fill: "F6D5CF", colour: "B5523B" }] });
      made.put("A1", t("[과목] 성적 기록부", "Grade book — [subject]"), title).tall(1, 34);
      made.row("A4", [t("비중", "Weight"), null, ...weights], [label, label, ...Array(4).fill({ ...middle, format: "0%" })]).formula("G4", "SUM(C4:F4)", 1, { ...middle, format: "0%" });
      made.row("A5", [t("번호", "No."), t("이름", "Name"), t("과제", "Homework"), t("쪽지 시험", "Quizzes"), t("중간", "Midterm"), t("기말", "Final"), t("합산", "Weighted"), t("등급", "Grade")], head).tall(5, 24);
      for (let at = 0; at < 30; at++) {
        const row = 6 + at;
        const score = scores[at];
        const all = score ? mean(score) : "";
        made.row(`A${row}`, [at + 1, score ? t("[이름]", "[Name]") : null, ...(score ?? [null, null, null, null])], [middle, cell, middle, middle, middle, middle]);
        made.formula(`G${row}`, `IF(COUNT(C${row}:F${row})=0,"",ROUND(SUMPRODUCT(C${row}:F${row},$C$4:$F$4),1))`, all, { ...middle, bold: true, format: "0.0" });
        made.formula(`H${row}`, `IF(G${row}="","",IF(G${row}>=90,"A",IF(G${row}>=80,"B",IF(G${row}>=70,"C",IF(G${row}>=60,"D","F")))))`, all === "" ? "" : all >= 90 ? "A" : all >= 80 ? "B" : "C", middle);
      }
      const averages = [0, 1, 2, 3].map((n) => sum(scores.map((row) => row[n])) / scores.length);
      made.merge("A36:B36", t("평균", "Average"), total);
      averages.forEach((value, n) => made.formula(`${column(n + 2)}36`, `IF(COUNT(${column(n + 2)}6:${column(n + 2)}35)=0,"",AVERAGE(${column(n + 2)}6:${column(n + 2)}35))`, value, { ...total, align: "center", format: "0.0" }));
      made.formula("G36", "IF(COUNT(G6:G35)=0,\"\",AVERAGE(G6:G35))", sum(scores.map(mean)) / scores.length, { ...total, align: "center", format: "0.0" }).put("H36", null, total);
      return [made];
    },
  },
  {
    id: "assignments", category: "education", look: looks.clay, name: ["과제 챙기기", "Assignment tracker"],
    sheets: (t) => {
      const states = t(["시작 전", "하는 중", "냄"], ["Not started", "Working", "Handed in"]);
      const rows = t([["역사", "조선 후기 시장 보고서", "2026-09-18", 1, 0.2], ["수학", "연습 문제 3단원", "2026-09-11", 2, 0.1], ["영어", "발표 준비", "2026-09-25", 0, 0.3]], [["History", "Essay on market towns", "2026-09-18", 1, 0.2], ["Maths", "Exercises, unit 3", "2026-09-11", 2, 0.1], ["Biology", "Presentation", "2026-09-25", 0, 0.3]]);
      const last = 35;
      const made = sheet(t("과제", "Assignments"), [14, 38, 16, 14, 12, 28], { freeze: "A4", choices: [{ range: `D4:D${last}`, of: states }], rules: [
        { range: `A4:F${last}`, formula: `$D4="${states[2]}"`, colour: "9A9A9A" }, { range: `D4:D${last}`, formula: `$D4="${states[1]}"`, fill: "light", colour: "accent" }] });
      made.put("A1", t("과제 챙기기", "Assignment tracker"), title).tall(1, 34);
      listed(made, 3, [t("과목", "Subject"), t("과제", "Assignment"), t("내는 날", "Due"), t("상태", "State"), t("비중", "Weight"), t("메모", "Notes")], rows.map(([subject, what, when, state, weight]) => [subject, what, day(when), states[state], weight, null]), last - 3 - rows.length,
        [middle, cell, { ...middle, format: date(t) }, middle, { ...middle, format: "0%" }, cell]);
      return [made];
    },
  },
];
