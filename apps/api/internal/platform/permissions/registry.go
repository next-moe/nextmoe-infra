package permissions

import (
	canonPerm "api/internal/canon/perm"
	aiPerm "api/internal/platform/ai/perm"
	artifactPerm "api/internal/platform/artifact/perm"
	"api/internal/platform/authz"
	catalogPerm "api/internal/platform/catalog/perm"
	chatPerm "api/internal/platform/chat/perm"
	devapiPerm "api/internal/platform/devapi/perm"
	newsPerm "api/internal/platform/news/perm"
	settingsPerm "api/internal/platform/settings/perm"
	shopPerm "api/internal/platform/shop/perm"
	sitePerm "api/internal/platform/site/perm"
	telemetryPerm "api/internal/platform/telemetry/perm"
	trustPerm "api/internal/platform/trust/perm"
)

const (
	RoleUser      = "user"
	RoleEditor    = "editor"
	RoleCreator   = "creator"
	RoleModerator = "moderator"
	RoleAdmin     = "admin"
	RoleRen       = "ren"
)

var MatrixRoles = []string{RoleUser, RoleEditor, RoleCreator, RoleModerator, RoleAdmin, RoleRen}

var axisRank = map[string]int{
	RoleModerator: 1,
	RoleAdmin:     2,
	RoleRen:       3,
}

func HighestRank(roles []string) int {
	best := 0
	for _, r := range roles {
		if rank := axisRank[r]; rank > best {
			best = rank
		}
	}
	return best
}

type Key struct {
	Permission authz.Permission
	DescEN     string
	DescZH     string
}

type Domain struct {
	Name         string
	TitleZH      string
	Bundles      authz.Bundles
	Holder       *authz.Holder
	NonDelegable authz.NonDelegable
	Keys         []Key
}

type Registry struct {
	domains []Domain
	byKey   map[authz.Permission]int
}

func NewRegistry(domains ...Domain) *Registry {
	r := &Registry{domains: domains, byKey: make(map[authz.Permission]int)}
	for i, d := range domains {
		for _, k := range d.Keys {
			r.byKey[k.Permission] = i
		}
	}
	return r
}

func (r *Registry) Domains() []Domain { return r.domains }

func (r *Registry) Lookup(p authz.Permission) (Domain, bool) {
	i, ok := r.byKey[p]
	if !ok {
		return Domain{}, false
	}
	return r.domains[i], true
}

func (r *Registry) IsNonDelegable(p authz.Permission) bool {
	d, ok := r.Lookup(p)
	if !ok {
		return true
	}
	return d.NonDelegable.Has(p)
}

func (r *Registry) Effective(role string, p authz.Permission) bool {
	d, ok := r.Lookup(p)
	if !ok {
		return false
	}
	return d.Holder.Can([]string{role}, p)
}

func (r *Registry) InCodeBundle(role string, p authz.Permission) bool {
	d, ok := r.Lookup(p)
	if !ok {
		return false
	}
	for _, granted := range d.Bundles[role] {
		if granted == p {
			return true
		}
	}
	return false
}

