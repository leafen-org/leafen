# Screen words

One word for one meaning on every screen, in Korean and in English: the
words people already know from the tools they use every day. Leafen's own
things keep the names chosen for them. Nothing here is coined.

The table is read by `scripts/check-screen-words.mjs`, which the web build
runs: the words in the last two columns may not appear in the Korean and
English catalogs (`web/src/locales`), in what the server writes (notices,
mail, push, errors — Go string literals under `internal/`, `desktop/`,
`organization/`, `cmd/` and in the messenger's and the drive's server code), or
in the built-in and catalog apps' screens and the office's engines'. A word in `/…/` is a regular expression; several are
separated by ` · `. Other languages follow English when they are filled in.

When a new screen needs a word, find it here first. A concept that isn't
here takes the word people already know for it; add its row in the same
change.

| Meaning | 한국어 | English | 쓰지 않는 말 | Avoid |
|---|---|---|---|---|
| The product (a system settings path names it as that screen does: below the table) | 리펜 | Leafen | `/(?<![/\w])Leafen(?! backups)/` | |
| Workspace | 워크스페이스 | workspace | 작업공간 | |
| Member | 멤버 | member | 구성원 | |
| Guest | 게스트 | guest | 손님 | |
| Owner | 소유자 | owner | `/(?<![가-힣])주인/` | |
| Outside an organization or workspace | 외부 | external | `/(?<![가-힣])바깥/` | `/\boutside (?:emails?\|services?\|addresses)\b/` |
| Access | 액세스 | access | 접근 권한 · `/(?<![가-힣])접근(?![가-힣])/` · 사용 권한 토큰 | |
| Allow | 허용 | allow | 허락 | |
| Decline | 거부 | decline | 거절 | |
| Full access | 전체 허용 | Full access | 모두 허용 · 전체 권한 | |
| Server | 서버 | server | 인스턴스 | `/\b[Ii]nstance\b/` |
| The server's address reachable from anywhere | 공개 주소 | public address | 외부 주소 | `/\b[Oo]utside address/` |
| Where a sign-in provider sends people back | 리디렉션 URI | redirect URI | 돌아올 주소 · 리디렉션 URL | `/\breturn address/` · `/\b[Rr]edirect URL/` |
| What holds an agent to its folder | 샌드박스 | sandbox | 울타리 | `/\bfence/` |
| An API's address | 엔드포인트 | endpoint | 끝점 | |
| Encrypt | 암호화 | encrypt | 봉인 | `/\b[Ss]eal(?:ed\|s)?\b/` |
| Version | 버전 | version | `/(?<![가-힣])판(?:이\|을\|은\|의\|으로\|에서\|과\|도)?(?![가-힣])/` | |
| Download | 다운로드 | download | 내려받 | |
| Upload | 업로드 | upload | `/(?:파일\|사진\|이미지)[을를]? 올리/` | |
| An open thread's reply box, before it is typed in | 답글 입력… | Reply… | | |
| Install | 설치 | install | `/(?<![가-힣])깔(?:기\|고\|린\|아\|면\|려\|았)/` | |
| Import | 가져오기 | import | 들여오 | `/\bbring(?:s\|ing)? (?:it \|them )?(?:in\|over)\b/` · `/\bbrought (?:in\|over)\b/` |
| Paste | 붙여넣기 | paste | 붙여 넣 | |
| Choose | 선택 | select (a thing: Select page, Select all) · choose (which, how, who …; a file; a new password or name) | `/(?<![가-힣])(?:고르\|골라\|고른)/` | |
| Edit | 편집 | edit | `/(?<![가-힣])(?:고치\|고쳐)/` | |
| Refresh | 새로고침 | refresh | 새로 고침 | |
| Test (a mail, an organization) | 테스트 | test | 시험 | `/\(trial\)/` |
| Migration from another tool | 마이그레이션 | migration | `/(?<![가-힣])이사(?:를\|가\|는\|의\|로\| 보고서\| 때)/` | |
| An Obsidian vault (the folder of notes Obsidian opens) | 보관함 | vault | 볼트 | |
| The note app Obsidian (as its own Korean screen writes it) | Obsidian | Obsidian | 옵시디언 | |
| Scan | 스캔 | scan | `/(?<![가-힣])훑/` | |
| Line break | 줄바꿈 | line break | 줄 바꿈 | |
| Cancel | 취소 | cancel, canceled | | `/[Cc]ancell(?:ed\|ing)/` · `/\b[Cc]all(?:ed)? off\b/` |
| Revoke a token, key, password, link or access | 철회 | revoke | | `/\b[Tt]ake(?:s)? back\b/` · `/\btaken back\b/` |
| Get into Leafen with an account, and leave it | 로그인 · 로그아웃 | log in, log out, logged in; login (the noun) | | `/(?<![-/_.\w])[Ss]ign(?:s\|ed\|ing)?\s+(?:in\|out)\b(?!\s+(?:now\b\|when needed\|on mobile\b\|(?:with\|to\|of)(?: the)? (?:Google\|Microsoft\|GitHub\|Apple)\b))/` · `/(?<![-/_.\w(]\|setup \|Google )(?:(?<!^No )\|(?!sign-in$))[Ss]ign-(?:in\|out)s?(?![-/_\w)]\| <)/` · `/(?<![-/_.\w])[Ss]igned-(?:in\|out)\b/` |
| End a session | 세션 종료 | end (a session), log out | | |
| Verify an email, a domain, a code, a webhook or a page | 인증 | verify | | |
| Suspend a user | 일시 정지 | suspend | | |
| A page's role | 읽기 허용 · 댓글 허용 · 편집 허용 · 전체 허용 | Can view · Can comment · Can edit · Full access | | |
| Trash, the place deleted pages wait in | 휴지통 | Trash, a name without "the": in Trash, to Trash | | |
| A chat's message or answer | 메시지 · 응답 | message · response | `/(?<![가-힣])턴(?![가-힣])/` | `/\bturn\(s\)/` · `/\bturns from\b/` · `/\b(?:its\|each\|next\|a) turn\b/` · `/\btaken-back turns\b/` |
| Question | 질문 | question | 물음 | |
| Context window | 컨텍스트 | context | 맥락 · 문맥 | |
| Automatically | 자동으로 | automatically | 저절로 | `/\b(?:starts\|connects\|opens\|updates?) by itself\b/` |
| Snapshot | 스냅샷 | snapshot | 스냅숏 | |
| Database view | 보기 | view | `/(?<![A-Za-z가-힣])뷰(?![가-힣])/` | |
| Connection | 연결 | connection | 연동 | |
| Webhook | 웹훅 | webhook | 웹후크 | |
| Legal hold | 법적 보존 | legal hold | 법적 홀드 | |
| Information barrier | 정보 장벽 | information barrier | | |
| Audit log | 감사 로그 | audit log | 감사 기록 · 감사로그 | |
| Custom emoji | 사용자 지정 이모지 | custom emoji | 사용자 정의 이모지 · 커스텀 이모지 | |
| Directory | 디렉토리 | directory | 디렉터리 | |
| 2-step verification | 2단계 인증 | 2-step verification | 2차 인증 | `/\b[Tt]wo-step\b/` |
| A connection that keeps no data | 데이터를 남기지 않음(ZDR) | zero data retention (ZDR) | | `/\bkeeps? (?:nothing\|no data)\b/` · `/\bkeeping (?:nothing\|no data)\b/` |
| Put a backup's content back | 복원 | restore | 되살리 | |
| The one-time code that lets a new server's first administrator in | 설정 코드 | setup code | 설치 코드 | `/\binstall(?:ation)? code\b/` |
| Where the server writes what it prints (a container's or a terminal's) | 서버 로그 | server log | 컨테이너 로그 | `/\bcontainer log\b/` |
| Get the server's content again after a restore | 서버에서 다시 불러오기 | Reload from server | 새로 받기 | `/\banew\b/` |
| Take over an agent's browser; pass work on | 직접 제어 · 전환 | take control · pass on | 넘겨받 | `/\b[Hh]and(?:s\|ed\|ing)? over\b/` · `/\b[Hh]and(?:s\|ed)? (?:it \|the screen )?back\b/` · `/\bhands (?:you\|them) its\b/` · `/\bhanded on\b/` |
| A click | 클릭 한 번 | one click | | `/\bone press\b/` |
| Match imported people to accounts | 매핑 | match | `/(?<![가-힣])대응(?:하\|해\|했\|할)/` | `/\b(?:not )?paired\b/` · `/\bPair each\b/` |
| A second server that takes over | 예비 서버 | standby server | | |
| An export of many files | 묶음 | bundle | | |
| How long ago a page or block was edited | 지금 편집 · 〈N〉분 전 편집 · 〈N〉시간 전 편집 · 1일 전 편집 · 〈날짜〉 편집 | Edited just now · Edited 5m ago · Edited 1d ago · Edited Oct 24 | 방금 편집됨 · `/전 편집[됨함]/` · `/\}\} 편집[됨함]/` | |
| A page, row or database with no title | 새 페이지 · 새 데이터베이스 | New page · New database | | |
| What a menu's line does, and a menu of them | 작업 | action | 기능 검색 | |
| What an automation, a button or a workflow does as it runs | 동작 | action | | |
| Stop for a while and go on later (a notification, an automation, a recording) | 일시 중지 | pause | | |
| Made just now, or one more of its kind (as a stage of a deal, 신규) | 새 〈것〉 | new | `/신규 (?!연결)/` | |
| A calendar's coming events | 다가오는 일정 | upcoming events | 예정된 이벤트 | |
| The day a page was last edited | 〈날짜〉 편집 | Edited 〈date〉 | `/\}\}에 편집됨/` | |
| Letters and their background in a color | 주황색 텍스트 · 주황색 배경 | orange text · orange background | `/(?:주황\|노랑\|초록\|파랑\|보라\|분홍\|빨강) 텍스트/` | |
| Properties a view shows | 표에 표시 · 보드에 표시 | shown in table · shown in board | `/(?:표\|보드\|타임라인\|캘린더\|리스트\|갤러리\|피드)에 표시됨/` | |
| A workspace or organization named after its first person | 〈이름〉의 워크스페이스 · 〈이름〉의 조직 | 〈name〉’s workspace · 〈name〉’s Organization | `/\}\}님의 (?:워크스페이스\|조직)/` | |
| A table's row or column that names the others | 헤더 행 · 헤더 열 | header row · header column | 제목 행 · 제목 열 | |
| Text and Markdown files | 텍스트와 Markdown · Markdown과 CSV | Text & Markdown · Markdown & CSV | `/(?:텍스트\|Text\|Markdown) & (?:Markdown\|CSV)/` | |

