import { GuideClick, GuideCursor, GuideWindowBar } from "./guide/GuideParts";
import { ConnectionHead, NewBadge, NotionShell, type NotionTokenGuideWords } from "./notionTokenGuideShell";
import { styles } from "./notionTokenGuideStyles";
import { nameInitial } from "@/lib/nameInitial";

// The connection's own page in Notion's developer tools, three of the
// guide's screens: its content access with the page picker, its
// capabilities further down "구성", and "구성" at the top with the API token.

// "콘텐츠 사용 권한" › "편집 권한" opens "페이지 사용 권한 관리"; a top page
// is ticked and "저장하기" pressed. The picker keeps its pages in groups,
// closed but the private pages, opened.
export function ContentAccess({ M }: { M: NotionTokenGuideWords }) {
  const opened = M.pickerGroups.length - 1;
  return (
    <>
      <GuideWindowBar title={M.urlConnection} />
      <NotionShell M={M} connection>
        <ConnectionHead M={M} active={1} />
        <div className={styles.card}>
          <div className={styles.cardHead}>
            <span className={styles.cardHeadText}>
              <strong>{M.pageTabs[1]}</strong>
              <span>{M.contentAccessDesc}</span>
            </span>
            <span className={styles.textButton} data-guide-target="editAccess">
              {M.editAccess}
              <GuideClick at={800} />
            </span>
          </div>
          <span className={styles.cardSearch}>⌕ {M.contentSearch}</span>
        </div>
      </NotionShell>
      <div className={styles.accessBackdrop}>
        <div className={styles.accessModal}>
          <i className={styles.accessIcon} aria-hidden="true" />
          <strong className={styles.accessTitle}>{M.pageAccessTitle}</strong>
          <p className={styles.accessLead}>{M.pageAccessDesc}</p>
          <span className={styles.fieldLabel}>{M.pagePick} ⓘ</span>
          <span className={styles.notionInput}>⌕ {M.pageSearch}</span>
          <div className={styles.accessList}>
            {M.pickerGroups.map((group, index) => (
              <span key={group} className={index === opened ? `${styles.groupRow} ${styles.groupRowOpen}` : styles.groupRow}>
                {group}
                <i aria-hidden="true">{index === opened ? "⌄" : "›"}</i>
              </span>
            ))}
            <span className={styles.topPagesRow}>
              <span>{M.topPages}</span>
              <span className={styles.blueText}>{M.selectAll}</span>
            </span>
            {M.pageNames.map((name, index) => (
              <span key={name} className={styles.pageRow}>
                <i
                  className={index === 0 ? `${styles.checkbox} ${styles.checkboxTicks}` : styles.checkbox}
                  data-guide-target={index === 0 ? "pickPage" : undefined}
                  aria-hidden="true"
                >
                  {index === 0 ? <GuideClick at={1750} /> : null}
                </i>
                <i className={styles.pageGlyph} aria-hidden="true" />
                <strong>{name}</strong>
              </span>
            ))}
          </div>
          <div className={styles.accessFooter}>
            <span>{M.cancel}</span>
            <span className={styles.notionPrimary}>
              {M.save}
              <GuideCursor
                clickAt={2700}
                path={[
                  { at: 0, x: -150, y: -40 },
                  { at: 560, on: "editAccess", x: 2, y: 1 },
                  { at: 900, on: "editAccess", x: 2, y: 1 },
                  { at: 1550, on: "pickPage", x: 1, y: 1 },
                  { at: 1900, on: "pickPage", x: 1, y: 1 },
                  { at: 2550, x: 0, y: 0 },
                ]}
              />
            </span>
          </div>
        </div>
      </div>
    </>
  );
}

/** A capability's tick box, ticked or not, and its name. */
function CapabilityTick({ label, on = false, target }: { label: string; on?: boolean; target?: string }) {
  return (
    <span className={styles.capabilityRow}>
      <i className={on ? `${styles.checkbox} ${styles.checkboxOn}` : styles.checkbox} data-guide-target={target} aria-hidden="true" />
      <span className={styles.cellText}>{label}</span>
    </span>
  );
}

