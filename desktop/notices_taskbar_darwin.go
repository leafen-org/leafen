//go:build darwin && !ios

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

var dockIcon = dock.New()

// iconServices are what the app's icon is reached by, started with the app.
func iconServices() []application.Service {
	return []application.Service{application.NewService(dockIcon)}
}

// showIconUnread puts the count on the app's icon in the Dock, none at zero.
func (*DesktopNotices) showIconUnread(count int) error {
	if count <= 0 {
		return dockIcon.RemoveBadge()
	}
	return dockIcon.SetBadge(unreadLabel(count))
}
