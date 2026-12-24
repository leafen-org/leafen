package store

// stepNoDefaultAbout empties the descriptions the screens wrote by themselves
// as a workflow was made: "A new workflow" in the maker's language, kept as if
// the maker had said it and read by everyone in that language. One without a
// description is said to be new in each reader's own. The words are those the
// versions that did it wrote, to the letter: what anyone wrote or changed
// themselves stays, and so does an app's own workflow's.
const stepNoDefaultAbout = `
CREATE TEMP TABLE default_abouts (about TEXT PRIMARY KEY) WITHOUT ROWID;
INSERT INTO default_abouts VALUES
	('''n Nuwe werkvloei'),
	('A new workflow'),
	('Aliran kerja baharu'),
	('Alur kerja baru'),
	('Bagong workflow'),
	('Een nieuwe workflow'),
	('Ein neuer Workflow'),
	('En ny arbeidsflyt'),
	('En ny arbejdsgang'),
	('Ett nytt arbetsflöde'),
	('Mtiririko mpya wa kazi'),
	('Nov potek dela'),
	('Novi radni tok'),
	('Novi tijek rada'),
	('Novo fluxo'),
	('Nové workflow'),
	('Nový pracovný postup'),
	('Nový workflow'),
	('Nowy przepływ pracy'),
	('Quy trình mới'),
	('Sabon tsarin aiki'),
	('Um novo fluxo de trabalho'),
	('Un flux de lucru nou'),
	('Un nouveau workflow'),
	('Un nuevo flujo de trabajo'),
	('Un nuovo workflow'),
	('Uusi työnkulku'),
	('Yangi ish jarayoni'),
	('Yangi ish oqimi'),
	('Yeni bir iş akışı'),
	('Yeni iş axını'),
	('Új munkafolyamat'),
	('Μια νέα ροή εργασίας'),
	('Жаңа жұмыс ағыны'),
	('Жаңа жұмыс процесі'),
	('Нов работен поток'),
	('Нови радни ток'),
	('Новий робочий процес'),
	('Новый рабочий процесс'),
	('זרימת עבודה חדשה'),
	('תהליך עבודה חדש'),
	('ایک نیا ورک فلو'),
	('سير عمل جديد'),
	('یک ورک' || char(8204) || 'فلو جدید'),
	('یک گردش کار جدید'),
	('नया वर्कफ़्लो'),
	('नयाँ वर्कफ्लो'),
	('नवीन वर्कफ्लो'),
	('একটি নতুন ওয়ার্কফ্লো'),
	('ਨਵਾਂ ਵਰਕਫਲੋ'),
	('નવો વર્કફ્લો'),
	('புதிய பணிப்பாய்வு'),
	('కొత్త వర్క్' || char(8204) || 'ఫ్లో'),
	('ಹೊಸ ವರ್ಕ್ಫ್ಲೋ'),
	('ಹೊಸ ವರ್ಕ್' || char(8204) || 'ಫ್ಲೋ'),
	('പുതിയ വർക്ക്ഫ്ലോ'),
	('නව වැඩ ප්' || char(8205) || 'රවාහයක්'),
	('නව වැඩප්' || char(8205) || 'රවාහයක්'),
	('เวิร์กโฟลว์ใหม่'),
	('เวิร์คโฟลว์ใหม่'),
	('လုပ်ငန်းစဉ်အသစ်'),
	('አዲስ የሥራ ፍሰት'),
	('አዲስ የስራ ፍሰት'),
	('លំហូរការងារថ្មី'),
	('新しいワークフロー'),
	('新工作流'),
	('新的工作流程'),
	('새로운 워크플로');
UPDATE workflows SET about = '' WHERE app = '' AND about IN (SELECT about FROM default_abouts);
UPDATE featured_elsewhere SET about = '' WHERE about IN (SELECT about FROM default_abouts);
DROP TABLE default_abouts;
`