var live = NewRegistry(
	Domain{
		Name:         "oauth",
		TitleZH:      "IdP 控制台",
		Bundles:      sitePerm.Bundles,
		Holder:       sitePerm.Resolver,
		NonDelegable: sitePerm.NonDelegable,
		Keys: []Key{
			{sitePerm.AdminAccess, "Reach the admin console at all (the page/list gate).", "进入管理控制台(页面与列表门)"},
			{sitePerm.UsersPIIView, "See user PII — email in the list, email and IP in the detail — and change a user's email.", "查看用户 PII(列表邮箱、详情邮箱与 IP),并修改用户邮箱"},
			{sitePerm.UsersAnonymize, "Anonymize a user — irreversibly scrub their password, email, avatar and profile.", "注销并匿名化用户(不可逆地清除密码、邮箱、头像与资料)"},
			{sitePerm.MoemoepointAdjust, "Grant or deduct a user's moemoepoints by hand. Points buy coupons in the shop.", "手动发放/扣除用户萌萌点(萌萌点可在商店兑换优惠券)"},
			{sitePerm.RolesGrantBasic, "Grant and revoke the below-admin roles (moderator, creator).", "授予/撤销 admin 以下角色(moderator、creator)"},
			{sitePerm.RolesGrantSite, "Grant and revoke site-scoped roles.", "授予/撤销站点作用域角色"},
			{sitePerm.RolesGrantAdmin, "Grant and revoke admin.", "授予/撤销 admin 角色"},
			{sitePerm.SitesCreate, "Create a site.", "创建站点"},
			{sitePerm.SitesUpdate, "Update a site.", "编辑站点"},
			{sitePerm.SitesDelete, "Delete a site.", "删除站点"},
			{sitePerm.SitesManageAll, "See and edit every site and client, not only self-created rows.", "跨创建者管理全部站点与客户端(而非仅自建行)"},
			{sitePerm.ClientsCreate, "Create an OAuth client.", "创建 OAuth 客户端"},
			{sitePerm.ClientsUpdate, "Update an OAuth client.", "编辑 OAuth 客户端"},
			{sitePerm.ClientsDelete, "Delete an OAuth client.", "删除 OAuth 客户端"},
			{sitePerm.ClientsStorageConfig, "Enable a client's object-storage capabilities (artifact / image).", "开启客户端存储能力(artifact / image)"},
			{sitePerm.ClientsPrivilegedConfig, "Set the sensitive client fields (ren-only scopes, auto_consent, display_order).", "设置敏感客户端字段(ren 专属 scope、auto_consent、display_order)"},
			{sitePerm.PermissionsManage, "Run the permission console — grant and revoke overlay rows.", "运行权限控制台(授予/撤销叠加行)"},
		},
	},
	Domain{
		Name:    "catalog",
		TitleZH: "目录注册表",
		Bundles: catalogPerm.Bundles,
		Holder:  catalogPerm.Resolver,
		Keys: []Key{
			{catalogPerm.Review, "Reach the catalog identity-registry curation surface (merge / unmerge / reconcile).", "目录注册表策展面(合并/拆分/对账)"},
			{catalogPerm.ClaimReview, "Decide a product site's submission — approve / decline / ban / unban.", "裁决产品站投稿认领(通过/驳回/封禁/解封)"},
			{catalogPerm.EditWork, "Propose an edit on catalog.work through the editing engine.", "对 catalog.work 提交编辑提案"},
			{catalogPerm.EditWorkReview, "Adjudicate a catalog.work proposal (amend / merge / decline / revert).", "裁决 catalog.work 提案(修订/合入/驳回/回滚)"},
			{catalogPerm.EditTaxonomy, "Propose an edit on the shared vocabulary (label / tag / engine / series).", "对共享词表提交编辑提案(label/tag/engine/series)"},
			{catalogPerm.EditTaxonomyReview, "Adjudicate a vocabulary proposal.", "裁决词表提案"},
			{catalogPerm.EditCharacter, "Propose an edit on catalog.character through the editing engine.", "对 catalog.character 提交编辑提案"},
			{catalogPerm.EditCharacterReview, "Adjudicate a catalog.character proposal (amend / merge / decline / revert).", "裁决 catalog.character 提案(修订/合入/驳回/回滚)"},
			{catalogPerm.EditRelease, "Propose an edit on catalog.release through the editing engine (edit existing rows, hide/unhide; no create).", "对 catalog.release 提交编辑提案(只编既有行、隐藏/解除隐藏,不可新建)"},
			{catalogPerm.EditReleaseReview, "Adjudicate a catalog.release proposal (amend / merge / decline / revert).", "裁决 catalog.release 提案(修订/合入/驳回/回滚)"},
			{catalogPerm.EditWalkthrough, "Propose an edit on catalog.walkthrough through the editing engine (chart, character links, lang, work, hide/unhide), or write a new walkthrough on a work.", "对 catalog.walkthrough 提交编辑提案(攻略图、角色关联、语言、所属作品、隐藏/解除隐藏),或在作品下新建攻略"},
			{catalogPerm.EditWalkthroughReview, "Adjudicate a catalog.walkthrough proposal (amend / merge / decline / revert).", "裁决 catalog.walkthrough 提案(修订/合入/驳回/回滚)"},
			{catalogPerm.EditPerson, "Propose an edit on catalog.person or catalog.credit_name (attribution, aliases, intros, links) through the editing engine.", "对 catalog.person 与 catalog.credit_name 提交编辑提案(归属、别名、简介、外链)"},
			{catalogPerm.EditPersonReview, "Adjudicate a person or credit-name proposal (amend / merge / decline / revert).", "裁决人物与署名名提案(修订/合入/驳回/回滚)"},
			{catalogPerm.EditTrusted, "Write at the trusted tier through the editing engine: the holder's own work and release edits apply without review (the editor quota tier, within its daily direct-edit allowance).", "以受信任层级走编辑引擎写入:本人对作品与发行的编辑免审直接生效(编辑者配额档,受每日免审直编上限约束)"},
			{catalogPerm.ClaimTrusted, "Mint a work submission straight to live, skipping claim review. Does not touch the editing engine.", "建档投稿直接上线、免认领审核(不影响编辑提案走不走审)"},
			{catalogPerm.RatingModerate, "Delete anyone's rating; the deletion reaches every site at once. Counts only through a global role, never a site role.", "删除任何人的评分(全网同时生效);只认全局角色,站点角色授予无效"},
			{catalogPerm.EditPolicyManage, "Change the editing policy at runtime: who may propose, who reviews and what applies without review, per entity type and field.", "运行时修改编辑策略:按实体类型与字段设定谁可提案、谁来审核、哪些免审生效"},
			{catalogPerm.MergeReview, "Decide merge requests filed in the editor: approve (the merge runs after the cooling-off), reject, or execute an approved one whose cooling-off has ended.", "处理编辑台提交的合并请求:批准(冷却期后执行)、驳回,或执行冷却期已过的已批准请求"},
			{catalogPerm.DeleteReview, "Decide work deletion requests filed in the editor: approve (the work is deleted after the cooling-off), reject, execute an approved one whose cooling-off has ended, or restore a deleted work under its id.", "处理编辑台提交的删除请求:批准(冷却期后删除)、驳回、执行冷却期已过的已批准请求,或按原编号恢复已删除的作品"},
			{catalogPerm.DiscussionModerate, "Hide or restore anyone's post in the discussion under an edit proposal or a merge, split or deletion request; the author's own delete stays theirs.", "隐藏或恢复编辑提案及合并/拆分/删除请求讨论区里任何人的留言(作者自己的删除不受影响)"},
			{catalogPerm.FolderModerate, "Rename, blank, hide or delete anyone's folder, and list or remove every folder an account holds; folders are shared by every site.", "改名、清空、隐藏或删除任何人的收藏夹,查看或清除某个账号的全部收藏夹(收藏夹全网共用)"},
		},
	},
	Domain{
		Name:    "canon",
		TitleZH: "自有目录(canon)",
		Bundles: canonPerm.Bundles,
		Holder:  canonPerm.Holder,
		Keys: []Key{
			{canonPerm.TodoValue, "Decide a value todo in the v3 review queue: an agent's value met a field a person wrote. Accepting writes it under your name; rejecting tells ingest to stop.", "裁决 v3 审核队列里的取值待办(采集值撞上人工写过的字段):接受即以本人名义写入,驳回会回告采集端不再提交"},
			{canonPerm.TodoIdentity, "Decide an identity todo: say which existing person, alias or organization a pool record is, or let it be created as a new one.", "裁决身份待办:认定采集记录是哪个已有的人物、署名或组织,或确认新建"},
			{canonPerm.Edit, "Edit canon directly: create or change works, volumes, editions, persons and organizations, and undo a commit. What you write is locked against agents.", "直接编辑 canon:新建或修改作品、分卷、版本、人物、组织,以及撤销一次提交;写入的字段采集不能覆盖"},
			{canonPerm.Patrol, "Patrol the agents' writes: mark a commit as looked at. Changes nothing by itself.", "巡查采集程序的写入:把一次提交标为已查看,不改任何值"},
			{canonPerm.IngestManage, "Set an ingest program's mode: review (every row waits for a reviewer), auto (verified rows are written) or stopped.", "设置采集程序的模式:review(逐条等审核)、auto(校验通过即写入)、stopped(停止)"},
			{canonPerm.Merge, "Merge two canon entities (work, part, release, person, organization) and undo a merge. Takes effect at once; the loser's id redirects.", "合并两个 canon 条目(作品、分卷、版本、人物、组织)及撤销合并;立即生效,被并方 id 重定向"},
			{canonPerm.Takedown, "Take down a canon entity or one of its assets on a rights notice, and restore it. Hides it on every read face, holds it against agent writes and tells ingest.", "按权利通知下架 canon 条目或其素材,以及恢复;全部读面隐藏、冻结采集写入并同步给采集端"},
		},
	},
	Domain{
		Name:    "news",
		TitleZH: "情报 feed",
		Bundles: newsPerm.Bundles,
		Holder:  newsPerm.Resolver,
		Keys: []Key{
			{newsPerm.Review, "Decide a partner news item — publish / reject / withdraw. Publishing is a human act; the AI only advises.", "裁决合作方情报条目(发布/拒绝/撤回);发布只能由人做,AI 仅供参考"},
		},
	},
	Domain{
		Name:    "trust",
		TitleZH: "Trust & Safety",
		Bundles: trustPerm.Bundles,
		Holder:  trustPerm.Resolver,
		Keys: []Key{
			{trustPerm.QueueAccess, "Reach the T&S review inbox (list / claim / decide, registries, dead letters).", "进入 T&S 审核收件箱(队列/登记表/死信)"},
			{trustPerm.TermManage, "Create and deprecate Tier0 word-list terms.", "增改/退役 Tier0 词表词条"},
		},
	},
	Domain{
		Name:    "chat",
		TitleZH: "聊天",
		Bundles: chatPerm.Bundles,
		Holder:  chatPerm.Resolver,
		Keys: []Key{
			{chatPerm.GroupCreate, "Create chat groups, public or private, up to 20 owned at a time.", "创建群聊(公开或私密),每人名下最多 20 个"},
			{chatPerm.GroupModerate, "Suspend or restore any chat group: nobody can send in a suspended one and it leaves the public directory. Does not let the holder read its messages.", "停用或恢复任意群聊:停用后群内无法发言,并从公开目录移除;不能借此查看群消息"},
		},
	},
	Domain{
		Name:         "ai",
		TitleZH:      "AI 网关",
		Bundles:      aiPerm.Bundles,
		Holder:       aiPerm.Resolver,
		NonDelegable: aiPerm.NonDelegable,
		Keys: []Key{
			{aiPerm.UsageView, "Reach the AI-gateway usage / cost / budget dashboard.", "查看 AI 网关用量/成本/预算看板"},
			{aiPerm.BudgetManage, "Set or clear a route's daily cost cap.", "设置/清除路由每日成本上限(预算保险丝)"},
			{aiPerm.AgentManage, "Register the MCP servers each site lends the AI assistant.", "为各站点登记 AI 助手可用的 MCP 站点工具"},
		},
	},
	Domain{
		Name:         "telemetry",
		TitleZH:      "监测",
		Bundles:      telemetryPerm.Bundles,
		Holder:       telemetryPerm.Resolver,
		NonDelegable: telemetryPerm.NonDelegable,
		Keys: []Key{
			{telemetryPerm.View, "Reach the telemetry dashboard — apps, ingest keys, daily session metrics, issues with their decoded stacks, and alert history with its recipients.", "查看监测看板(应用、上报密钥、每日会话指标、问题与还原后的崩溃栈、告警记录与收件人)"},
			{telemetryPerm.Manage, "Create or edit telemetry apps, rotate ingest keys and the CI symbols token, change whether an app is enabled, edit alert channels and thresholds, and change issue status.", "创建/编辑监测应用、轮换上报密钥与 CI 符号令牌、启停应用、维护告警渠道与阈值、改问题状态;不可委派"},
		},
	},
	Domain{
		Name:         "devapi",
		TitleZH:      "开发者平台",
		Bundles:      devapiPerm.Bundles,
		Holder:       devapiPerm.Resolver,
		NonDelegable: devapiPerm.NonDelegable,
		Keys: []Key{
			{devapiPerm.Manage, "Manage open-API applications — tier / quota, and mint / rotate / revoke keys.", "管理开放 API 应用(tier/配额,铸造/轮换/吊销 key)"},
			{devapiPerm.PolicyManage, "Set the developer-platform policy matrix — whether app creation is self-service, needs approval, or is off, and whether owners may manage their own apps and keys.", "设定开发者平台策略矩阵(自助创建/需审批/关闭,以及自助管理应用与密钥);不可委派"},
		},
	},
	Domain{
		Name:    "artifact",
		TitleZH: "文件存储",
		Bundles: artifactPerm.Bundles,
		Holder:  artifactPerm.Resolver,
		Keys: []Key{
			{artifactPerm.FilesManage, "Browse, delete and reclaim stored artifact files.", "浏览/删除/回收 artifact 文件"},
		},
	},
	Domain{
		Name:         "shop",
		TitleZH:      "萌萌点商店",
		Bundles:      shopPerm.Bundles,
		Holder:       shopPerm.Resolver,
		NonDelegable: shopPerm.NonDelegable,
		Keys: []Key{
			{shopPerm.Manage, "Upload decoration assets, create or edit shop items and offers, and run the redeem-code pool.", "上传装扮素材,创建/编辑商店物品与商品,管理兑换码池"},
			{shopPerm.Publish, "Publish, reject and retire items, and put offers on sale or take them off.", "发布/驳回/下架物品,上架/下架商品"},
			{shopPerm.Grant, "Grant and revoke a user's items, refund a shop order, and see a user's orders with their codes.", "发放/收回用户物品,退款商店订单,查看用户订单(含兑换码)"},
		},
	},
	Domain{
		Name:    "settings",
		TitleZH: "配置中心",
		Bundles: settingsPerm.Bundles,
		Holder:  settingsPerm.Resolver,
		Keys: []Key{
			{settingsPerm.View, "See the configuration center — every key, its effective value and where it comes from.", "查看配置中心(全部键、生效值与来源)"},
			{settingsPerm.Write, "Set or reset a configuration override; every service picks it up within 30 seconds.", "设置/撤销配置覆盖值(30 秒内全服务生效)"},
			{settingsPerm.EnvWrite, "Write or remove an environment variable or secret in the config store; services read it on their next start.", "写入/撤销环境变量与密钥(服务下次启动时读取)"},
		},
	},
)

func Live() *Registry { return live }
