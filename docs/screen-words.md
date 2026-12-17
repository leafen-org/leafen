# Screen words

One word for one meaning on every screen, in Korean and in English: the
words people already know from the tools they use every day. Leafen's own
things keep the names chosen for them. Nothing here is coined.

The table is read by `scripts/check-screen-words.mjs`, which the web build
runs: the words in the last two columns may not appear in the Korean and
English catalogs (`web/src/locales`), in what the server writes (notices,
mail, push, errors — Go string literals under `internal/`, `desktop/`,
`organization/`, `cmd/`), or in the built-in and catalog
apps' screens. A word in `/…/` is a regular expression; several are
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
| An open thread's reply box, before it is typed in | 회신… | Reply… | | |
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
| Legal hold | 법적 보존 | legal hold | 법적 홀드 | |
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

A system's settings screens (Android's app list, the Mac's Login Items &
Extensions and Location Services, the iPhone's Location Services, Windows'
Startup apps, the notification settings) list the app as Leafen in every
language. A Korean line that leads the person through one of them names the
app as that screen shows it, Leafen, since those are the letters they look for
there; Leafen's own screens still say 리펜. The check lets only these catalog
lines write it:

System settings paths: `propertyCell.placeLocationRefusedMacApp` · `propertyCell.placeLocationRefusedIphone` · `propertyCell.placeLocationRefusedAndroid` · `desktopBackground.openAtLoginApproval` · `desktopBackground.openAtLoginApprovalWindows` · `workspaceSettingsDialog.notificationsAppDenied`