A system's settings screens (Android's app list, the Mac's Login Items &
Extensions and Location Services, the iPhone's Location Services, Windows'
Startup apps, the notification settings) list the app as Leafen in every
language. A Korean line that leads the person through one of them names the
app as that screen shows it, Leafen, since those are the letters they look for
there; Leafen's own screens still say 리펜. The check lets only these catalog
lines write it:

System settings paths: `propertyCell.placeLocationRefusedMacApp` · `propertyCell.placeLocationRefusedIphone` · `propertyCell.placeLocationRefusedAndroid` · `desktopBackground.openAtLoginApproval` · `desktopBackground.openAtLoginApprovalWindows` · `workspaceSettingsDialog.notificationsAppDenied`

A name over a part of a menu or a list is a heading, not a button's name or a
thing's: it says in everyday words what its lines are for ("골라 넣기" over the
types a value is picked for), while each line keeps the words of the table.
The check lets only these headings write such a word:

Menu part names: `common.menuParts.change` · `common.menuParts.picked` · `common.menuParts.filled` · `common.menuParts.outside`

## Spelled one way

Korean words written both with and without a space are written one way, on the
screens of every service (the pages', the messenger's, the drive's, the
office's and the apps') and in what the server writes. The same check reads
this table. Words the search takes as typed (`searchWords`) and names of
another system's or service's screens keep theirs.

