package app

// privilegedTeamspaceSelfMembership says a workspace owner puts themselves in
// a teamspace they don't manage, as its member or as its owner — any
// teamspace, a closed or private one too, one they are a member of already —
// from 설정 › 팀스페이스 and a teamspace's members tab ("멤버로 참여",
// "소유자로 참여", "소유자 되기"): a workspace owner sees, joins and makes
// themselves owner of any teamspace. Managing the
// teamspace still follows its owners (managesTeamspace): owning it is how a
// workspace owner gets there. The screens ask first ("권한이 필요한
// 작업입니다."), and the change's audit row records it like every teamspace
// change (executeTeamspaceMutation).
func privilegedTeamspaceSelfMembership(authority teamspaceAuthority, input teamspaceMutationInput) bool {
	return authority.Workspace.Role == workspaceRoleOwner && input.Action == teamspaceActionAddMember &&
		input.PrincipalType == "user" && input.PrincipalID == authority.Workspace.PrincipalID &&
		(input.MemberRole == teamspaceMemberRoleOwner || input.MemberRole == teamspaceMemberRoleMember)
}
