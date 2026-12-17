package messenger

import (
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// What a person's agent is asked before it joins a workspace for them, as
// they do by opening an invitation's link or joining an open one: which
// workspace, by whose invitation and as what. Someone in no workspace yet is
// asked too, as they call it (people.joiner).

func init() {
	questions["workspaces.join"] = asking{ko: "워크스페이스 참여", en: "Join a workspace", outside: true, about: (*question).joining}
}

func (asked *question) joining() error {
	me, id := asked.me, arg(asked.call, "team_id")
	if _, in := me.in(id); in {
		return slackapi.Refuse("user_already_team_member")
	}
	place, err := asked.web.orgWorkspace(asked.ctx, me, id)
	if err != nil {
		return err
	}
	asked.to = quoted(place.Name)
	invite, invited, err := asked.web.invitedTo(asked.ctx, me, place.ID)
	if err != nil {
		return err
	}
	if !invited {
		if place.Discoverability != "open" {
			set, err := settingsOf(asked.ctx, me.data, place.ID)
			if err != nil {
				return err
			}
			if !set.joinsByDomain(me.account.Email) {
				return slackapi.Refuse("restricted_action")
			}
		}
		asked.add("멤버로 들어가 모든 공개 채널을 읽을 수 있습니다.", "You join as a member, who reads every public channel.")
		return nil
	}
	if people, err := me.data.PeopleByPK(asked.ctx, place, []int64{invite.InvitedBy}); err != nil {
		return err
	} else if by, ok := people[invite.InvitedBy]; ok {
		asked.add("%s 님이 보낸 초대로 들어갑니다.", "By the invitation %s sent.", short(by.Name(), 80))
	}
	if invite.Role != "multi_channel_guest" && invite.Role != "single_channel_guest" {
		asked.add("멤버로 들어가 모든 공개 채널을 읽을 수 있습니다.", "You join as a member, who reads every public channel.")
		return nil
	}
	places := []string{}
	for _, pk := range invite.Channels {
		if channel, err := me.data.ChannelByPK(asked.ctx, me.user.PK, pk); err == nil {
			places = append(places, "#"+short(channel.Name, 80))
		}
	}
	asked.add("게스트로 이 채널만 봅니다: %s", "As a guest of these channels alone: %s", short(strings.Join(places, ", "), 400))
	return nil
}
