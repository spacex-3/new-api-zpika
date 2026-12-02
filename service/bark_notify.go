package service

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
)

func notifyChannelErrorBurst(channelID int, values map[string]any) {
	template := setting.GetBarkNotifications().ChannelError
	notifyType := fmt.Sprintf("channel_error_%d", channelID)
	receives := func(role int, settings dto.UserSetting) bool {
		if settings.ChannelNotifyEnabled != nil {
			return *settings.ChannelNotifyEnabled
		}
		return role == common.RoleRootUser
	}
	render := func(lang string) (string, string) {
		return i18n.Translate(lang, i18n.MsgChannelErrorBurstSubject, values), i18n.Translate(lang, i18n.MsgChannelErrorBurstContent, values)
	}
	// Other transports retain their original templates and subscription behavior.
	notifyAdmins(notifyType, func(role int, settings dto.UserSetting) bool {
		return settings.NotifyType != dto.NotifyTypeBark && receives(role, settings)
	}, render, true)
	if !template.Enabled {
		return
	}
	notifyAdmins(notifyType, func(role int, settings dto.UserSetting) bool {
		return settings.NotifyType == dto.NotifyTypeBark && receives(role, settings)
	}, func(lang string) (string, string) {
		title, body := render(lang)
		return setting.RenderBarkTemplate(template.Title, title, values), setting.RenderBarkTemplate(template.Body, body, values)
	}, true)
}
