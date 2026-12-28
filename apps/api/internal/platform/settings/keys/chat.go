package keys

import "api/internal/platform/settings"

var ChatGroupCreationEnabled = settings.Bool(settings.Meta{
	Name:   "chat.group_creation_enabled",
	DescEN: "Whether everyone holding chat.group_create may create chat groups. While off, only ren may.",
	DescZH: "是否允许持有 chat.group_create 权限的人创建群聊。关闭时只有 ren 可以创建。",
}, false)
