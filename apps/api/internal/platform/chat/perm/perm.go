package perm

import "api/internal/platform/authz"

const GroupCreate authz.Permission = "chat.group_create"

const GroupModerate authz.Permission = "chat.group_moderate"

var creatorPerms = []authz.Permission{GroupCreate}

var adminPerms = []authz.Permission{GroupCreate, GroupModerate}

var Bundles = authz.Bundles{
	"creator":   creatorPerms,
	"moderator": creatorPerms,
	"admin":     adminPerms,
	"ren":       adminPerms,
}

var Resolver = authz.NewHolder(Bundles)