| 쓰는 꼴 | 쓰지 않는 꼴 |
|---|---|
| 미리 보기 | 미리보기 |
| 변경 사항 | 변경사항 |
| 바로 가기 | 바로가기 |
| 저장 공간 | 저장공간 |
| 글머리 기호 | 글머리기호 |
| 선택 사항 | 선택사항 · (선택) |
| 세부정보 | 세부 정보 |
| 실행 취소 | 실행취소 |
| 다시 실행 | 다시실행 |
| 자리 표시자 | 자리표시자 |
| 일시 중지 | 일시중지 |
| 상호 작용 | 상호작용 |
| 웹 페이지 | 웹페이지 |
| 새로고침 | 새로 고침 |
| 환경 변수 | 환경변수 |
| 기본 사항 | 기본사항 |
| 통합 문서 | 통합문서 |
| 알려 드 | 알려드 |
| 알려 줍 | 알려줍 |
| 알려 주 | 알려주 |
| 그룹 해제 | 그룹해제 |
| 붙여넣 | 붙여 넣 |
| 완전 삭제 | 완전삭제 |
| 전체 화면 | 전체화면 |
| 수정 사항 | 수정사항 |
| 검색 결과 | 검색결과 |
| 도착 시간 | 도착시간 |
| 입력해 주 | 입력해주 |
| 고유 번호 | 고유번호 |
| 포트포워딩 | 포트 포워딩 |
| 세션 기간 | 세션기간 |
| 저장용량 | 저장 용량 |
| 요구 사항 | 요구사항 |
| 잠재 고객 | 잠재고객 |
| 대화 상자 | 대화상자 |
| 자동 완성 | 자동완성 |
| 찾아보 | 찾아 보 |
| 공동 작업자 | 공동작업자 |
| 별표 표시 | 별표표시 |
| 더 보기 | 더보기 |