// "구성" further down, under "기능": what the connection may do, in four
// groups. The ones Leafen reads with are on — "콘텐츠 읽기", "댓글 읽기" and
// "이메일 주소를 포함한 사용자 정보 읽기" — and the pointer goes over each in
// turn. The page shows the end of the token rotation card above it.
export function Capabilities({ M }: { M: NotionTokenGuideWords }) {
  const users = [M.noUserInfo, M.userInfoNoEmail, M.userInfoEmail];
  return (
    <>
      <GuideWindowBar title={M.urlConnection} />
      <NotionShell M={M} connection>
        <div className={`${styles.card} ${styles.rotationCard}`}>
          <strong className={styles.cardTitle}>
            {M.tokenRotation} <NewBadge M={M} />
          </strong>
        </div>
        <div className={styles.card}>
          <strong className={styles.cardTitle}>{M.capabilitiesTitle}</strong>
          <p className={styles.cardLead}>{M.capabilitiesDesc}</p>
          <div className={styles.capabilityGrid}>
            <span className={styles.capabilityGroup}>
              <span className={styles.fieldLabel}>{M.contentCapabilities}</span>
              <CapabilityTick label={M.readContent} on target="readContent" />
              <CapabilityTick label={M.updateContent} />
              <CapabilityTick label={M.insertContent} />
            </span>
            <span className={styles.capabilityGroup}>
              <span className={styles.fieldLabel}>{M.commentCapabilities}</span>
              <CapabilityTick label={M.readComments} on target="readComments" />
              <CapabilityTick label={M.insertComments} />
            </span>
            <i className={styles.capabilityRule} aria-hidden="true" />
            <span className={styles.capabilityGroup}>
              <span className={styles.fieldLabel}>{M.userCapabilities}</span>
              {users.map((label, index) => (
                <span key={label} className={styles.capabilityRow}>
                  <i className={index === users.length - 1 ? `${styles.radioDot} ${styles.radioOn}` : styles.radioDot} aria-hidden="true">
                    {index === users.length - 1 ? (
                      <GuideCursor
                        path={[
                          { at: 200, x: 150, y: -110 },
                          { at: 700, on: "readContent", x: 1, y: 1 },
                          { at: 1150, on: "readContent", x: 1, y: 1 },
                          { at: 1650, on: "readComments", x: 1, y: 1 },
                          { at: 2100, on: "readComments", x: 1, y: 1 },
                          { at: 2600, x: 0, y: 0 },
                        ]}
                      />
                    ) : null}
                  </i>
                  <span className={styles.userChoice}>{label}</span>
                </span>
              ))}
            </span>
            <span className={`${styles.capabilityGroup} ${styles.agentGroup}`}>
              <span className={styles.fieldLabel}>{M.agentCapabilities}</span>
              {["72%", "58%"].map((width) => (
                <span key={width} className={styles.capabilityRow} aria-hidden="true">
                  <i className={styles.checkbox} />
                  <span className={styles.skeletonLine} style={{ width }} />
                </span>
              ))}
            </span>
          </div>
        </div>
      </NotionShell>
    </>
  );
}

// "구성" at the top: "정보 표시" with the connection's name, then the token's
// card — the workspace it is installed in, its client ID, the API token
// (shown, made again, copied) and how long new tokens last. The token is
// copied with the button beside it ("복사하기").
export function TokenCopy({ M }: { M: NotionTokenGuideWords }) {
  return (
    <>
      <GuideWindowBar title={M.urlConnection} />
      <NotionShell M={M} connection>
        <ConnectionHead M={M} active={0} />
        <div className={`${styles.card} ${styles.displayCard}`}>
          <strong className={styles.cardTitle}>{M.displayInfo}</strong>
          <div className={styles.displayRow}>
            <i className={styles.connectionAvatar} aria-hidden="true">{nameInitial(M.integrationName, { asWritten: true })}</i>
            <span className={styles.tokenField}>
              <span className={styles.fieldLabel}>{M.nameLabel}</span>
              <span className={`${styles.notionInput} ${styles.typedInput}`}>{M.integrationName}</span>
            </span>
          </div>
        </div>
        <div className={styles.card}>
          <strong className={styles.cardTitle}>{M.tokenSectionTitle}</strong>
          <p className={styles.cardLead}>{M.tokenSectionDesc}</p>
          <div className={styles.tokenFields}>
            <span className={`${styles.tokenField} ${styles.tokenFieldAside}`}>
              <span className={styles.fieldLabel}>{M.wsLabel}</span>
              <span className={styles.notionInput}>
                <i className={styles.wsMiniChip} aria-hidden="true">{nameInitial(M.workspaceName, { asWritten: true })}</i>
                <span className={styles.cellText}>{M.workspaceName}</span>
              </span>
            </span>
            <span className={`${styles.tokenField} ${styles.tokenFieldAside}`}>
              <span className={styles.fieldLabel}>
                {M.clientId} <NewBadge M={M} />
              </span>
              <span className={styles.notionInput} aria-hidden="true">
                <span className={styles.skeletonLine} style={{ flex: 1 }} />
                <i className={styles.tokenIcon}>⧉</i>
              </span>
            </span>
            <span className={styles.tokenField}>
              <span className={styles.fieldLabel}>{M.apiToken}</span>
              <span className={styles.notionInput}>
                <span className={styles.tokenDots}>{M.tokenDots}</span>
                <i className={styles.tokenIcon} aria-hidden="true">◉</i>
                <i className={styles.tokenIcon} aria-hidden="true">↻</i>
                <i className={`${styles.tokenIcon} ${styles.copyIcon}`} aria-hidden="true">
                  ⧉
                  <GuideCursor clickAt={1950} path={[{ at: 300, x: -200, y: -70 }, { at: 1700, x: 0, y: 0 }]} />
                </i>
              </span>
            </span>
            <span className={styles.tokenField}>
              <span className={styles.fieldLabel}>
                {M.newTokenExpiry} <NewBadge M={M} />
              </span>
              <span className={styles.selectValue}>{M.noExpiration} ⌄</span>
            </span>
          </div>
        </div>
      </NotionShell>
    </>
  );
}
