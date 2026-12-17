package app

import (
	"encoding/binary"
	"strings"
	"syscall"
)

// containerInterfacePairs are the interfaces, by index, that are one end of a
// pair of them (veth), as the kernel names their kind: how Docker and Podman
// put a container on a network of its own. None where it doesn't say.
func containerInterfacePairs() map[int]bool {
	const infoKind = 1 // IFLA_INFO_KIND, within IFLA_LINKINFO
	pairs := map[int]bool{}
	answer, err := syscall.NetlinkRIB(syscall.RTM_GETLINK, syscall.AF_UNSPEC)
	if err != nil {
		return pairs
	}
	messages, err := syscall.ParseNetlinkMessage(answer)
	if err != nil {
		return pairs
	}
	for _, message := range messages {
		if message.Header.Type != syscall.RTM_NEWLINK || len(message.Data) < syscall.SizeofIfInfomsg {
			continue
		}
		attributes, err := syscall.ParseNetlinkRouteAttr(&message)
		if err != nil {
			continue
		}
		index := int(int32(binary.NativeEndian.Uint32(message.Data[4:8])))
		for _, attribute := range attributes {
			if attribute.Attr.Type&^syscall.NLA_F_NESTED == syscall.IFLA_LINKINFO && netlinkText(attribute.Value, infoKind) == "veth" {
				pairs[index] = true
			}
		}
	}
	return pairs
}

// netlinkText is the text of the first attribute of a kind among those nested
// in a netlink attribute's value.
func netlinkText(nested []byte, kind uint16) string {
	for len(nested) >= syscall.SizeofRtAttr {
		length := int(binary.NativeEndian.Uint16(nested[0:2]))
		if length < syscall.SizeofRtAttr || length > len(nested) {
			return ""
		}
		if binary.NativeEndian.Uint16(nested[2:4]) == kind {
			return strings.TrimRight(string(nested[syscall.SizeofRtAttr:length]), "\x00")
		}
		nested = nested[min((length+3)&^3, len(nested)):]
	}
	return ""
}
