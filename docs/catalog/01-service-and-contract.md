# 01 — 服务定位与契约

> catalog 是**跨媒介身份/图谱注册层**:把多来源的作品/发行/人物/署名/厂牌收敛成一套带来源锚与分级信任的规范身份。人审经 admin 队列治理;写路径按 per-client site 绑定授权。本篇是对外契约,数据结构以生成的 [v2-openapi.yaml](./v2-openapi.yaml) / [admin-openapi.yaml](./admin-openapi.yaml) 为准。
>
> 🪦 **v1 已于 2026-08-27(wave R3)整面退役。** 本篇的 **§2(S2S `/api/v1/catalog`)、§4(用户令牌面 `/api/v1/user/catalog`)以及凡以 `/v1/catalog`、`/v1/playtime` 描述公开面的段落,均为历史记录**——那些路径现在一律返回 `410 Gone`,`Link` 指向 `/v2`,服务它们的 handler 与 `openapi.yaml` / `public-openapi.yaml` 两份 spec 已删除。在产的继任面是 **`/v2`**([v2-openapi.yaml](./v2-openapi.yaml),札记见 [v2-implementation-notes.md](./v2-implementation-notes.md));**领域语义(实体模型、来源锚、分级信任、展示轴、花名册与归属边)不随路由退役,下文这部分仍然有效**。仍在产的第二个面是 admin 队列 `/api/v1/admin/catalog`。

## 1. 服务定位:registry 层 vs body 层

catalog **只管身份、关系、来源锚**:

- **实体**:`work`(作品)/`release`(发行/SKU)/`credit_name`(署名名义,孤儿合法)/`person`(人)/`character`(角色)/`label`(厂牌/社团/公司)。实体类型常量 `0=person 1=credit_name 3=label 4=character 5=work 6=release 7=tag 8=engine`。**`2` 是已退役的空位**(wave 195,2026-08-08):它曾留给 `org`(厂牌背后的法人),但那张表**一行数据都没存在过**、也没有任何 label 带过 `org_id`——「这个牌子归哪家公司」由 `catalog_label_relation` 回答,而一个可空外键在结构上表达不了八种任意深度的关系(`spawned`/`formerly` 无处安放),更会造出两套公司实体两个 id 空间(VISUAL ARTS 这种自己也出作品的,答案是「都是」)。**公司就是 label**,归属是一条关系边。该值**永不重新分配**(持久化判别值),表与 `catalog_label.org_id` 已 DROP。**7/8 是纯数据位**(A2-0 wiki 注册表抢救波):它们只作为 `catalog_external_ref.entity_type` 出现,承载 wiki 的 tid/eid 地址簿;**无公开读面**——公开 lookup / resolve / redirects 词表不含之,维持既有四/七族。
- **来源锚** `catalog_external_ref`:把实体锚到外部来源的 id,按 `link_kind` 分级 `exact(0)` / `probable(1)` / `related(2)`;exact 有唯一约束(一个来源的一个外部 id 只精确锚一个同类实体)。
- **关系**:credit(**署名边**:work ↔ credit_name/label,"谁演了什么角色/担任什么职务")、**work_label 归属边**(work ↔ label,"哪个社团/发行方对作品负责";`kind`:0=circle/1=publisher/2=developer/3=brand)、**work_character 花名册边**(work ↔ character,"哪个角色出现在作品里";`kind`:0=unknown/1=main/2=secondary/3=appears,**0=unknown 是有意义值**——EG 无主配分型、Bangumi 低频尾型归此;`spoiler`:0=none/1=minor/2=major,VNDB 源、Bangumi/EG 恒 0)、redirect(合并后的旧→新 id)、alias(名义别名)。**署名 ≠ 归属 ≠ 出演**:credit 是个人署名,work_label 是组织责任,work_character 是出演事实(有配音的角色会同时在 credit 与 work_character 两表,语义不同);读面(§2.4/§2.10)负责合并展示,三者并存不互斥。**label_relation 企业结构边**(wave 186,label ↔ label,`catalog_label_relation`)与上述三者正交:它描述的是**厂牌之间**的公司关系,不碰任何作品。一行读作「`other_label_id` 是 `label_id` 的 `<relation>`」,词表是**四对互逆码**:`1=parent`/`2=subsidiary`、`3=imprint`/`4=imprint_of`、`5=spawned`/`6=origin`、`7=succeeded_by`/`8=formerly`(**无 0 值**——未定的关系不是事实)。图**镜像存**(每条事实按两个方向各存一行、码互逆,VNDB `producers_relations` 自身的形状),故**读面永不反转**:`WHERE label_id = ?` 取到什么就渲染什么。主键 `(label_id, other_label_id, relation, source_id)`,`source_id` 在键内故多源可并存;写入是**按源整体重建**(单事务 DELETE + 批插,`cmd/import-label-relations`),两端都必须有该源的 **exact** 厂牌锚,否则计入 `skipped_unanchored` 等下一轮。

catalog **不存**产品展示体:简介、封面/截图字节、评分、点赞、收藏、NSFW 过滤——这些是**产品站(body 层)**各自持有的。产品站保留自己的富行,只把「这是**哪一个**作品/人物」的身份问题委托给 catalog。这条分界是硬约束:catalog 加展示字段 = 越界。(**一处经拍板的例外**:媒体聚合波把封面/截图/简介/评分等**来源事实**收进 catalog 后,wave 175 的最佳封面票也落在这里——票只是封面行的**参考数据**,不改排序、不写编辑钉子、也不带任何展示逻辑,展示与否仍是产品站的事。见 §2.13。**第二处经拍板的例外(2026-10-11)**:用户对作品的评分(总分、八项子分、推荐度、剧透等级、短评)收进 catalog,全网一人一作一份,与已在 catalog 的收藏夹、游玩时长、游玩状态同属「个人对作品的事实」;评分的点赞、萌萌点奖励等站内社交仍归产品站。见 §4.7。)

来源注册表(节选):`source` `2=vndb 3=bangumi 4=dlsite 5=erogamescape 19=nextmoe 20=howlongtobeat 1=user`;`medium` `1=galgame 5=asmr`;`content_rating` `0=all_ages 1=sensitive 2=r18`。完整注册表由 `cmd/migrate catalog` 的 seed 落库。

⚠️ **`content_rating` 是年龄轴,不是展示轴**(A2-R5,doc 106 §38 事故)。这一列答的是「**游戏本体**是什么分级」;「我要**渲染的素材**(封面/截图/简介)能不能摆上公开页」是**另一个问题**,由**编辑展示轴**回答——公开面 `claimed_by.content_limit`(词表 `sfw|nsfw`),认领作品读 **`catalog_work.display_nsfw`**(人工编辑判定;**W1-pre 本体化**前是读时桥接 wiki 正文的 `galgame.content_limit`,refs/proj/140 §5b 把该判定物化成 registry 自己的列,wiki 表族退役后由 catalog 编辑面持有),未认领行按年龄轴回落(该列对未认领行恒 false 且从不被读;**2026-10 起**未认领行先读标题判定 `title_nsfw`,判过的作品不再按年龄轴回落,见 §8)。**2026-09-14 起展示轴多一个派生输入**:`catalog_work.cover_art_all_explicit`(触发器按 `catalog_work_cover` 维护,Go 只读)为真时一律 `nsfw` —— 作品声称有安全展示素材却一张都不拥有是不可满足的,封面选举只能落到打码替身,两个模式都看不到真封面(work 208100)。这一条**不会**把有安全封面的 r18 游戏赶下 SFW 架(上产当天 47,336 部),那正是两轴分开的理由。生产实测两轴在 5,568 部作品上不一致(r18 游戏 × 编辑判定 sfw),**互不是对方的放宽或收紧**;把年龄轴当展示门正是那次 SEO 塌缩的根因。语义源 = `model.DisplayLimitKey`,契约与闸参见 [developer-platform/02 §3.2.8](../developer-platform/02-public-api.md#328-编辑展示轴-content_limit闸a2-r5)。**把这条判定缓存到本地列的消费站,同步信道见本篇 §8(`/v2/catalog/changes` 是镜像信道)。**

**release 粒度自 wave 174 起有了公开读面**:`GET /v1/catalog/releases`(发售动态时间线)把**每一行带日期的 release** 当作一个条目按其**自身日期**排序,认领与未认领同规;人口 = LIVE galgame 作品的 release 且日期**至少精确到月**(只到年与无日期者不入本面,它们仍归日历的 pending / tba 两桶)。它是**日历的下一粒度**:日历按作品的发售日安放作品、一部作品只出现一次(作品发售日自 2026-10-26 起 = 最早的带日期**正式版**——通常/下载/实体;体验版与补丁只在作品没有任何正式版行时才定日期,见 [v2-implementation-notes](./v2-implementation-notes.md) 末节),故移植版/复刻版/本地化版在那里**构造上不可见**;本面的 `is_first`(该行是否就是给作品定发售日的那一行)正是把二者分开的那一位。`kind` 缺省**排除 trial / patch**(发售动态问的是「东西出了」),`lang` 按 `COALESCE(release.lang, work.olang)` 匹配(dlsite/getchu 泳道的店铺 SKU 不记语言,构造上即作品原语),`official` 视**缺键为 official**(只有 VNDB 泳道写这个旗,写 `false` 即民间汉化/非官方版)。契约见 [developer-platform/02 §3.2](../developer-platform/02-public-api.md)。

**公开面的名字原语自 wave 209 起终局化**:`/v1/catalog` 上**凡出现实体名的投影**——detail、list、花名册 `characters`、`voices`、`credits`、`siblings`、label `relations`、`relation-graph` 节点(08-19 补齐,209 当波漏掉的唯一 label 投影)、`via_label`、实体 search hit——一律是同一组三字段 `display_name` + `latin`(有则)+ `localized{}`(按 canonical BCP-47 tag 取名的 map,无则 `{}`),渲染规则恒为 `localized[locale] ?? display_name ?? latin`。此前一个名字按投影不同有三种形状(detail 用 `display_name`、花名册/credits/relations/search 用 `name`、别名是裸字符串数组),消费端得为每种投影各写一条渲染路径。三处随之改形(**均为 breaking,逐条声明在 `public-openapi-breaking-ignore.txt`**):① search hit / 花名册角色与其 `voices` / `credits` 条目 / label `relations` / `via_label` 的 **`name` 更名为 `display_name`**——同一字符串在同一响应里换键,没有值失联;② **`aliases[]` 从扁平字符串数组升级为 `{value, lang, kind, machine}` 对象数组**(按 value+lang 去重,display name 那一行除外),裸串答不了「这个拼法是哪门语言」和「谁写的」,于是既筛不出 locale、也挡不住机翻文本冒充源数据;③ 五个各自为政的 intro DTO 合并为一个 **`PublicIntro{lang, intro, source, machine}`**(work/character/name/label/tag 同形;tag 的 `machine` **恒 false**——`catalog_tag_intro` 没有 provenance 列)。一项是纯加法:`localized{}` 补齐到此前缺它的每个投影。

**作品标题跟上同一根轴(wave 210,2026-08-19)**:`catalog_work_title` 加 `provenance`(0=source / 1=machine)+ `src_hash` / `mt_model`,与三张别名表、四张 intro 表同义。读面随之动:详情面 `titles[]` 每行、S2S `WorkTitle` 每行补 `machine`(仅为真时出现),`localized{}` 的每个 locale 条目同带该旗。选举定序改为 **provenance → kind → id**:**源标题恒胜,机翻只能占源没填的空 locale**,与上一段实体名的规矩逐字相同。供给侧同波补齐两条**源**泳道(bangumi `name_cn`、VNDB 非机翻中文 release 标题,均 fill-missing、provenance=0),机翻只覆盖两条源都供不出的残量;`src_hash` 是日文原名的 sha256,原名一改该行即到期重译。

**works 名字原语终局化,四槽 `names` 退役(wave 212,2026-08-19;A 波双发 + B 波删除,零 schema 零迁移)**:wave 209 给公开面每个带名实体统一了 `display_name` + `latin` + `localized{}`,唯独漏了 **works**——作品此前只有专为论坛留的四槽 `names{ja-jp, zh-cn, zh-tw, en-us}`。四槽是有损的:`lang` 为 ko/ru/vi 或未标注的标题**没有槽位可去,构造上不可达**(生产实测 `catalog_work_title.lang` 分布 ja / en / zh-Hans / zh-Hant / zh / 空,四槽已在丢 `zh` 与空 lang 的信息,新语种一进来即整批不可见)。**A 波**给四个作品投影补上同一组原语并与四槽双发;**B 波**在论坛与 moyu 两家消费端迁完并上线后把兼容层整层删掉——公开面自此**不存在任何 `ja-jp` / `zh-cn` / `zh-tw` / `en-us` 键**:

| 投影 | 名字原语 | 时机 |
|---|---|---|
| `works/{id}` 详情 `PublicCatalogWork` | `latin` + `localized{}` | **恒带**,无本地化名发 `{}` |
| `works` 列表行 `PublicWorkListItem` | `latin` + `localized{}` | **仅 `include=names`**,未点名时**整键缺席而非发 `{}`**——「没请求」与「没有」是两个断言 |
| 作品 brief `PublicWorkBrief`(relations / series_siblings / lookup / tag·label·name·character 的 works 子列表)| `latin` + `localized{}` | 与标题同一次查询,`localized` 恒带、空为 `{}` |
| 实体 search 的 works 类 hit | `localized{}`(`latin` 本已有,来自搜索索引文档)| ≤20 命中一次批查 |

- **选举沿用四槽那一套**:同一批 `catalog_work_title` 行、同一个 `(provenance, kind, id)` 定序、同一个 first-row-wins 扫描,**源标题恒胜机翻、official 胜 alias**,机翻占空 locale 时带 `machine: true`。差别只在键:四槽是四个固定产品键,`localized{}` 是**任意 canonical BCP-47 tag**(`zh-hant` 归一为 `zh-Hant`,**裸 `zh` 保留为 `zh` 不猜字形**),`lang` 为空或不成其为标签的行**一律不入**(它们仍在 `titles[]` 里可列可搜)。
- **`include=` 的六个 token 拼写不随块退役而改名**:`names,intros,labels,ratings,covers,refs` 逐字照旧,`include=names` 现在闸的是 `latin` + `localized{}`。moyu 全站标题都走 `include=names`,把这个 token 改名会让它全站渲染空标题、而两侧都不报任何错——有测试钉住这六个拼写。
- **`kind` 是两套不相交的词表**:实体名(角色/厂牌/名义)说 `translation|spelling_variant`(取自三张别名表),**作品标题说 `official|alias|abbreviation`**(取自 `catalog_work_title`)。按实体类型读,别拿一套词表校验另一套。
- **`latin` = display 行的罗马字**:顺序扫标题行,取第一条 `title == display_name` 的行的 `latin`;无此行或该行无 latin 则整键缺席。
- **详情面的 `search_hint` 陷阱**:详情走 `withHints=true` 载入(比列表多一类行、`ORDER BY` 多一层 `lang`),`kind=search_hint` 的行**在认领 locale 槽之前**即被剔除——先认槽再剔除会把它背后的真标题一起丢掉,两条路径的选举结果因此逐字相等(有测试钉住)。

同波另有两处加法件(均恒出、空值分别为 `[]` / `{}`;relation-graph 节点的 `localized{}` **连同 `name`→`display_name` 改名**已由同日独立波先行完成,不在本波):

- **`labels` 列表行补 `aliases[]`**(`{value, lang, kind, machine}`,与 `labels/{id}` 同语义、同去重),与该行的 `localized{}` 共用同一次别名批查,不增查询。
- **角色 `traits[]` 补 `localized{}` + `group_localized{}`**:值取自 `catalog_character_trait.name_zh`(组名经 `group_tid` 自连接解析),键恒为 **`zh-Hans`**——该列是简体(3,327 条已填行中 738 条含简体专用字、**0 条含繁体专用字**),`kind` 为 `translation`,`machine` 如实映射 `name_zh_provenance`(0=策展/1=机翻,该列此前不上读面,生产分布 3,098 / 229)。
- **文档注记**:`tags/{id}` 的 `intros[].machine` **恒 false**——`catalog_tag_intro` 没有 provenance 列,该旗在这一面记的是「未知」而不是「人写的」,已写进字段 doc,免得下游当 bug 报。

B 波删掉的四件(**均为 breaking,逐条声明在 `public-openapi-breaking-ignore.txt`**):

- **四个作品投影的 `names` 块整体删除**(列表行、search hit、brief、日历行);渲染改用上表的 `localized[locale] ?? display_name ?? latin`。
- **works 列表的 `intros` 块从四槽对象改成 `[{lang, intro, source, machine}]` 数组**——即详情面自 wave 209 起发的那个 `PublicIntro` 数组:一语言一元素,同一批 `catalog_work_intro` 行、同一套选举,两面对同一部作品给出逐字相同的数组(有测试钉住)。
- **详情面的简介键 `intro` 更名为 `intros`**(数组、元素、次序都不变,只换键),与列表块以及 label / tag / character / name 各面对齐。**S2S 读面的 `intro` 是另一张面,不动。**
- **角色 `traits[]` 的扁平 `name_zh` / `group_zh` 删除**,由 A 波补上的 `localized["zh-Hans"]` / `group_localized["zh-Hans"]` 接管——同一个串,另带 provenance。**S2S 面的 `name_zh` / `group_name_zh` 不动。**

**`localized{}` 的机器填缺(2026-08-18 裁决,推翻旧规)**:机翻别名行(`provenance=1`)现在**可以占一个 locale 槽,但仅当该 locale 没有任何 source 行**,占位时带 `machine: true`;source 行**恒胜**,机翻行只能补空、永不遮蔽(与 §2.4 intro 块的 shadow-never-delete 同规)。旧规「`localized{}` 只收权威名」把机翻行整个挡在外面,代价是中文读者对着日文 `display_name`,而可用的中文写法就躺在别名表里够不着。要挡机翻的消费端按 `machine` 过滤;不挑的消费端从此**只需 `localized[locale] ?? display_name` 两级**——`?? latin` 是名字在该 locale 完全无着落时的最后一格,机器填缺之后极少走到,而按投影分支的那套渲染逻辑已随本波作废。公开面全文契约见 [developer-platform/02 §3.7](../developer-platform/02-public-api.md)。

## 2. S2S 端点(Basic client 认证,前缀 `/api/v1/catalog`)

写/运维面:resolve(2.1)· redirects feed(2.2)· claim(2.3,带 site 绑定)——**人类写端点已在 wave 181/185 全部退役,见 2.12 / 2.13 / 2.15**。读面(D-01,2.4-2.6):by-anchor · credits · entity search。内部浏览器(D-02,2.7):stats · works/{id} · labels/{id}/works。产品建游面(2.8):works/search。实体读面(2.9-2.11):names/{id}/works · characters/{id}/works · characters/{id}。

### 2.1 `POST /catalog/resolve` — 批量 id 规范化(只读)

一次解析同一 `entity_type` 下最多 1000 个 id 到其规范 id(跟随 redirect)。

- 请求:`{ "entity_type": 5, "ids": [12, 34, …] }`
- 响应:`{ "mappings": {"12": 12, "34": 99}, "redirected": [34] }`——`mappings` 是「旧 id(字符串键)→ 规范 id」,未被 redirect 的 id 映射到自身;`redirected` 是其中发生过跳转的子集。
- 用途:产品站在展示/入库前把手里的 catalog id 归一到当前规范 id。**不受 site 绑定限制。**

### 2.2 `GET /catalog/redirects` — redirect keyset feed(只读)

按 `merged_at` 升序的 keyset 分页,吐出所有「旧 id → 新 id」的合并边,供产品站的清理 cron 增量消费(把本地存的旧 catalog id 批量改写到新 id)。

- 响应:`{ "items": [{entity_type, old_id, current_id, merged_at}], "next_cursor": "…" }`。v2 面(`/v2/catalog/redirects`)另有 `revoked`:合并被撤销时为 true,`current_id = old_id`;`merged_at` 是该行最后一次变化的时间。
- 客户端持久化 `next_cursor`,下次轮询回传;`next_cursor` 为空表示当前页未满(已追平)。**不受 site 绑定限制。**

### 2.3 `POST /catalog/works/claim` — 作品认领/注册(写)

把一个产品侧作品行认领到一个 catalog work 身份。

- 请求:`{ medium_id, site, product_work_id, display_name, olang?, content_rating?, anchors?[{source_id, external_id, level?}] }`。`level ∈ {work, release}`,缺省 `work`。
- **锚的层级(R3/R5)**:SKU 性质的外部 id(**DLsite workno**、VNDB release)锚 **release**,作品性质的(Bangumi subject、VNDB vn)锚 **work**。同人站以 dlsite_id 认领时须传 `level:"release"`。
- 语义:锚查找**跨 work/release 两级**——release 级锚经 `catalog_release.work_id` 回溯其 owning work。三分支:
  1. **锚命中未认领 work**(site=NULL)→ 认领成功(填 site/product_work_id、stub→live),该 work 既有身份资产(EG ref / credits / labels / releases)**全数继承**;
  2. **锚命中已被他站认领的 work** → **409 冲突**,响应带**结构化归属**(见下),调用方只记 link 不抢占;
  3. **锚无命中** → 铸新 work;其中 `level:"release"` 的锚落在**新建的 release** 上(绝不落 work),从而与后续按 release 锚去重的导入**天然同一身份**,不产生分裂。`work` 级锚落 work。
- 响应 `{ work_id, created }`,`created=true` 表示新铸。
- **幂等**:同一 (site / product_work_id) 重复 claim 收敛到同一 `work_id`。
- **冲突 409**:house 信封 `{code, message, data}`,`data = { work_id, owning_site, owning_product_work_id? }`——`work_id` 是锚已解析到的 catalog work,`owning_site`/`owning_product_work_id` 是占坑方。绝不抢占他站身份。
- ⚠️ **site 绑定要求(写端点独有)**:见 §4。

### 2.4 `GET /catalog/works/by-anchor?source=&external_id=` — 锚反查读穿(只读)

产品站拿一个外源 id 读穿到 catalog 作品。`source` 对 `catalog_source` 注册表校验(即白名单:dlsite/vndb/bangumi/erogamescape/…);命中 **work 级或 release 级锚**均可(release 锚回溯其 work;`exact` 优先、work 级优先破平);未命中 **404**。

- 响应 `data`:`work`(id/medium/display_name/olang/content_rating/status/**site 认领态**)+ `titles`(official/alias/abbreviation/search_hint;**被编辑面压制的标题行不出任何读面**——`edit_suppressed_row` 负知识按内容派生键排除,行本身仍留在表里由 importer 所有,标题搜索与搜索索引同规排除)+ `releases`(每个含 kind/模糊日期/**主平台码 `platform` + 全平台数组 `platforms`(step 96,空则省略)**/各自 `anchors`)+ **`labels`(经 work_label 归属边,含 label 自身 kind + 归属 kind)**+ **`refs`**+ **`characters`(花名册投影)**+ **`intro`(多语言简介,媒体聚合读面)**+ **`covers`(封面集,含竖版,媒体聚合读面)**+ **`screenshots`(截图集,媒体聚合读面)**+ **`ratings`(评分集,源原生刻度,媒体聚合读面)**+ **`tags`(内容标签集,原样 folksonomy,媒体聚合读面)**+ **`popularity`(热度计数集,源原样计数,媒体聚合读面)**+ **`playtimes`(时长估计集,分钟归一,媒体聚合读面)**+ **`series`(系列归属,step 94)**+ **`platforms`(作品级平台集,step 96)**。
- **`refs` 块(消费面)**:把本作品**全部 exact 锚**(work 级 + release 级)拍平成一张表,每条 `{ source, external_id, level(work|release), release_id? }`(`release_id` 仅 release 级)。用途:渲染 DLsite/EG 外链、展示跨源身份链。**只出 exact 档**——`probable` 是审核泳道内部态、`related` 是非身份链接,均不入 `refs`。**`relations` 块(wave 104)**:work↔work 关系边(sequel_of/fandisc_of/remake_of/collects/shares_character…)按本作品视角单行双向渲染(对向短语按 is_symmetric 解析),对端身份字段随行(id/display_name/medium/content_rating/site);S2S 详情**恒带**(r18 端原样,内部面不设门),公开面 include=relations 且 **r18 端由 `nsfw` 参数门控**(wave 104 起由调用方传参决定;wave 213 波 3 曾在此加一道 NSFW 能力位闸,该能力位已于 2026-08-25 退役,`nsfw=true` 对任何持 key 的调用方直接生效。**不传 `nsfw` 的请求逐字节不变**,这条契约从始至终没动过)。**v2 2.48.0(2026-10-13)起**,关联端的 `cover`(对端自己详情页上的竖版封面,nsfw 门控与对端详情相同)和 `release_date`/`release_date_precision`(对端最早的有效发行,与作品列表口径相同)都有值,下游渲染关联卡片和排序不必再按 id 批量补查。
- **`characters` 块(花名册,step 46;spoiler step 47)**:`work_character` 出演边 **∪** VA credit(`catalog_credit.character_id`)的**并集**——每条 `{ character_id, display_name, latin, gender, kind, spoiler, image_hash, figure_hash, va[{credit_name_id, name}] }`。合并语义:有出演边者 `kind`/`spoiler` 从边取;**credit-only 角色**(仅有 VA credit、无出演边,如 VNDB 路 credits)也出,`kind=0`/`spoiler=0`;`va` 列出为该角色配音的**全部**名义(同名义多 credit 去重)。**`spoiler`**(0=none/1=minor/2=major)= 该角色在此作出场的剧透档;排序:主角优先(kind 有序 main→secondary→appears→unknown)后按 display_name;`va` 内按 name。**`kind` / `spoiler` 是共识值 + 人工覆盖(wave 10/R2c-2)**:`uq_catalog_work_character` 不含来源列,一对 (work, character) 全库只有一行,三个 importer 只 `ON CONFLICT DO NOTHING`(先写者定调),其后每次合并的 survivorship 又把另一侧并进来(`kind=0` 时提升、`spoiler` 取大)。**因此旧契约那句「VNDB `chars_vns.spoil`;Bangumi/EG 边恒 0」是假的**——生产 7,617 条 EG 行带非零 kind、29 条 bangumi 行带非零 spoiler,而这两个 importer 结构上写不出这些值;`matched_by` 记的是谁 INSERT 了这一行,不是谁写了它现在的值。两列**现已是可编辑内容字段**(编辑字段键 `catalog.work.roster`,元素 `{character_id, kind, spoiler}`,**只改既有出演边、不可新建也不可删除**):人工写入在该行上盖 `field_provenance` 戳,此后合并的 survivorship **不再顶掉它**(把 spoiler 调低到 0、把 kind 改回 unknown 都会活下来)。**被压制的出演边不出任何读面**(伴生字段 `catalog.work.roster.suppressed`,负知识按行身份键 `roster:<character_id>` 排除,行本身仍留在表里由 importer 所有):被压掉的角色若还有 VA credit,仍以 credit-only 形态留在并集里(`kind=0`/`spoiler=0`/**不带 `identity`**);没有 credit 就整个消失。**`identity`**(`omitempty`)= 该出演边的行身份键,回显即可、**不要自己拼**;它的**在与不在本身是一条读面语义**——带 `identity` ⇔ 该角色因出演边出现、可被压制;不带 ⇔ credit-only 角色,要动它去 `GET /catalog/works/{id}/credits`。这同时把过去「`kind=0` 到底是 credit-only 还是有人设成 unknown」这个不可分的问题分开了。**链接可见性铁则**:`va` 只暴露 credit_name 名义本身(名义永远可见),**不做任何 person 展开**(person 聚合才受政策辖制)。**压制的连带代价(wave 08/R2c-1)**:并集的 credit 半边同样排除被压制的 credit 行,于是压掉一条 VA credit 会让该角色的 `va[]` 少一条;若该角色是 **credit-only**(只有 VA credit、无出演边),**该角色整个从花名册消失**——这是「读路径统一排除被压制行」的正确后果,不是并集的例外。花名册面**不提供压制入口**(`va[]` 是 `SELECT DISTINCT`,一行对应 1..N 条 credit,故不下发 `identity`);要压一条 VA 请去 `GET /catalog/works/{id}/credits`。空花名册序列化 `[]`;角色 **`image_hash`=胸像**(step 48 VNDB 波 + 167 §10 Getchu 波),**`figure_hash`=全身立绘**(167 §11 Getchu 波)——**两者是不同资产、互不回落**:`image_hash` 按 256×360 `cover` 渲染,`figure_hash` 必须按自身比例渲染(preset `character_figure`,`inside`),裁进竖框即毁。两列均可缺省。
- **`intro` 块(多语言简介,媒体聚合读面 step 52;治理契约 refs/proj/51,**读面于 W1-pre 本体化** refs/proj/140)**:统一形状 `[{ lang, intro, source_id, machine? }]`,一语言一元素。**一条原生泳道,认领与无体作品同规**:恒读 `catalog_work_intro`,一语言多源时**先按 `provenance` 升序(源行 0 优先于机翻行 1),源行中人工泳道(user=1 / curated=12)优先,再按 `source_id` 升序**取一(`editspec.IntroFoldOrderSQL`),元素按 lang 排序。**桥接已退役**:认领作品的简介曾在读时从 galgame body 的四语言列 pivot 出来(bridge-not-copy),W1-pre 的镜面步 `wikirescue` **步 q** 把其中 **ja/en 两语言逐字物化**进 `catalog_work_intro`(`source_id`=galgame_wiki(12)=复刻桥归因、`provenance=0`;空白判定按 trim、存的是**原始列值**),读时桥随即删除——线上字节不动(全认领人口 SQL 对拍 0 差异)。**`zh_cn`/`zh_tw` 不物化**(2026-07-29 用户拍板①:wiki 的 zh 正文本身是无上游的译文,终档 dump 封存,后续 intromt 波以 ja 原文直翻回填)——认领作品的中文简介因此**在翻转时消失,这是有意变更**(实测 21,303 行 / 19,700 部作品),非缺陷。镜面步每日跟随 wiki 侧编辑直至 W1 表族退役,其后 catalog 编辑面持有该列。`source_id` 引用 `catalog_source` 注册表(归因,§8.C)。批量:一批 `catalog_work_intro`,非逐 work。空序列化 `[]`。
  - **`machine` 标记(机翻 step 75,refs/proj/75)**:`catalog_work_intro` 的机翻行(`provenance=1`)在读面元素上带 `machine: true`,源/桥接行**省略**该字段——机翻文本**永不冒充源数据**,消费端可渲染「机翻」徽标。机翻行**填缺语言**落地(ja→zh-Hans):仅当该 work **无任何 `zh-Hans/zh-Hant` 源行**(`provenance=0`)时写;它译的是读面按同一排序选出的那条 ja 行,并沿用其 `source_id`(归因=译自该源;其他来源上的 zh-Hans 机翻行同事务删除),另记 `src_hash=sha256(源 ja 文本)`(源文变则重译)与 `mt_model`(问责)。新源/人工 zh 落地后,上面的 provenance 升序令读面**自动优先源行**、机翻行退居遮蔽(shadow-never-delete)。**两条人口泳道**(`cmd/intro-mt --population`):`bodyless`(catalog 原生作品,step 75 试点,top-5k 已饱和)与 `claimed`(wiki 面作品——拍板①弃 wiki zh 后,以步 q 物化的 ja 行(source_id=galgame_wiki)直翻回填,机翻行同键归因 galgame_wiki);零 ja 行的作品(正文只在 wiki zh 列者)不在候选内,待假名归位波补 ja 后由同一 fill-missing 幂等自然收编。源料:step 52 VNDB `vn.description`(en)、step 55 DLsite、step 57 Bangumi summary(原样存,不清洗)、步 q wiki ja 物化行。
  - **机翻守门(2026-11-21)**:源文**无可译内容**(只有链接/站点名、标点、`<br />`,或从站点页面抄来的界面文字,如 VNDB 的「Nobody has voted on this visual novel yet...」)时不送模型,该实体已有的机翻行一并删除;一语言里排第一的 ja 行无可译内容时改译下一条可译的 ja 行,都没有才译 en。模型的回答不是译文(向请求者喊话「请提供原文」、复述系统提示词、通篇不含汉字、比原文膨胀一倍以上)时**拒收**:不落库,删掉该实体已有的机翻行,并在 `catalog_intro_mt_rejection` 记下 `(表, 实体, src_hash)`,30 天内不再重问;已落库的这类行由每夜泳道自动重译,重译仍不合格即删除。编辑面同规:`*.intros` 里任一语言无可译内容时整条 422;ja 或 en 原文被改动时,同实体 curated 来源上的机翻行随保存删除。`intro-fresh` 每 20 分钟对 2 小时内写过的简介跑一次机翻与安全判定,保存后约半小时内出现在两面上。
- **`covers` 块(封面集,含竖版,媒体聚合读面 step 53;治理契约 refs/proj/51)**:统一形状 `[{ id, image_hash, kind, portrait_pinned, sort_order, sexual, violence, source_id, vote_count }]`,一封面一元素,claimed/bodyless 归并后消费者无感来源;按 `(sort_order, image_hash)` 排序。**竖版**由 `portrait_pinned=true` 挑出——kungal/moyu 重构读此值即得竖版封面。**桥接归并**:**claimed 作品**(`site='galgame_wiki'`)封面**读时桥接**自 `galgame_cover`(kind/portrait_pinned/sexual/violence 原样),`source_id` 由 `galgame_cover.source` 文本映射到 `catalog_source`:`''`→**galgame_wiki**(12,wiki 用户上传=首方 body)、`vndb`→vndb(2)、`bangumi`→bangumi(3)、`upscale`→**upscale**(13,本波新增的首方 AI 放大衍生源);**绝不复制**进 catalog 原生行,桥接读**不重传字节**(galgame 封面永住 galgame_wiki image scope)。**bodyless 作品**(`site=''`)读 `catalog_work_cover` 原生行(字节住 catalog image scope)。**严格 XOR**:claimed 只读桥接;galgame 封面空 = `covers` 空 `[]`,**不回落**原生行(即便存在被遮蔽的原生行也不读——shadow-never-delete §8.B)。批量:claimed 一批 `galgame_cover` + bodyless 一批 `catalog_work_cover`,非逐 work。空序列化 `[]`。**字节纪律 §4**:catalog scope 图(bodyless 封面+立绘)由 `catalog-image-refping` 保活,其全集含 `catalog_work_cover` **全部行(含被遮蔽行)**,漏计遮蔽行 = GC 吃活图(66k 同类);galgame scope 图(claimed 桥接封面)由 `galgame-image-refping` 独立保活。**bodyless 封面数据**:EG(bodyless 主锚 5,844)无任何封面字节(纯统计站,零图列),DLsite(6,102 release 锚)`product_json` 虽带封面 URL 但需从外部 CDN 抓 ~6k 图另立字节波——本波只交付 schema+读面+refping 管线,bodyless 封面数据留待「确认更好 bodyless 封面源」后续波(诚实,不硬凑)。 **桥接余额(W1-pre 收官后)**:封面与截图是**最后两条读时桥**——标题/简介/tag+安全轴/评分/热度/展示轴六面已于 refs/proj/140 全部本体化,这两条按 W2 的既定交接机制留给 W1:原生行 W2 已铺好,桥退即翻转。 **`id` 与投票投影(wave 175)**:`id` 即 `catalog_work_cover` 行 id——用户面的投票端点(§4.1)寻址的就是它;`vote_count` 是该封面的**最佳封面票数**。**本读面不带 `voted`,也不再收 `?uid=`(wave 181)**:那是一个被断言的观看者,而票数是公共的、`voted` 是私人的——「我投没投」只在用户面(§4.4)对着已验令牌回答。**票参与竖版封面选举(spec 2.75.0 起)**:票**仍不改 `covers[]` 排序、不写 `sort_order`/`portrait_pinned`**,但 v2 `cover` 竖版槽按「编辑的钉子 → 票数严格第一的封面(并列则都不算)→ 官方封面阶梯」选出,导入任务打的机器钉压不过票;每一步都在作品既有的 `sexual` NSFW 门之内,票数第一按读者可见的封面计。**编辑通过目录编辑器上传的封面(curated 行,`field_provenance.image_hash` 带人工戳)视同钉住**:排在明确的钉子之后、票数与官方封面之前(spec 2.89.0);**其余站内上传封面(source user / 未带戳的 curated 旧 wiki 行 / upscale)只在作品没有任何官方封面图时参选**,编辑钉住的除外;**`ai_redraw`(24,首方 AI 重绘/放大衍生,由 `cmd/import-ai-covers` 写入并打机器钉)不算站内上传**,它顶替横版或长边不足 1080px 的官方封面,作品一旦有读者可见的、长边 ≥1080px 的官方竖版即让位(编辑钉住的除外,spec 2.78.0);`cover_art_all_explicit` 触发器按同一集合定级。因此 `portrait_pinned=true` 不再等于作品的竖版封面,下游请读 `cover`。票数按整页封面 id **一次 GROUP BY** 聚合(非逐封面)。
- **`screenshots` 块(截图集,媒体聚合读面 step 54 + 125;治理契约 refs/proj/51 + refs/proj/125)**:统一形状 `[{ image_hash, caption, sort_order, sexual, violence, source_id }]`,一截图一元素;**排序(wave 188 起)= `(source_id, sort_order, image_hash)`**,即**同源行连成一块、块与块不混排**——`sort_order` 只在**单源内**有意义(每个回填器都从 0 自编号),跨源按它排等于把两条互不相干的序列交织起来、伪造一个没人写过的顺序。消费者**按 `source` 分组**渲染画廊(每个 `source` 一段),这也正是这个序给出的形状。与 `covers` 同构,差异:截图带 `caption`、无 `kind`/`portrait_pinned`。**双泳道归并((facet, source) XOR,125 修正,取代旧的整 facet XOR;与 tags/popularity 同规)**:对 screenshot facet,**每 (work, source) 只有一条泳道**——**wiki 桥接泳道**(`galgame_wiki`=用户上传、`vndb`=sync)恒**读时桥接**、绝不物化;**catalog 原生泳道**(`dlsite`)恒读 `catalog_work_screenshot` 原生行;两泳道各带 `source_id` 归因,claimed 读面 = 桥接 ∪ 原生。**wiki 桥接泳道(仅 claimed)**:**claimed 作品**(`site='galgame_wiki'`)截图读时桥接自 `galgame_screenshot`(caption/sexual/violence/sort_order 原样),`source_id` 由 `galgame_screenshot.source` 文本映射到 `catalog_source`:`''`→**galgame_wiki**(12,wiki 用户上传=首方 body)、`vndb`→vndb(2)(截图源域仅此两值;未知值兜底 galgame_wiki);**绝不复制**进 catalog 原生行,桥接读**不重传字节**(galgame 截图永住 galgame_wiki image scope)。**catalog 原生泳道(所有作品,claimed 与 bodyless 一视同仁)**:读 `catalog_work_screenshot` 原生行(UNIQUE (work_id, image_hash);字节住 catalog image scope;55 回填 bodyless + **125 回填 claimed**:DLsite exact **release** 锚 × 本地镜像 `image_samples[]`)。**125 放开 claimed**——dlsite 是 catalog 原生源,claimed 的 DLsite 商店样图不再因认领态隐没。**写侧靶向(wave 188 用户 2026-08-07 拍板,推翻 125 的「兜底不补充」)**:**逐源补缺(per-source fill-missing)**——对每条源泳道,一个作品是候选**当且仅当**它有该源的 staged 图、且 `catalog_work_screenshot` 上**没有该源的行**(`NOT EXISTS ... AND source_id = <该源>`);claimed 与 bodyless **一视同仁**,`source=dlsite` 的限制随之作废(`getchu` 泳道同规,`internal/jobs/getchumedia`)。**理由**:vndb 行是**游戏截图**、dlsite/getchu 行是**官方样例 CG**——语义不同的两类图,且读面按源分块展示,故第二条泳道是**补充**而非对策展画廊的稀释。旧规「只写桥接空 + 原生空的作品/样图是『什么都没有』的兜底,不是真截图的补充」**整条作废**。跨源**同字节不重复入库**:`(work_id, image_hash)` 唯一键在写时挡下,先写者保留其 `source_id` 归因。intro/cover facet 不随之放开——intro 仍是**跨源整语言**补缺(一个读面不出现两条同语言简介),cover 对 claimed **照旧整 facet XOR 拒写**(读时桥接)。旧「claimed 只读桥接、不回落原生」**整条作废**:claimed 的原生行是读面一等公民。**两泳道按 `(work_id, image_hash)` 去重,桥接行领先并获胜**(128 裁定,取代 125 的「不去重」):**绝不按 source 过滤**——**wiki 退役抢救**(`internal/jobs/wikirescue`)把 `galgame_screenshot` 物化进 `catalog_work_screenshot`(`source_id=galgame_wiki`)以熬过 galgame 表族折叠,把 wiki 源从原生泳道滤掉等于抹掉抢救成果;去重消掉的是**同一张图两现**——桥接与抢救行并存的窗口内同一 image_hash 会两泳道各有一行,而那是**一张截图**,桥接行(现役 body)获胜,桥接退役后原生行即全部真相、原样浮出。另两个写手不产生重复:回填器(dlsite/getchu)wave 188 后按**逐源补缺**取候选,但写侧仍受 `(work_id, image_hash)` 唯一键约束,与既有行**同 hash 即不入库**;bodyless 作品带着 step-54 原生截图**被后来的认领就地收编**(§8.B shadow-never-delete)时,那些是**不同的图(不同 hash)**,与 wiki 体截图同列正是 125 所求。批量:claimed 一批 `galgame_screenshot` + 全部作品一批 `catalog_work_screenshot`,非逐 work。空序列化 `[]`。**字节纪律 §4**:catalog scope 图(**全部** `catalog_work_screenshot` 行 = bodyless + claimed 原生截图,加封面+立绘)由 `catalog-image-refping` 保活,其全集**不设认领态过滤**,含**被遮蔽行**,漏计 = GC 吃活图(66k 同类);galgame scope 图(claimed **桥接**截图)由 `galgame-image-refping` 独立保活——两把 refping 按**字节所在 scope** 分工,不按认领态分工。**W2 图字节退役后**(数据层退役轨,`internal/jobs/wikirescue` 步骤 m/n/o):wiki 的封面/截图行整表投影进 catalog 原生表,且这些哈希在 `image_site_usage` 上**增记一条 `site='catalog'` 归属行**(只增不改、绝不动 `galgame_wiki` 行),于是 `catalog-image-refping` 自然接管保活;字节本身一张图全站一行、归属才分站,故「加一个 owner」不搬字节、不重传、不碰 galgame_wiki image key。 **桥接余额(W1-pre 收官后)**:封面与截图是**最后两条读时桥**——标题/简介/tag+安全轴/评分/热度/展示轴六面已于 refs/proj/140 全部本体化,这两条按 W2 的既定交接机制留给 W1:原生行 W2 已铺好,桥退即翻转。
  - **`sexual` / `violence`(封面与截图共用的安全轴)**:`sexual` 是**逐图有效分级** 0/1/2(0=干净 / 1=内衣·泳装 / 2=裸露或性行为),**不是作品分级**——同一部作品的两张图取不同值是正常的。**三条来源**:**vndb 行** = VNDB 社区**逐图**投票(原样桥接/物化);**curated / user 行** = 运营与用户手填;**其余每一个源**(bangumi/dlsite/getchu/upscale/steam…**以及将来新增的任何源**)= 机器摄入行,值由图床的视觉分级阶梯映射而来——`images.review_labels->'grade'.level`(0=干净 / 1=内衣 / 2=裸露 / 3=性行为,闭合是非题阶梯,覆盖全库 99.9997%)按 **`0→0, 1→1, 2→2, 3→2`** 落到本轴(catalog 轴不区分「裸露」与「性行为」,两者同为最强档)。**作品级临时值**:各 importer 插入新行时按**作品级**分级盖一个保守临时戳(DLsite age / Getchu content_rating / bangumi 恒 0),写路径一律 OnConflict DoNothing,故该戳**只对全新行生效、永不覆盖已有行**;`cmd/sync-image-grades` 每晚(cron `image-grade-nightly`:先增量分级新图,再传播)把**机器源行**刷成逐图分级,人工三源(vndb/curated/user)**永不改写**。一张新图因此最多保持一个夜晚的作品级临时值。**教训**:把这个临时戳当成逐图终值来读,曾把约 2.35 万张干净图当色情糊在论坛上。`violence` 则**只有 vndb 行有意义**(同为社区逐图投票)——**不存在任何自动暴力分级**,机器源行恒 0,而本语料的真实基率约 0.03%,所以 0 的意思是「本源没有这个轴」,不是「已判定为无暴力」。**封面读面的裁剪线 = `sexual >= 2`**(`model.SexualExplicit`,与 repincovers 钉图 job 的 `nsfwSexualFloor` 同一条线;门 = `请求 nsfw && 作品展示轴`,展示轴按 `model.DisplayLimitKey` 分类——认领读 `display_nsfw`、未认领回落年龄轴):sexual=1(内衣·泳装级)对所有读者可见。曾经读面藏 `>=1` 而钉图 job 钉 `=1`、且未认领行被裸读恒 false 的 `display_nsfw` 挡死,两处不一致合起来让热门列表约四分之一的作品 `cover: null`(2026-08 论坛报障)。
  - **实体图的 `*_meta`(公开面加法)**:实体面的图此前只发一个 hash / URL,尺寸、thumbhash 与分级一概没有——消费端渲染角色胸像/立绘、人物照片、厂牌 logo 时既留不出宽高比也读不到分级。现每个实体图槽旁并置一个可选对象 `{width?, height?, thumbhash?, sexual?, violence?}`:`characters/{id}` 与作品花名册行的 `image_meta` / `figure_meta`、`names/{id}` 的 `photo_meta`、`labels/{id}` 与 `labels` 列表行与 `labels/{id}/relation-graph` 节点的 `logo_meta`。**既有字符串键一字未动**(`image` / `figure` / `photo_hash` / `logo_hash` 照常),对象纯属加法。值取自图床 `POST /image/meta-batch`(每个响应一次批量查询,与封面/截图共用同一次);**查不到即整个对象缺席**,读面照常作答——元信息是增益,不是可用性依赖。
    - **`sexual`** = 该图的机器分级,与上面作品媒体轴**同一把尺**(`images.review_labels->'grade'->>'level'` 按 `0→0, 1→1, 2→2, 3→2` 折算)。**缺席 ≠ 0**:缺席 = 尚未评级(刚上传、夜间 grader 还没跑到),`0` = 已评级且判为安全。
    - **`violence`** = 该图的暴力档,**本波恒缺席**:逐图暴力数据只有 VNDB 社区投票一处,而那批图走的是作品媒体面(`covers` / `screenshots` 的 `violence` 列 = 有记录的社区/人工判定,`0` = 该源没有这个轴、不是「已判定为无暴力」);自动暴力分级实测不可用,实体图上因此没有任何可断言的值。字段先立,语义钉死为「**缺席 = 无已知判定**」。
- **`ratings` 块(评分集,媒体聚合读面 step 58a;治理契约 refs/proj/58 Facet A,**读面于 W1-pre 本体化** refs/proj/140)**:统一形状 `[{ source_id, score, vote_count, rank? }]`,**一源至多一元素**,按 `source_id` 升序(vndb=2 → bangumi=3 → dlsite=4 → erogamescape=5 → nextmoe=19 → howlongtobeat=20)。**score 恒为源原生刻度,绝不归一**(58 拍板):`vndb` = 1-10 **贝叶斯评分**(VNDB 的 `c_rating`;算术均值 `c_average` 在详情面的 `stats.average`)、`bangumi` = 0-10 **均值**、`dlsite` = 0-5 **星均值**(两位小数)、`erogamescape` = 0-100 **中央值**、`nextmoe` = 1-10 **贝叶斯平滑均值**(两位小数;`(10·m + Σ) / (10 + n)`,`m` 为全网全部评分的均值,1 人起发布,无评分即删行;来源 = §4.7 的 `catalog_user_work_rating`,写入即时刷新本作、每夜 `aggregate-user-ratings` 把变动的 `m` 带给其余作品;`stats.average` 为算术均值、`stats.stdev` 为标准差,`distribution` 为 1-10 直方图。2026-10-11 之前是论坛 galgame_rating 每夜直连聚合的算术均值,≥3 人才发布)、`howlongtobeat` = 0-100 **评分整数**(站方 review_score)——语义不同,消费端按 `source_id` 分源渲染。`rank` = 源内排名,源无此概念(VNDB meta/DLsite/EG)或该作未入榜(Bangumi rank 0)时缺省。**一条原生泳道,认领与无体作品同规**:恒读 `catalog_work_rating`(UNIQUE (work_id, source_id))。**四张 meta 表的读时桥已退役**:认领作品的评分曾在读时从 `galgame_{vndb,bangumi,dlsite,eg}_meta` 桥出,W1-pre 把四条泳道逐字物化——**vndb 归镜面步 q/s 家族的步 s**(`score = rating/10`:meta 存的是 kana 线上刻度 10-100,÷10 得 VNDB 自身展示的 1-10 刻度,**同源解码非跨源归一**;以 float64 计算后按最短往返存,读回即桥的同一个 double),**bangumi/dlsite/eg 归一次性收编步 t**,此后由 `workratings` importer 持久保鲜(本波拆掉了它的 claim 闸,认领与无体作品在其眼中平权);**vndb 泳道自 wave 206 起也归同一个 importer**——此前只做过步 s 那一次物化,`src_vndb` 每周重新入库后**没有任何东西回刷 vndb 分数**,20,892 行自 2026-07-31 起冻结;新泳道 `score` = `src_vndb.vn.c_rating / 100`,即 **VNDB 站上那个头条数字**(贝叶斯平滑后;与冻结行逐行对拍,20,890 行中 17,400 行完全相同,其余为期间漂移,平均偏差 0.005),未平滑的算术均值 `c_average` **不进 `score`**,而是作为 `stats.average` 并置(见下);`vote_count` = `c_votecount`;**步 t 不进每日链、W1 终扫也不跑**(importer 的值更新鲜,回写 meta 旧值=倒退)。**「无分」恒为缺席、绝不假 0**——物化时逐字复刻桥的过滤:vndb `rating IS NULL`(wave 206 起同时排除 `c_votecount = 0`——一票没有的「评分」不是分)、bangumi `score<=0`(未评分)、dlsite `rate_average_star IS NULL` 或 `rate_count<=0`(不足 ~5 票不公开,星数与票数恒同现同缺)、EG `median IS NULL`(EG 的 0 是真实低分,NULL 才是无分)——一条都不出行。全认领人口 SQL 对拍 0 差异。批量:一批 `catalog_work_rating`,非逐 work。空序列化 `[]`。纯 DB 零字节——无 refping 事。
  - **按单源评分排序(2026-10-13,spec 2.47.0)**:`/v2/catalog/works` 收 `sort=rating_bangumi|rating_vndb|rating_erogamescape|rating_dlsite|rating_nextmoe`,只降序,走检索通道(与 `popularity` 同:可叠加 `tag_id`/`company_id`/`olang`/日期/`content_rating`/`exclude_tag_*`/`facets=`/`page=`/游标;`ids=`/`refs=` 批量通道照旧按 id)。**排序值是索引里的派生字段 `rating.<source>`,由每夜 `reindex-catalog` 写入,ratings 块本身不变**:bangumi / erogamescape / dlsite 按 `(10·m + n·score) / (10 + n)` 收缩(`n` = vote_count,`m` = 该源在已索引作品——galgame、live、未删——上的 score 平均,每晚重算;`10` = `model.RatingPriorVotes`,与 nextmoe 聚合同一先验票数);vndb 与 nextmoe 的 score 本身就是贝叶斯值,原样排序,不再二次收缩。该源无评分的作品排最后,同值按 id 升序(works 索引为此新增 `catalog_id`)。`/v2/catalog/works` 的 `sort=rating_*` **仍是单源排序、不合成跨源总分**;跨源共识分自 2026-11-01(spec 2.82.0)只在 `/v2/catalog/rankings` 上提供,见 §11——58 号「不合成跨源总分」的拍板在那里被推翻,「score 恒为源原生刻度」保留。2026-09-26 生产副本上 `m` ≈ bangumi 5.88 / erogamescape 62.5 / dlsite 4.08,三源全站前 50 无一部少于 10 票。新字段是增量映射:`EnsureIndexes` 对已有索引 PUT `_mapping`,不升 `SchemaVersion`、不必 `-recreate`,一次普通 reindex 即填值。
  - **评分详情(wave 205 建面,wave 206 补齐四源;详情面独有)**:`ratings` 的元素在 **work 详情响应**里可再带两个可选字段,供消费端点开单源做可视化;**列表面的 `?include=ratings` 块永不携带**(一页 50 条只为一个不一定打开的弹窗付费)。① **`distribution`** = 投票直方图 `[{ score, count }]`,`score` 为**该源自己的刻度**(与 `score` 同规,绝不归一)、**按 score 升序**、**稀疏**(某档无票即无元素)。**排序由服务端负责**:库里按 `{"<档>": 票数}` jsonb 存,而 `"10"` 作为文本排在 `"9"` 之前,消费端自己遍历对象键会把 1-10 刻度的最高档摆到中间。② **`stats`** = `{ average?, stdev?, min?, max? }`,与 `score` 同一投票总体的离散度。两个字段都**缺席即无**,`0` 是真值(EG 的最低分就是 0)。

    **逐源能力矩阵(wave 206 起四源全有 `distribution`;2026-08-28 起 howlongtobeat 为第五源)**:

    | source | `distribution` 档位键域 | 直方图口径 | `stats` |
    |---|---|---|---|
    | `bangumi`(3) | `"1"`…`"10"` | dump 的 `score_details`,**与 `vote_count` 同源**——后者本就是它逐桶加出来的 | 无 |
    | `dlsite`(4) | `"1"`…`"5"` | `rate_count_detail`,**与 `vote_count` 同源** | 无 |
    | `erogamescape`(5) | `"0"`,`"10"`,`"20"`,…,`"90"`,`"100"`(十分位**下取整**:0-9→`"0"`、90-99→`"90"`、恰好 100→`"100"`;**`"0"` 是真档**,EG 的最低分就是 0) | 镜像 `reviews` 表**快照**(`tokuten IS NULL` 的纯留言行不计) | `average`/`stdev`/`min`/`max`,取自 `games` 同一行的 `average2`/`stdev`/`min2`/`max2` |
    | `vndb`(2) | `"1"`…`"10"` | VNDB **另发的每日投票 dump**(`vndb-votes-latest.gz`),站内 10-100 刻度每十分并一档 | `average`,即 `c_average`(未平滑算术均值,与 `score` 所取的贝叶斯 `c_rating` 并置) |
    | `howlongtobeat`(20) | `"5"`,`"10"`,…,`"100"`(五分位档,稀疏) | 游戏页 `userReviews` 直方图,**与 `vote_count`(review_count)同源** | 无 |
    | `nextmoe`(19) | `"1"`…`"10"` | 论坛 overall 逐档计数,与 `vote_count` 恒等 | `average`(同 score)+`stdev` |

    **两条口径警告(契约事实,不是待修的 bug)**:**EG** 的柱子来自 `reviews` 镜像快照,而 `score`/`vote_count`/`stats` 来自 `games` 行——**两张表各走各的同步游标**,故各柱之和**可能不等于** `vote_count`(两个方向都可能);**VNDB** 的柱子来自公开投票 dump,该 dump **排除私密列表用户的票**,故各柱之和**恒 ≤** `vote_count`(实测 v97:22,415 / 23,678 ≈ 94.7%)。**消费端一律把「各柱之和」当作这张直方图自己的分母**——不要用 `vote_count` 去归一化柱高,也不要把两者的差额当成缺失数据补一根柱子上去:那是两个总体,不是同一总体的两次测量。VNDB 侧还有一条:某作品**有 `score` 但没有 `distribution`** 是正常态(投票 dump 只覆盖有公开票的 vn),缺席即无。
- **`tags` 块(内容标签集,媒体聚合读面 step 58b + T2;治理契约 refs/proj/58 Facet B + refs/proj/70 §3/§8,**读面于 W1-pre 本体化** refs/proj/140)**:统一形状 `[{ name, count?, source_id, spoiler, sexual, canonical_id?, tier?, kind? }]`,一 tag 名一源一元素,按 **`(count DESC, name ASC, source_id ASC)`** 排序(高票在前;`name` 为**字节序**——该序原由 Go 排序产生,下沉进 SQL 时显式 `COLLATE "C"` 才不被库 collation 悄悄改掉;`source_id` 破 (count, name) 平)。**name 恒为源原文,原生层不做词表映射/规范化**(58 拍板;仅 trim 首尾空白)——规范层(step 74)在其上加**加法覆盖**(见下),原生 name/count/source_id 永不改写。`count` = 该 tag 在源上的票数,源无票数概念时**缺省**(整个 wiki tag 层无票数;bangumi moderated meta_tags 亦 count=0)。**内容标签与 `labels` 严格分离**:`labels` 是归属词汇(组织责任,brand/publisher/circle/group),**tags 绝不入 `catalog_label`**(词汇红线)。**一条原生泳道,认领与无体作品同规**:恒读 `catalog_work_tag`(UNIQUE (work_id, name, source_id))。**wiki 桥接泳道已退役**:认领作品的 tag 曾在读时从 `galgame_tag_relation ⋈ galgame_tag` 桥出,W1-pre 的镜面步 **步 r** 把 92 万条边逐字物化——`name`=`galgame_tag.name`(**wiki 策展的展示名**,VNDB sync 经 tagMap 英→中本地化,未映射者保留英文原名,用户自建者原样:这批 zh 策展名只存在于此,是这条泳道值得物化而非从 VNDB 重推的原因)、`source_id` 按边自身 `source` 映射(`''`→**galgame_wiki**(12,用户自建)、`vndb`→vndb(2,sync;未知值兜底 galgame_wiki)、`count=0`;镜面步每日跟随 wiki 编辑直至 W1。bgm/dlsite 原生行是 **step 88 / T1 两波 importer 的财产**,镜面步的属权范围把它们整体排除——**一行一个持久写手**是本波红线。**安全轴(A2-1e/R8,W1-pre 落成真列)**:`catalog_work_tag.spoiler`(**逐边**:0=无 / 1=轻 / 2=重,物化时按 `LEAST(GREATEST(spoiler_level,0),2)` clamp——wiki 列是无 CHECK 的 bigint,公开契约只承诺三值词表)与 `catalog_work_tag.sexual`(**逐 tag**:`galgame_tag.category='sexual'`);两列 **NOT NULL 无 default**,folksonomy 行(bangumi/dlsite)由其 importer 显式写 **0/false**——那是「**此源不发布安全轴**」的诚实取值,不是数据库默认值(覆盖不对称是真实的:安全轴只存在于 VNDB 派生词表)。**spoiler 天花板下沉进原生查询**:调用方给上限(`spoiler <= ?`),**S2S 面恒 0**(= 前 A2-1e 时代逐字节同的行为)、公开面由 `?spoilers=0|1|2` 控,只有显式要才看得见剧透边。批量:一批 `catalog_work_tag`,非逐 work。空序列化 `[]`。纯 DB 零字节——无 refping 事。
  - **规范层加法覆盖(step 74,加法零破坏;治理契约 refs/proj/70+74)**:每元素可选带 `canonical_id?`(`catalog_tag.id`)/ `tier?`(`0`=core 核心 / `1`=longtail 长尾 / `2`=hidden 隐藏)/ `kind?`(`0`=content 内容 / `1`=meta 平台属性)。命中规则:按 `(source_id, name)` 批量查 `catalog_tag_source_map`——**桥接泳道与原生泳道皆覆盖**,claimed 的 vndb 桥接 tag(`source_id=vndb`、`name=galgame_tag.name`)与 bodyless 的 vndb tag 命中同一 map 键;命中则带三字段,**未映射则三字段全省**(原样照旧展示)。`source_name` 键:vndb=`galgame_tag.name`、bangumi/dlsite=`catalog_work_tag.name`。**消费端展示策略**(非删数据):`tier` 分层折叠(核心默展 / 长尾折叠 / 隐藏不展)、`kind=meta` 移出内容标签云进属性过滤 facet。本波(70a 确定性切片)只建**跨源(≥2 源)NFKC 精确同名组**(一律 `tier=core`,手钉 meta 名单 `kind=meta`);单源 canonical 名 + LLM 跨源配对 + tier 终标留待 70b,故单源 tag 本波恒未映射。
  - **规范 tag 层级(2026-10-11,屏蔽 tag 的前置)**:`catalog_tag_parent (tag_id, parent_id, origin, note)` 是规范 tag 上的 DAG,一个 tag 可有多个父。`origin=0` 由 `catalog-tag-parents` 任务(每日 21:20 UTC)从 `src_vndb.tags_parents` 投影:每个 VNDB tag 按 `sync-vndb-tags` 落库时同一条名字链(tagMap 名 → 别名 → VNDB 原名,`vndbtagmap.Resolve`)解析到规范 tag,其父 = 最近的、解析到**另一个**规范 tag 的 VNDB 祖先;解析不到的(五个根、未映射的)与解析到同一规范的祖先直接穿过;会闭环的边跳过并计数。任务只让 `origin=0` 的边等于投影,**`origin=1`(人工审核边)从不动**。人工边走 `cmd/tag-parents -curated <jsonl>`(id 与名字双校验,同 tag 合并文件;`add` 遇到已有 VNDB 边则把它背书为 `origin=1`,此后 VNDB 改动删不掉它;闭环拒收;`remove` 只删 `origin=1`)。tag 合并把输方的边改挂到赢方(自环丢弃、重复留一)后再删 tag。读面:`Tag.parents` / `child_count` / `descendant_count`(列表/详情/批量)与详情面 `include=children`(直接子)、`include=descendants`(整棵子树,即 `exclude_tag_tree` 对该 id 额外排除的集合,2.45.0)、`include=ancestors`(全部祖先,2.45.0;节点都带 `parent_ids` 以便画树),均不受 nsfw 闸影响(tag 本身不被闸隐藏,`is_sexual` 随每个引用下发)。生产副本实测:3,014 个 VNDB tag 解析到 2,911 个,2,286 条边,1,860 个 tag 有父、612 个有子,0 闭环;500 个规范 tag(127 个 core)没有 VNDB 来源,靠人工边补。
  - **按 tag 剔除作品 + 账号级屏蔽列表(2026-10-11)**:`/v2/catalog/works`(SQL 与检索两条通道、ids= 批量通道同样生效)与 `/v2/catalog/calendar`、`/v2/me/calendar` 收 `exclude_tag_id=`(精确,最多 100)与 `exclude_tag_tree=`(连同层级里其下全部 tag,最多 100)。语义:带有任一被排除规范 tag 的作品整部剔除——任一来源、**任一剧透等级**都算(屏蔽是为了避开内容,宁可多藏);与其他过滤(含 `tag_id`)取交集,同一 tag 两边都写即为空页,不报错。实现:树在请求时用递归 CTE 沿 `catalog_tag_parent` 展开(词表约 3.5k、无缓存),SQL 通道是一条 `NOT EXISTS (catalog_work_tag ⋈ catalog_tag_source_map … tag_id IN ?)` 反连接,检索通道是 `must_not terms tag_ids`(索引的 `tag_ids` 本就收全部来源全部剧透等级,无需重建索引);月历把剔除并入人口谓词,故本页、total 与 meta 月份导航一致,带剔除的 bounds 不进共享缓存(同 FollowedBy)。屏蔽列表 `catalog_user_tag_block (actor_uid, tag_id, mode, client_id, site)`:mode 0=tree(缺省)/1=exact,每人最多 100(与参数上限一致,整张列表总能塞进一次请求);`/v2/me/blocked-tags` 列表/批量 `tag_ids=`/读/PUT(可选体 `{mode}`,已存在则只改 mode)/DELETE,无 scope,只对本人可见。**目录不自动套用**:下游读一次列表、按 mode 拆进两个参数——下游多为应用密钥在后端调用,由调用方拼参数才可缓存。注销账号清掉该表行;tag 合并把输方的屏蔽改挂赢方(两边都有时取较宽的 tree)。
  - **站点自建列表的剔除集(2026-10-11)**:forum 主列表/排行、moyu 资源通道、letmoe 首页走各自本地表、只经 `ids=` 水合,`exclude_tag_*` 够不着。`GET /v2/catalog/tag-exclusion?exclude_tag_id=&exclude_tag_tree=` 返回同参数在 `/v2/catalog/works` 上会剔除的 `tag_ids`(展开后)与 `work_ids`(带有其一的全部未删作品,不分来源/剧透/分级),均升序;下游作品 id 与 catalog 全等,本地 SQL 剔掉 `work_ids` 即与目录一致,有 tag 镜像的站(letmoe)可改用 `tag_ids`。响应只取决于参数,下游按参数集缓存;生产量级:强奸树 12,917、色情内容树 48,620 部。
- **`popularity` 块(热度计数集,媒体聚合读面 step 62;治理契约 refs/proj/62,**读面于 W1-pre 本体化** refs/proj/140)**:统一形状 `[{ source_id, metric, value }]`,**一 (source, metric) 至多一元素**,按 `(source_id, metric)` 升序。**`metric` 词表(可扩,加常量即扩)**:`0`=downloads(购买/下载数,DLsite `dl_count`)、`1`=wishlist(收藏数,`wishlist_count`)、`2`=reviews(书面评论数,`review_count`);`10`=bgm_wish、`11`=bgm_collect(dump 键 "done")、`12`=bgm_doing、`13`=bgm_on_hold、`14`=bgm_dropped(Bangumi favorite 五桶);`20`=favorites(**本站收藏数**,source=`nextmoe`);未来源追加新常量,**绝不改号**。**`value` 恒为源原样计数,绝不跨源相加**(DLsite 一笔销售与 Bangumi 一次收藏是不同单位)——消费端按 `(source_id, metric)` 分源渲染,与评分刻度规则同构。**空值语义**:源未公开的计数**无元素**(DLsite 商业作不公开 `dl_count`——缺席 ≠ 0),源公开的 0 是真实值、**有元素**(刷新回路保持其现势)。**`nextmoe`/`favorites` 是这条语义的唯一例外**:它恒有元素,0 就是「无人收藏」而非「未知」,因为这个数我们永远算得出来——见下。**一条原生泳道,认领与无体作品同规**:恒读 `catalog_work_popularity`(UNIQUE (work_id, source_id, metric))。**`nextmoe`/`favorites` 不进这张表**:它由读路径现算——`SELECT count(DISTINCT owner_uid) FROM catalog_user_folder_item WHERE work_id IN (…) GROUP BY work_id`——因为 `catalog_user_folder_item` 本身就是收藏的正典存储,再上卷一份只会多一个会分叉的答案(对比 playtime:中位数不是计数,所以它需要 `jobs/userplaytime` 上卷)。**私密收藏夹计入**:这是对人去重的聚合,不指名任何人,排除私密夹会把回填进来的绝大多数收藏抹掉,而被它取代的论坛/moyu 两张源表本来也没有逐条收藏的可见性。**dlsite 桥接泳道已退役**:认领作品的 dlsite 三计数曾在读时从 `galgame_dlsite_meta` 的三列 pivot 出来(NULL 列无行、公开的 0 出行),W1-pre 的一次性收编 **步 t** 按同一语义物化,此后由 `workratings` importer 持久保鲜(claim 闸已拆);bgm 五桶自 T2b/102 起本就认领无体同走原生。**易变值刷新**:写路径均为值变才更的 `ON CONFLICT DO UPDATE`——镜像刷新后重跑即刷新。批量:一批 `catalog_work_popularity`,非逐 work。空序列化 `[]`。纯 DB 零字节——无 refping 事。
- **`playtimes` 块(时长估计集,媒体聚合读面 step 91;治理契约 refs/proj/91)**:统一形状 `[{ source_id, minutes, vote_count }]`,**一源至多一元素**,按 `source_id` 升序。**`minutes` 为分钟归一**(摄取侧单位换算:EG 小时×60、vndb `c_length` 原生即分钟、HLTB 秒÷60)——**估计语义仍源原生**(vndb=带票中位、erogamescape=社区中位、howlongtobeat=**Main Story** 中位 `comp_main_med`,缺则均值 `comp_main`),消费端按 `source_id` 分源渲染,不跨源平均。`vote_count`=支撑估计的用户报告数(vndb `c_lengthnum`、HLTB `comp_main_count`;EG 不公布按作品票数→0,真实零)。**本 facet 无 claimed 桥接泳道**(wiki galgame 家族无时长字段)——**所有作品(claimed 与 bodyless 一视同仁)读 `catalog_work_playtime` 原生行**,是 (facet,source) XOR 的退化情形(桥接集恒空,仅原生泳道)。写路径=`cmd/backfill-work-playtime`(EG exact work 锚 × EG 镜像 / vndb exact work 锚 × `src_vndb.vn` / hltb work 锚(exact 或 probable,`rule:hltb-steam`) × HLTB 镜像),值变才更 `ON CONFLICT DO UPDATE`(镜像/dump 刷新→重跑即刷新);理智上限 1,000 小时,超限拒写(镜像存在 10,000h 级脏值)。批量:全部作品一批 `catalog_work_playtime`,非逐 work。空序列化 `[]`。纯 DB 零字节——无 refping 事。**v2 列表面(2026-10-11,spec 2.43.0)**:`/v2/catalog/works` 的列表、`q=` 检索与 `ids=`/`refs=` 批量通道以及月历收 `include=playtimes`,与详情面同形同序;两面的 `view=full` 都不含它,须点名。
- **`series` 块(系列归属,step 94;治理契约 refs/proj/94 选项 B)**:统一形状 `[{ id, name, source_id, member_count }]`,按 series id 升序。**系列是一等实体**(`catalog_series` + `catalog_series_member`,非两两边——O(n) 成员、系列名可寻址):dlsite 泳道首发(`series_id`/`series_name` 原样,UNIQUE (source_id, external_id)),未来 vndb/bgm 系列泳道同表加源。**物化门 = ≥2 个锚定 galgame 作品**(单员系列无读面价值,留镜像);`member_count`=系列内锚定作品总数。**catalog 原生 facet,无 claimed 桥接**(wiki 家族的 galgame_series 词表在其自有读面,永不桥入)。写路径=`cmd/import-work-series`(镜像即真相:系列改名就地更/成员 insert-if-absent+stale delete/跌破门槛整系列删)。空序列化 `[]`。纯 DB 零字节——无 refping 事。
  - **curated 泳道(wave 180)**:同表另有 `source_id=curated`(12)的**人工系列**,`external_id` = `wiki:<原 wiki series id>`——退役的 wiki `galgame_series` 分组当年经一次性种子复原(冻结产物 `refs/proj/180-artifacts`;成员集被单一 dlsite 系列全覆盖者跳过,不建重复分组)。种子 insert-only、二遍零写,跑完即退役,其 cmd 已于 2026-10-14 删除;此后**唯一写者是人工编辑面**(`series_ids` 字段整替换成员、curated 系列可改名);dlsite 系列永不挂人工成员(其导入器 reap 外来成员)。
  - **derived 泳道(wave 184)**:`source_id=derived`(18,trust_tier 1)= **机器推断泳道**——上游没发布、人也没写,由 catalog 自有事实算出来的分组。写者只有 `cmd/build-derived-series`:在 `catalog_work_relation` 的**系列性边子集** `{2 sequel_of, 3 side_story_of, 4 fandisc_of, 6 remake_of, 7 same_series}` 上取连通分量(`6 remake_of` 2026-10-12 加入:另立作品的重制版自动落入原作所在的系列,不必再手补一条 `same_series`),每个分量物化一个系列,`external_id` = `comp:<分量内最小 live work id>`。三条**不重开的边界**:① 只为与 dlsite/curated 现有系列成员**零交集**的分量建系列,有交集的落 worklist 留人工/curated 富化——机器永不改写人的分组;② 巨型分量(≥30)先用强边 `{2 sequel_of, 7 same_series}` 重聚(强边也是联动桥判定里「属于一条线」的依据;`remake_of` 完全不参与联动桥判定——算强边会让 ニトロプラスブラスターズ 这类联动作品不再被剪、把十二神器等系列焊成一块,算弱出边又会把「Stay.」这种「一条边是外传、一条边是重制」的作品误判成桥剪掉),仍 ≥30 的不建、落 worklist;③ reaper 语义可重跑(成员 insert-absent/delete-stale、跌破 2 员整删、`display_name` 每轮由 builder 重算——derived 无人工改名)。**人工恒胜**:编辑面的 curatedOnly 守卫天然拒绝人碰 derived 系列,想要别的分组就在 12 号泳道自己策展。
  - **成员顺序与角色(wave 184,三泳道通用)**:`catalog_series_member` 增两列。`position` smallint NOT NULL DEFAULT 0 = **1 起的阅读序**(按成员最早 release 日期升序、无日期者垫底、work_id 破平;唯一例外是**重制版永不排在其原作之前**——两者同在本系列而日期没把原作排在前面时(原作无日期、同日、或日期倒挂),原作提到重制版紧前),**0 是「尚未定序」哨兵**(184 前的存量值),读面把 0 排**最后**而不是最前。`kind` smallint NOT NULL DEFAULT 0 = 成员在这条线里的角色:0 unknown / 1 main / 2 fandisc / 3 side_story / 4 collection,由**分量内**(两端都是本系列成员)的关系边判:`a fandisc_of b` ⇒ a=2,`a side_story_of b` ⇒ a=3,有边证据但非上述(含 `remake_of` 两端)⇒ 1;**无边证据时 derived 泳道给 1、dlsite/curated 泳道给 0 不硬猜**。排序算法是三处共用的同一实现(`internal/jobs/seriesorder`),供 dlsite reaper 每轮维护、derived builder 物化时赋值、`cmd/backfill-series-order` 回填存量(dry 默认/`--apply`/二遍零写零 touch)。两列是纯函数产物,故日期订正后重跑即可修序;**任何真变更都 touch 相关 work**(117/118/119 口径),二遍必须零写。公开投影 `GET /v1/catalog/series/{id}?include=works` 加法新增 **`members[]`**,与 `works[]` **平行**(同页同序同 r18 过滤,`members[i]` 描述 `works[i]`),元素 `{ work_id, position, kind }`,`kind` 出**字符串键**(`unknown|main|fandisc|side_story|collection`,公开面永不出数字枚举);`works[]` 本身改按 position 排序。2026-08-26 起 series 详情面加法新增 **`work_count`**(同 nsfw 闸下可见的成员数,与列表面同一口径;v2 series 基本形状同步携带)。work 面的 `series` 块与 `series_siblings` 形状不变。
- **`platforms` 块(作品级平台集,step 96;治理契约 refs/proj/96)**:统一形状 `[{ platform, source_id }]`,按 platform 升序。**码 = `catalog_platform` registry 键(vndb 码表 48 枚:win/and/ios/…)**,registry 提供显示名与弃用审计;列本身存 text 码(同 lang 列约定,不 FK)。**平台事实存在两个粒度**:vndb/dlsite 面在 **release 级**(`releases[].platform` 主码 + `releases[].platforms` 全数组——移植是 release 级事实);bgm 面在 **work 级**(Bangumi 把平台标在 subject 上,其无体作品多数无 release 行,1,875/13,293)——本块只出 work 级显式行,消费端按需并集两粒度。**catalog 原生 facet,无 claimed 桥接**。写路径=`cmd/import-work-platforms`(dlsite 泳道:镜像 `product_json.platform` pc→win/android→and/ios→ios,**smartphone/play 为观看器标志非 OS 移植,跳过**,仅 galgame 媒介存根;bgm 泳道:infobox `平台` 经映射表规范化,未映射值计数上报不猜)。幂等:dlsite 写守 platform 仍空,bgm 写 ON CONFLICT DO NOTHING。空序列化 `[]`。纯 DB 零字节——无 refping 事。
- **`refs` 与 `releases[].anchors` 的分工**(两视图并存,面向不同消费者):`refs` = **消费级摘要**(exact-only,产品站直接渲染,无需理解档位);`releases[].anchors` = **质检全景**(逐 release 的全部锚,**显式携带 `link_kind` 与 `matched_by`**,供内部数据浏览器等按档自筛)。产品站消费一律用 `refs`;`anchors` 中出现非 exact 档位时消费端**必须**按 `link_kind` 自筛,不得当身份使用。
- 用途:letmoe 音声读穿页(镜像其 wiki 读穿),社团归属由此获得。`GET /catalog/works/{id}`(§2.7)返回**同一 bundle**(含 `refs`)。

### 2.5 `GET /catalog/works/{id}/credits` — 作品署名(只读)

按 role 分组的署名列表。每组 = role(id/key/name)+ 条目;条目 = 名义(id + lang 分桶名 + latin)+ 可选 character(id+名,VA 用)+ note + source key + **`identity`**。**孤儿名义原样出**(person 层未建,如实);**排序 = role_id 权重 + 人工车道优先(`source_id=12`)+ 源 key + 名义 id**——人工行此前按 `curated` 的字典序夹在 bangumi 与 dlsite 之间。

- **`identity`(wave 08/R2c-1)**:该 credit 行的**行身份键**,即 `catalog.work.credits.suppressed` 的元素。**客户端只回显、不自拼**——键格式是实现细节,组合规则可能变,而 `.suppressed` 的写面会用同一道 `KeyCheck` 拒掉任何不是本字段自己生成的串(422)。同字段下发于公开面 `GET /v1/catalog/works/{id}?include=credits`、S2S/公开的 `names/{id}` 反查;**凡下发它的面,该字符串恰好回指一行 `catalog_credit`**。
- **压制**:被 `catalog.work.credits.suppressed` 记为负知识的上游行**不出任何读面**(行本身留在表里由 importer 所有,与标题压制同规),分页总数与其列表同谓词。
- **各源职位落到同一个 role(2026-10-13 起)**:Bangumi 游戏条目的 剧本 / 原画 / 音乐 / 导演 / 制作总指挥 改映射到 VNDB、EGS、DLsite 共用的 `scenario` / `illustration` / `music` / `director` / `executive-producer`;存量 credit 由 `cmd/repair-bangumi-game-roles` 迁过去,同名义已有同 role 行的直接删除。此前同一人在同一作品会以「脚本」和「剧本」各出一次。原先的 `剧本`、`原画`、`音乐`、`制作总指挥` 四个 role 不再有映射,`GET /v2/catalog/roles` 上 `deprecated=true`。同一作品里同名、不同来源的多条名义合并是另一步(catalog-dedup-batch),不在本条。
- **人工车道**:`source_id=12`(`curated`)的行由编辑面增删改,上游行只读+可压制;人工新建的 credit 若与上游行撞 `(role_id, credit_name_id, character_id)`,写面返回 **422 并指向 `.suppressed`**(唯一索引不含 source,不加宽——加宽等于同一条 credit 在读面出现两次)。
- **就地修正上游行(2026-10-21 起)**:上游行的 `note` / `spoiler` / `release_id` / `label_id` 经 **`catalog.work.credits_upstream`** 就地改写(行仍属 importer、身份键不变),改过的列在 `catalog_credit.field_provenance` 记人工戳;导入只增不改,合并与清理工具保留带戳的列。职位 / 名义 / 角色错了仍是「压制原行 + 新增身份不同的人工行」。

### 2.6 `GET /catalog/search/entities?q=&type=&locale=&limit=` — 实体搜索(只读)

- `type` ∈ `names|characters|labels`(单选;非法 → Huma enum 校验 422);
- **`locale` ∈ `zh|ja|en` → 服务端决定引擎侧含义**(OpenSearch 是唯一搜索引擎,自 2026-09-01;Meilisearch 于 2026-09-02 退役。语言处理在索引期按字段分析器完成,不落任何每查询参数;`LocalesForUI` 仍把粗粒度 UI locale 收进查询合同,引擎丢弃它。不变量 2 不变:消费者只传粗粒度 UI locale,**绝不透传任意引擎参数**);
- `limit` cap 20;空 `q` → 按 popularity 返回热门。
- 响应条目:id(前缀 n/c/b)· entity_type · name(分桶取非空)· latin · sources · popularity · kind(label)· person_id(名义,缺省=孤儿)· **`logo_hash`(仅 label,wave 170:厂牌 logo 在图床的内容哈希,与作品封面 `image_hash` 同币种,消费端据此拼 CDN URL;缺省=该 label 无 logo)**。**该哈希不在搜索索引里**——命中页的 label id 回 Postgres 单查一次补水(索引设置与文档一概不动)。

### 2.7 内部浏览器三端点(D-02,同 Basic S2S 读面)

供**内部数据浏览器**(wiki 前端 staff 专用,经 galgame 后端代理)用;仍是 Basic S2S 读面。

- `GET /catalog/stats`:仪表盘全部计数**单端点单往返**——works 矩阵(medium × 认领态 × status)、实体计数(**孤儿名义单列**,person=0 如实)、credits 按 source、归属边 by kind、**refs source × tier 交叉表**(身份质量一张表)、队列水位(candidates/proposals by status、probable refs、rejections)、**src_llm bid 判定**(same/different/unsure/deterministic;src_llm 缺表则该段空)、**新鲜度 = 各 source 锚 max(created_at)**(诚实近似,不加簿记)。⚠️ **本端点是内部遥测,不上公开面**:队列水位/LLM 判定/锚交叉表/新鲜度/孤儿与 claim 态矩阵描述的是「注册表如何被治理」。产品面要的「目录有多大」由 **公开面 `GET /v1/catalog/stats`(149b)** 单独回答——**另一套 DTO、另一组 SQL**(LIVE works 按 medium + 身份族存量,r18 计入),见 [developer-platform/02 §3.2](../developer-platform/02-public-api.md)。
- `GET /catalog/works/{id}`:与 2.4 by-anchor 同 bundle,入口换 catalog id;404 同义。
- `GET /catalog/labels/{id}/works`:厂牌反查(经归属边),返回 label 自身信息(`label`:id/名/kind/**`logo_hash`**——wave 170:厂牌 logo 在图床的内容哈希,与作品封面 `image_hash` 同币种,空串=无 logo)+ offset 分页作品列表(cap 50)+ total,页面直达即自足。**被合并掉的 label(软删除 + 留下 catalog_redirect)与不存在的 id 同义 → 404**;旧 id 的去向走 §2.1 resolve / §2.2 redirects。公开面 `GET /v1/catalog/labels/{id}` 在同一情形下更进一步:**301 + `Location` + 信封 `code=12` 且 `data.current_id` 给出幸存者 id**(绝不在旧 id 下 200 出幸存者内容)。
  - **wave 186 加法——公开面 `relations[]`**:`GET /v1/catalog/labels/{id}` 的基础记录(非 include 门控,与 `links`/`intros` 同列)新增 **`relations`**,元素 `{ id, display_name, localized{}, relation }`(wave 209 前该投影用短键 `name`),读作「**`display_name` 是本厂牌的 `<relation>`**」。`relation` 出**字符串键**(公开面永不出数字枚举),词表八值 = §1 的四对互逆码:`parent | subsidiary | imprint | imprint_of | spawned | origin | succeeded_by | formerly`。因图是**镜像存**的,本面只做 `WHERE label_id = ?`,**不反转任何关系**;另一端软删(被合并掉)的行不出,排序 `(relation, name, id)`,空序列化 `[]`。同波顺带修好一处**静默丢数据**:label 的 `links[]` 此前只认 official_site / twitter / cien 三种模板,生产上已有的 steam / pixiv / web 行被整条丢弃——三个读面(work / label / person)现在共用**同一张模板表**,故这三种在 label 上也照常出;`dlsite`/`dmm` 仍**故意缺席**(店铺 URL 分区,注册表只存裸码,任何单一模板都会对一部分人口 404)。
  - **wave 188 加法——公开面 `GET /v1/catalog/labels/{id}/relation-graph`**:上一条的 `relations[]` 只有**一跳**,站在 Key 上看不见母公司旗下的兄弟品牌;本端点一次给出**整个连通企业家族**。鉴权、信封、缓存与 `labels/{id}` 同(同一 `/v1/catalog` 中间件链、`catalog:read`),唯一参数 `nsfw`。
    - 响应 `data = { nodes: [{ id, display_name, localized{}, logo_hash, work_count }], edges: [{ from, to, relation }] }`,两个键**恒出**(无边序列化 `[]`)。节点名即 §1 的名字原语(**08-19 跟进**:209 当波漏掉了本投影,节点曾是短键 `name` 且无 `localized{}`,下游因此出现「详情页猫猫社、关系图ねこねこソフト」的分裂;改名为 breaking,声明在 `public-openapi-breaking-ignore.txt`)。`nodes[0]` 恒为种子;`logo_hash` 投影同 `PublicLabel.logo_hash`(空串=无 logo,不省略);`work_count` 复用 browse lane 的同一 nsfw 感知聚合,故与 `labels/{id}.work_count`、`labels` 列表行**逐字一致**。
    - 遍历 = 自种子沿 `catalog_label_relation` 的**广度优先**walk + visited 集(镜像存储本身即成环,无 visited 不停机),**depth ≤ 4、nodes ≤ 60**;上限**按广度生效**,故被截断时留下的是离种子**最近**的一圈。JOIN `catalog_label` 排除软删(被合并掉的 label 在任何一跳都不出),渲染的边恒在节点集**内部**(不出悬空引用)。**不分页**——切片后的图不是图。
    - 边语义:`{from, to, relation}` 读作「**`to` 是 `from` 的 `relation`**」,与 `relations[].relation` 同一读法(那里 `from` 即被查看的厂牌)。因图**镜像存**,本面每个事实**只出一次**:仅渲染互逆对的**正向**四值 `parent | imprint | spawned | succeeded_by`,四个反向值(`subsidiary | imprint_of | origin | formerly`)由**反读同一条边**得到(要「X 的子公司」= 取 `to` 为 X 且 relation 为 `parent` 的边)。多源断言同一 `(from,to,relation)` 折叠为一条,`source` 不出面。
    - 种子不存在 → 404;种子被合并掉 → 与 `labels/{id}` 同样的 **301 + `current_id`**;种子无边 → **单节点零边图**(不是 404)。`relations[]` 一跳面**保持不动**。
  - **wave 199 加法——imprint 上卷**:186 给了箭头、188 给了整张图,但**所有读面仍只问「归属到本行的作品有哪些」**,于是 **311 个会社页答以空列表,而 10,668 部作品就挂在它下面一跳**(VISUAL ARTS 自有 19、75 个 imprint 下 553;NEXTON 自有 38、下挂 339)。上卷是**显式开关 + 强制归因**两件事:
    - `GET /v1/catalog/labels/{id}` 恒出 **`imprint_work_count`**:沿 `imprint`/`subsidiary` **向下一跳**多摸到的作品数,与 `work_count` 同一 nsfw 感知聚合、同一作品种群(见下文 2026-10-12 更正)。**永不并入 `work_count`** —— 并进去就抹掉了 186 建图正是为了留住的那支箭头。两个人口**不相交**(母子共同署名的作品只算在母公司一侧)。
    - `GET /v1/catalog/works?label_id=<id>&label_rollup=1` 是跟着那个数走的那一页,人口恰为 `work_count + imprint_work_count`——**「chip 上的数 = 点进去拿到的数」这条全 taxonomy 道赖以成立的不变式,对第二个数同样成立**。经子厂牌进来的行带 **`via_label{id, display_name, localized{}}`**(wave 209 前是 `{id,name}`),会社自有的行不带。
    - **不跟** `spawned` 与 `succeeded_by`:分家出去的公司目录是它自己的(fairys 之于 sprite),公司承继是**两实体一箭头**(wave 198 复核员已裁)。跟了它们就等于把别家的作品挂在本会社名下,而归因存在的意义正是防这件事。软删(被合并掉)的子厂牌在两处都不出。
  - **wave 200 更正——一家公司只占一格,版次事实下沉到 release**:`labels[]` 的存储粒度是 `(work, label, kind)`,于是「既开发又发行」的公司**占两行**,**56,438 部作品**因此把同一家公司印了两遍。同时 vndb 本就按 release 记录发行方,而 `orglabels` 的 W(O) 无任何语言闸,把移植商 / 本地化商 / 汉化补丁组一并压平到作品级——あまいろショコラータ 因此列出 5 家「会社」,且压得并不一致(英文版发行商进来了、俄文版的没有)。
    - `labels[]` **一家公司一条**,其担任的全部身份进 **`kinds[]`**(排序,恒非空);单数 `kind` 保留,含义收紧为**最具识别力的那一个**(brand → circle → developer → publisher 优先级)。消费端渲染角色请读 `kinds[]`。
    - 作品级归属的定义收窄为「**原语言 · 非补丁** release 的公司」。`orglabels` 内部把**证据集**(用于共现判定,保持宽)与**可归属集**(用于铸边,收窄)拆开;判据是 `src_vndb.releases.olang`,而非旧闸读的 `releases_titles`——后者答的是「有没有该语言的标题」,双语本地化版照样通过。**必须先改规则再谈清理**:删掉的边下一次 mint 会照原规则推回来。
    - 新表 **`catalog_release_label`**(release ↔ label,`kind` 复用 `WorkLabelKind*`):被收窄挤出去的事实落在它真正成立的那一层,而不是被丢弃。`cmd/import-release-labels` 从 vndb 回填,**无语言闸**——release 自己就说明了版次。
    - **读面**:`releases[]` 每行加 **`labels[]`**,形状与作品级 `labels[]` 逐字同(一家公司一条 + `kinds[]` + `work_count`,共用同一折叠与同一聚合,故两个粒度的数不可能各说各话)。**恒在**,该版次无已知公司时为 `[]`——与同结构里的 `refs[]` 同规:缺键与消费端解析失败无从区分,而「不知道谁发行了这一版」是常见且真实的答案(上游发行方尚无 exact 锚时即如此)。`GET /v1/catalog/releases` 的条目同样恒带此键(时间线上一行提出的问题正是「这个移植是谁在出」,而作品块答不了它)。没有它,表写了没人读,作品页仍是一堆压平的公司。
  - **wave 201——tag 的 `work_count` 改读上卷**:`labels` / `engines` / `series` 三条边靠外键直达作品,现算是一次索引区间扫描;`tag` 是唯一经映射表(`catalog_tag_source_map ⋈ catalog_work_tag`,约 120 万行)找作品的边,没有一种排序能同时服务两个方向,postgres 的最优计划要走遍全部过闸作品、展开每部约 39 条 tag 行(产出约 43 万行只留 6.9 万)。**生产实测 200–400ms,每次 `GET /works/{id}` 一遍,占本服务慢查询日志的 90%**。
    - 这不是执行计划问题:强制全部 join order、加 `(name, source_id) INCLUDE (work_id)` 覆盖索引、把 canonical tag id 反规范化进边表,三条路各自实测只有 ~1.5×,因为这道题本身就要算这么多。
    - 新表 **`catalog_tag_work_count`**(`tag_id` 主键 + `n_all` / `n_sfw` / `n_nsfw` + `computed_at`)。三列即读面的**全部参数空间**:chip 的数只随调用方 `nsfw` 变,展示轴那一支根本不随调用方变,其余闸门(`GET /v2/catalog/works` 的缺省种群:未软删 / LIVE / galgame 媒介 / 认领态非 `hidden`)由契约钉死。
    - **上卷由读路径自己的聚合函数产出**(`workCountsLive`,传 nil id 列表即「全部键」),不是第二份 SQL。这是它可信的唯一理由:上卷**只可能过期,不可能算的是另一道题**——一份由另一个实现填的上卷,一旦任一侧改动就会静默分叉,而两边都会继续自信地作答。测试 `TestTagRollupMatchesTheLiveAggregate` 常驻守卫这条等式。
    - **代价说白**:tag chip 的数从「构造上精确」降为「**截至 `computed_at` 精确**」。这是刻意的:tag 计数只在批量导入后才会动,而一个慢几分钟的浏览辅助数字,比一个每开一次作品页就要花掉三分之一秒的精确数字更值。**只对 tag 让**——另外三条边现算又快,让它们过期换不来任何东西。
    - **引导回退**:上卷表**一行都没有**时读面自动回落到现算,所以读半边可以先于写半边上线,不会把全站 tag chip 一次性打成 0;表里一有行,缺席即 0 且被采信(回退是引导,不是常驻第二意见)。
    - 刷新:`go run ./cmd/refresh-tag-counts --dsn …`,全量重算 + 单事务换页,重复跑是幂等的。
  - **2026-10-12 更正——计数的种群就是 works 列表的缺省种群**:wave 146(2026-07-30)给全部 taxonomy 计数加了 `claim_state=live` 闸,理由是词条页成员列表会传 `claim_state=live`;但下游(论坛、letmoe)的成员列表是 `GET /v2/catalog/works?<filter>=` **不带认领态过滤**,于是计数系统性偏低:生产上 engine 46 的 `work_count` 是 548,`works?engine_id=46&nsfw=true` 列出 3,536;series 1919 的 `member_count` 是 3,成员列表 6 部。
    - 现在每个计数都等于「`GET /v2/catalog/works?<filter>={id}` 在同一 `nsfw` 下、不带其它参数时的总数」:未软删 + `status=live` + galgame 媒介 + 认领态非 `hidden`(none / live / draft / pending / declined 都计入)+ 不分 `olang`;`nsfw` 缺省时再剔 r18。谓词不是第二份抄写:计数与 `has_works=` 都调 `worksListPopulation`,即 `worksListWhere` 在「无过滤 + 全语言」下产出的那组条件,列表的缺省种群以后再改,计数随之改。
    - 涉及的面:companies / tags / engines / series 的列表、详情与 `ids=` 批量道的 `work_count`;公司关系图节点的 `work_count`;`imprint_work_count`(`work_count + imprint_work_count` 仍恰为 `company_rollup=true` 那一页的总数);companies / tags 的 `has_works=`;作品详情与 `releases[]` 上 companies / engines / tags 的 `work_count`;作品详情与 `works/{id}/series` 的 `series[].member_count`;tag 上卷表。
    - series 的 `has_nsfw` = `works?series_id={id}&nsfw=true&content_limit=nsfw` 是否非空,不随调用方 `nsfw` 变。
    - tag 上卷由 `workCountsLive` 产出,部署后**下一次每小时刷新**即为新口径;在此之前 tag 的数仍是旧口径。要立即生效就手动跑一次刷新。

### 2.8 `GET /catalog/works/search?q=&medium_id=&limit=` — 作品标题搜索(只读)

产品站「上游优先建游」的选择器面(letmoe step 18):staff 在建游首屏一个输入框里搜上游是否已有此作品,搜到即一键读穿建行,无需填全量信息。

- `q`:标题子串(**NFKC 折叠**——复用 `catalog_work_title.title_norm` 生成列 `lower(normalize(title, NFKC))`,与导入期折叠字节一致;查询侧同法折叠后 `LIKE '%…%'`;空 `q` → Huma minLength 422)。
- `medium_id`:可选 medium 过滤(**-1 = 全部**,Huma 无法表达可空标量故用哨兵;letmoe 建游默认传 `1`=galgame 收窄结果);`limit` cap 50(默认 20)。
- **v1 无 trgm 索引**:纯 `ILIKE` 扫 ~19 万 title 行,staff 低频可接受;调用量升再对 `title_norm` 加 `pg_trgm` GIN 索引(记录,量升触发)。
- 响应 `items[]` = 轻 brief:`work_id` · `display_name` · `medium_id` · `content_rating` · `status` · **`site`(认领态,空=未认领)** · **`dlsite_id`(首个 DLsite workno 锚,无则缺省)**。`merged`(status=2)墓碑不出面。选中后产品站按需再走 §2.4 by-anchor / §2.7 works/{id} 取全量 bundle。

### 2.9 `GET /catalog/names/{id}/works` — 名义反查(只读)

名义(署名)反查:这个名义参与了哪些作品。用途 = letmoe 实体页(人物/名义页,step 20)的数据源之一——「这个制作方/声优/脚本还做了哪些」硬需求①,页面直达即自足。

- **名义自述**(`name`):`id` + **lang 分桶名**(`ja`/`zh`/`other` 三桶,名义只落其一——search 不变量 1)+ `latin` + `person_id` + **`siblings`(同一 person 的其他名义,各 `id`/分桶名/latin)**。`person_id` 与 `siblings` 一并给,消费方的人物页免二次查其余名义。
  - ⚠️ **分桶名只在本 S2S 面存续**。公开面 `GET /v1/catalog/names/{id}` 的同名 `name{}` 自 wave 191 起**弃用**——三桶看起来像「一名三语」,实为「一个名字,按它自己的语言归档」,于是无 `zh` 键被普遍误读为「无中文名」。公开面的替代物 = `display_name` + `lang` + `localized{}`(按 locale 取名的 map,供给同为三张别名表);wave 209 起这组字段是**全公开面统一的名字原语**、`localized{}` 并接受机翻填缺(§1 末),见 `docs/developer-platform/02-public-api.md` §3.7。
  - ⚠️ **link-visibility 铁则**(`model.LinkVisibility`,search/doc.go 把「人物页装配时过滤」明确指向此端点):credit_name→person 的**隐藏链接从不进入「同一人」聚合**。故 ①被查名义自身链接为隐藏时,`person_id` 与 `siblings` 一律不出(该名义呈现为独立身份);②`siblings` 恒只含**公开链接**的兄弟名义。
  - **wave 172 加法——人物块**:`photo_hash`(人物照片在图床的内容哈希,与作品封面 `image_hash` 同币种,消费端据此拼 CDN URL;**恒出**,空串=无照片)+ `gender` + `birth_y`/`birth_m`/`birth_d`(模糊生日三列,精度自表达;未记录则该键缺席)。五键**与 `person_id` 同一道闸**:隐藏链接下一律不出(`photo_hash=""`、其余缺席)——照片与生日是**人物事实**,在被刻意隐藏的链接下公开它们,等于泄露那条链接本身。人物列经 `LEFT JOIN catalog_person`(`deleted_at IS NULL`)取,孤儿名义照常返回自身行。
  - **2026-10-19 起(spec 2.52.0)外链一律由 catalog 生成**:下文 wave 186 那段描述的「exact 只在人物面、只铸 vndb/bangumi、EGS 未核实」已被取代。现在作品、公司、角色、人物、署名的 `links[]` 元素都是 `{source, url, is_identity, page_id?}`:`is_identity=true` 是该实体自己在上游目录的页面(从 exact 锚生成,带格式守卫,`page_id` 为 url 里那个 id,恒为字符串),`false` 是官网/社交/店铺。署名先出自己的锚点(vndb 别名经 `src_vndb.staff_alias` 解析成 s 号;bangumi person;EGS creater,生产 38,185 条全量对名无误),再用人物级锚点补署名没有的来源,最后是人物的 related;人物关联被隐藏时 vndb staff 页与全部人物级链接都不出。同一实体内按规范化地址去重。`refs` 只是身份锚,下游不得再拿它拼 URL。细节与模板表见 [v2-implementation-notes.md](./v2-implementation-notes.md) 末节。
  - **wave 186 加法——公开面人物 `links[]`**:公开面 `GET /v1/catalog/names/{id}` 的人物块新增 **`links`**,元素 `{ source, url }`(与 label 的 `links` 同形),投影自**人物**(`entity_type=0`)的锚,**两条互不相干的铸造车道**:`link_kind=related` 走三面共用的那张模板表——官网 / twitter / pixiv / ci-en 等**非身份**网址;`link_kind=exact` 只对**两个源**铸造,即那些人物粒度的 id 恰好就是一个稳定公开页的源——**vndb**(s 前缀 staff id → `https://vndb.org/{sxxx}`)与 **bangumi**(person id → `https://bgm.tv/person/{id}`),id 形状不符的行整条跳过而**不猜**。`probable` **永不**铸造;`dlsite`(creater id 没有公开页)与 `erogamescape`(creater.php 未经核实)的 exact 锚同样**仍然排除**。exact 车道**只在人物面**:work / label 的 `links` 不受影响,那张共用模板表一字未改。**身份锚不等于页面地址**——铸造只能从**人物级**锚取,credit_name 上的 vndb ref 是 staff **别名** id(生产上是裸数字 `1` / `10` / `100`),照它拼 URL 会落到毫不相干的 VN 页,论坛就这样出过一次张冠李戴事故。它**与 `person_id` 同一道闸**:隐藏链接下不出——主页是**人物事实**,在被刻意隐藏的链接下公开它,等于泄露那条链接本身。孤儿名义与隐藏链接一律 `[]`(**恒出,不为 null**),两条车道**合并后**统一排序 `(source_id, external_id)`。
- **作品列表**(`items`,offset 分页,cap 50):每条 = `work`(轻 brief:`work_id`/`display_name`/`medium_id`/`content_rating`/`status`/`site` 认领态)+ **`roles`**(该名义在此作担任的**全部** role,每条 `role_id`/`role_key`/`role_name` + `identity`(§2.5)+ 若配音则 `character_id`/`character` 具名)。`total` = 该名义参与的**去重作品数**。**被压制的 credit 行不出**,`total` 与 `items` 同谓词——一个作品的全部 credit 都被压制时它整条离开列表。
- 反查走 `idx_catalog_credit_credit_name_id`(既有索引,无需新建)。缺失 id → 404(与 by-anchor/works/{id} 同义)。

### 2.10 `GET /catalog/characters/{id}/works` — 角色反查(只读)

角色反查:这个角色出现在哪些作品、由谁配音。用途同 2.9(letmoe 角色页,step 20)。step 46 起为**并集**:出演边(`catalog_work_character`)∪ 配音(`catalog_credit`)。

- **角色自述**(`character`):`id` + **lang 分桶名** + `latin`。
- **作品列表**(`items`,offset 分页,cap 50):每条 = `work`(同 2.9 轻 brief)+ **`kind`**(出演边强度:0=unknown/1=main/2=secondary/3=appears;**仅经 credit 命中而无出演边时为 0**)+ **`spoiler`**(出演剧透档:0=none/1=minor/2=major;仅经 credit 命中而无出演边时为 0,step 47)+ **`identity`**(`omitempty`,该出演边在**本作**上的行身份键;仅 credit 命中时缺席——判别语义同 §2.4)+ **`voiced`**(bool,该角色在此作是否有 VA credit——即使 `kind=0` 也能区分「纯出演」与「有配音」)+ **`voices`**(经 credits 的 `character_id` 关联,为该角色配音的名义,各 `credit_name_id`/`name`/`lang`/`latin`;同名义同作多条 credit 去重为一;纯出演作序列化 `[]`;**多对一折叠,故不下发 `identity`**,压制入口在 §2.5)。`total` = 该角色出现的**去重作品数(并集)**。**压制的连带代价(wave 08/R2c-1)**:并集的 credit 半边排除被压制行,故压掉某作的全部 VA credit 后,`voiced` 由 true 翻 false;若该角色在该作**没有出演边**,该作整个离开 `items` 与 `total`(两者共用同一个 `UNION`)。**并集的出演边半边同规(wave 10/R2c-2)**:被压制的出演边(`catalog.work.roster.suppressed`)同样排除,`kind`/`spoiler`/`identity` 与这一半用**同一个谓词**——压掉某作的出演边后,该作若还有 VA credit 就退回 credit-only 形态(`kind`/`spoiler` 归 0、无 `identity`),否则同样整个离开 `items` 与 `total`。`kind`/`spoiler` 的共识值 + 人工覆盖语义见 §2.4。
- 反查走 `uq_catalog_work_character`(character_id 成员)+ `idx_catalog_credit_character_id`(既有索引,无需新建)。缺失 id → 404。

### 2.11 `GET /catalog/characters/{id}` — 角色详情(只读,step 46)

角色实体自述,letmoe/kungal 角色页直达即自足(§2.4 的 `characters` 投影给的是 work 内花名册摘要,本端点给的是角色本体)。

- 响应 `data`:`id` · `display_name` · `latin` · `lang` · **`gender`**(1=male/2=female/3=other;缺省=unknown,无 0 值)· `description` · **`instance_of`**(跨宇宙变体的基底角色 id,VNDB instance_of;非变体则缺省)· **`image_hash`**(**胸像**内容哈希,step 47 VNDB 波前恒缺省)· **`figure_hash`**(**全身立绘**内容哈希,167 §11 Getchu 波;与 `image_hash` 是不同资产,不是它的回落。**字节已抠除白底**(wave 204,ToonOut):带 alpha 的 webp、并按主体包围盒裁去了留白,因此可以直接渲染在任意底色上,深色模式不再出现白框;抠图前的白底原件留在 `catalog_character.figure_source_hash`,**不上读面**)· **典型集物理属性**(step 81 字段 PR C2,真列平铺,均缺省=unknown、无有意义 0 值):`birthday_month`/`birthday_day`(月/日;年份不上列——见 `extra`)· `blood_type`(1=A/2=B/3=AB/4=O)· `height_cm` · `weight_kg` · `bust_cm`/`waist_cm`/`hip_cm` · `cup`(逐字大写罩杯 token)· **`extra`**(受治理长尾,源命名空间 `{"bgm": {…}}`:未晋升为真列的 Bangumi infobox 字段——星座/年龄/属性/趣味…,以及被剔出真列的生日年份/越界测量值原样保留;值为字符串或字符串数组;无长尾则缺省)· **`attr_sources`**(真列属性的来源归因 `{列名 → source key}`,如 `{"gender":"vndb","blood_type":"bangumi"}`,取自各属性列 field_provenance 的最新 writer;无填充属性则缺省)· **`aliases`**(书写变体,各 `id`/`name`/`latin`/`lang`/`kind`(0=translation/1=spelling_variant/2=search_hint)/`is_primary_for_locale`;无别名序列化 `[]`)· **`intros`**(多语言角色简介,step 65 字段 PR C1:统一形状 `[{ lang, intro, source_id, machine? }]`,与 §2.4 work `intro` 块同形;一语言一元素,同语言多源**先按 `provenance` 升序(源行 0 优先于机翻行 1),机器行内部 `derived`(18)的提取行优先于翻译行,再按 `source_id` 升序**取一(derived 例外=wave 178 panel 裁定:「质量对比好者留」的胜者以 `derived` 行落库、由该例外浮出,panel 判既有行更好时**什么都不写**、选举自然维持原状;两处读面同规:公开面与 S2S 详情面;源文行仍**永不被任何机器行遮蔽**);`machine: true` 仅出现在被浮出的机翻行上(实体简介机翻波 refs/proj/172:同 work 的 step-75 契约——填缺 zh-Hans、沿用源行 `source_id`、`src_hash`/`mt_model` 落库、**永不遮蔽源行**);**角色是 catalog 原生实体,无 claimed/bodyless 之分、无桥接**——恒读 `catalog_character_intro` 原生行;源料 = Bangumi 角色 summary(假名启发式 ja/zh-Hans)+ VNDB 角色 description(en,`[spoiler]` 段**整段剔除**后落库)+ Getchu ja(refs/proj/167)+ 机翻 zh-Hans;无简介序列化 `[]`)· **`traits`**(VNDB trait 集,step 93:统一形状 `[{ id, name, name_zh?, group_tid, group_name?, group_name_zh?, sexual?, spoiler_level, lie? }]`,按 `(group_tid, gorder, name)` 排序令组内连续;`?spoilers=0|1|2` 封顶 spoiler_level(**默认 0——不显式要就永不泄剧透**);`name`/`group_name` 为 VNDB 英文原样;**`name_zh`/`group_name_zh` 是词表的简体中文名(wave 176)**,取自 `catalog_character_trait.name_zh`(组名同经 group_tid 自连接解析),**无中文名时整个字段缺省**——消费端回落英文原名,而不是渲染空串;来源记在 `name_zh_provenance`(0=策展词表/人工,1=机翻,仅 `name_zh` 非空时有意义,策展永不被机翻覆盖),该列**在本 S2S 面仍不上读面**(公开面自 wave 212 波 A 起以 `traits[].localized["zh-Hans"].machine` 出它);`sexual` 标志随行——catalog 是 R18 面,消费端自行门控(step 81 BWH/cup 先例);`lie`=VNDB「表面为真实为谎」语义原样;词表单源(vndb_tid UNIQUE 即 source map,无 map 表);无 trait 序列化 `[]`)。
  - 属性来源与 survivorship(step 81):真列由 `internal/jobs/charattrs` 从 VNDB 类型列(优先)与 Bangumi infobox(补缺)回填;同字段两源都有 → VNDB 胜(类型列 > 自由文本正则);人工编辑(`field_provenance` writer=`user`)永不被回填覆盖。
- 缺失 id → 404(与 labels/{id}/works、by-anchor 同义)。

> **读面无 site 绑定**(16 语义:绑定只作用于写端点 claim);读端点仍走 Basic S2S(无凭据 401)。

### 2.12 编辑面字节上传 — **已删除(wave 181)**

`POST /api/v1/catalog/edit/images` 曾把用户选的封面/截图 multipart 转发到图床,上传者由表单字段 `actor_uid` **断言**。wave 181 删除本端点:上传只剩用户面一份,见 **§4.4**(`POST /api/v1/user/catalog/edit/images`,上传者取自令牌 `id`)。preset 白名单、catalog 站图床身份、错误映射一律不变——搬走的只是「谁上传的」这个问题的答案来源。

### 2.13 最佳封面投票 — **已删除(wave 181)**

`PUT|DELETE /api/v1/catalog/works/{workID}/covers/{coverID}/vote` 曾以 `{"site":…,"actor":{"user_id":N}}` 断言投票人。wave 181 删除这对端点:一次凭据泄漏即可代任意用户投票,而「后端自己认证了用户」这个理由从未有过真实调用方。投票只剩用户面一份,见 **§4.1**;表(`catalog_cover_vote`)、service、「一人一作一票」的唯一键、级联规则均原样保留,只是没有第二扇门了。

票的语义(读侧仍然成立):

- 票只写 `catalog_cover_vote` 一张表——**绝不写 `sort_order`/`portrait_pinned`**;读面在选竖版封面时读它:编辑的钉子 → 票数严格第一 → 官方封面阶梯(spec 2.75.0,见 §2.4 `covers` 块);可带色情图的响应里,有 VNDB 封面就不用 Bangumi 封面(Bangumi 给成人游戏封面打码,spec 2.77.0);`ai_redraw` 源(首方 AI 重绘/放大,机器钉)顶替横版或长边不足 1080px 的官方封面,作品一旦有长边 ≥1080px 的官方竖版即让位,编辑钉住的除外(spec 2.78.0)。NSFW 裁剪仍在读面按既有 `catalog_work_cover.sexual`/`violence` 走,票数第一按读者可见的封面计。仅**封面**有票(截图/立绘无,也无通用 `entity_type` 列)。
- 读回:票数挂在 §2.4 的 `covers[]` 的 `vote_count` 上。**S2S 读面不再有 `voted`**——它需要一个「问的人」,而 S2S 面没有已验的人;`voted` 只在用户面(§4.4 `listCatalogWorkCoversUser`)出现。
- **级联**:`catalog_cover_vote.cover_id` 带 `ON DELETE CASCADE` 外键——封面行一删,其票自动消失,无需任何 Go 代码记得这件事。
- **已知副作用(诚实记录)**:编辑面的 covers 字段是**整行集替换**(`editspec` 先删该作品全部 `source=curated` 封面行再重建,行 id 随之换新),因此**一次封面编辑会连带清空这些封面上的票**(非 curated 源的 vndb/bangumi/dlsite 行不受影响)。票是参考数据、重投成本低,故按级联语义如实接受;若日后要让票熬过编辑,正解是把编辑面改成**按 image_hash 就地 upsert**(保 id),而不是给票表加旁路。

### 2.14 `GET /catalog/edit-revisions/feed` — 编辑版本史游标 feed(只读,wave 155 W3;wave 180 富化)

下游产品**回放编辑史**的唯一入口(贡献者账、编辑 inbox)。与 §2 其余端点同一道 Basic client 认证,与 `GET /catalog/claim-events/feed` **同门同形**:按 id 升序、`since` 独占,消费方只存一个整数,回放从 `since=0` 起即为全量。

- 查询参数:`since`(独占游标,`0`=从头)· `limit`(默认 200,上限 1000)· `entity_family`(如 `catalog`)· `entity_type`(如 `catalog.work`)· **`site`(wave 180,只回放本租户的修订)**。
- 响应 `data`:`{ items[], next_since }`;空页 `next_since` 回显传入值(不倒带)。`items[]` 每项:`id` · `entity_family` · `entity_type` · `entity_id` · `seq` · `action`(0=created 1=merged 2=direct 3=reverted)· `changed_fields[]` · `actor_uid` · `amender_uid`(可空)· `proposal_id`(可空)· `site` · `created_at` · **`product_work_id`(可空,wave 180)**。
- **`product_work_id` = 产品侧作品 id**,由 `catalog_work` 的认领列(`site` + `product_work_id`)按 `entity_id` 投影而来,**仅 `entity_type=catalog.work` 且认领租户与该条修订的 `site` 相同时非空**;其余一律 `null`(未认领作品、他站修订、非作品实体)。消费方由此可直接按自己的 id 落账,无需逐条回查。
- feed **不带 `snapshot`**:它回答「谁在何时改了哪些字段」,整份快照请按需读 §4.2 / S2S 的 `revisions` / `diff`。

### 2.15 S2S 写面 — **已全部退役(wave 185)**

wave 181 之后,S2S 面上还剩五条会**写**的人类端点,每条都靠请求体里的 `actor` 断言操作者:

| 已删除的 op | 曾经的方法 · 路径 | 现在用 |
|-------------|-------------------|--------|
| `createEditProposal` | `POST /api/v1/catalog/edit/proposals` | `createEditProposalUser`(§4.2) |
| `withdrawEditProposal` | `POST /api/v1/catalog/edit/proposals/{id}/withdraw` | `withdrawEditProposalUser`(§4.2) |
| `getEditSchema` | `GET /api/v1/catalog/edit/schema/{entity_type}` | `getEditSchemaUser`(§4.2) |
| `submitCatalogWork` | `POST /api/v1/catalog/works/submit` | `submitCatalogWorkUser`(§4.3) |
| `actOnCatalogClaim` | `POST /api/v1/catalog/works/{id}/claim-actions/{action}` | `actOnCatalogClaimUser`(§4.3) |

它们当初留下只因两个产品仍在实调(letmoe 三条、moyu 两条);两边迁 Bearer 之后,跨仓普查(各兄弟仓 origin 分支)与 **48 小时生产访问日志**均确认零调用方,故一并删除——**404/405,不是 410**,与 §2.12 / §2.13 同一套办法。`/api/v1/catalog/edit/proposals` 这条路径**仍在**,但只答 `GET`(`listEditProposals`),POST 已无。

删的是门,不是语义:两面**共用同一 editing engine / registry / 站点 overlay**,认领两条**共用同一 service、同一状态机、同一 `catalog_claim_event` 账本**,故一条认领或一次编辑的历史,无论过去从后端还是现在从浏览器写入,都读作同一串事件。至此 **S2S 面(`/api/v1/catalog`)上再没有任何人类写端点**;仍在的写只有 §2.3 的 `claim`(机器侧的注册/认领,不涉及「代表某个人」),其余全是读:两条游标 feed(§2.14、`claim-events/feed`)、`listCatalogClaimsByUser`、`listEditProposals`、`listEditRevisions` / `diffEditRevisions`,以及 §2.1-2.11 的各读面。

## 3. Admin 四桶(Bearer JWT + **ren 超管角色**,前缀 `/api/v1/admin/catalog`)

人审治理面,把「机器不敢自动终判」的三类东西交给人。**门是三层**(wave 187b):client 闸(第三方应用 → 403,先于权限)→ 路径分支 → 权限键(`claims/*` 用 `catalog.claim.review`,其余用 `catalog.review`)。

| 桶 | 端点 | 是什么 |
|----|------|--------|
| **candidates** | `GET /candidates` · `POST /candidates/decide` | 匹配候选(如共享 twitter/pixiv handle 的名义对)——判「同一人/不是」 |
| **proposals** | `GET /proposals` · `POST /proposals/{id}/{action}` | 合并提案(把两个实体判为同一个)——approve/reject |
| **refs** | `GET /refs/probable` · `POST /refs/confirm` · `POST /refs/reject` | probable(1)级来源锚——升为 exact 或驳回 |
| **image-references** | `GET /image-references?hash=` · `POST /image-references/detach` | 某个图片 hash 被哪些 catalog 行引用(封面/截图/角色胸像/**角色胸像白底原件**/角色立绘/**角色立绘白底原件**/会社 logo/人物照片八种),以及一次性摘除这些引用——删图前的预检,避免删掉字节留下空画廊 |

admin 面走 oauth 的共享 JWT 中间件 + `RequireRole("ren")`(**超管专属**——目录人审是高权限运营面,普通 admin 不放行);**不经 site 绑定列**(它是运营人审,不是产品 S2S)。

## 4. 用户令牌写面(Bearer JWT + `catalog:edit`,前缀 `/api/v1/user/catalog`;wave 176)

catalog 的**第三张脸**,也是「用户写面」的起点。教义一句话:

> **actor 取自已验令牌,租户取自签发该令牌的 client——身份的任何一部分都不从请求体读。**

这正是与 S2S 写面的唯一区别。S2S 面上产品后端说「kungal 的用户 5 干的」,catalog 因为后端自证了身份而采信;后端一个 bug 或一次凭据泄漏,就能以任何人的名义写。本面上**没有可以撒谎的字段**:uid = 令牌 `id` claim,site = 令牌 `client_id` 对应 `oauth_clients.catalog_site`,两者都在服务端解出。

**鉴权链**(路径域 Fiber 中间件,顺序即拒绝顺序):

| 步 | 检查 | 失败 |
|----|------|------|
| 1 | `middleware.JWTAuth`:签名/过期(与 admin 面同一 accept-both verifier) | **401**(JWKS 不可达 → **503**,是本服务的故障而非调用方的) |
| 2 | 令牌 `id` claim > 0 | **401**(「令牌不指名任何用户」——票永不系统归因) |
| 3 | `scope` 含 **`catalog:edit`**(空格分隔,**整词**匹配) | **403**(message 点名缺失的 scope) |
| 4 | `client_id` claim 非空 | **403** |
| 5 | 该 client 在 `oauth_clients` 存在且 `catalog_site` 非空 | **403** |

第 4 步即「**一等登录令牌(`/auth/login`)被拒**」的原因:它没有 `client_id`(RFC 9068 §2.2 对它是可选),因而没有可归属的站点;若允许它自报 site,就等于把本面存在的意义(消灭断言)重新打开。用户令牌须经 OAuth 授权码流从某个 client 取得。

- **scope**:`catalog:edit` 是**用户 scope**(经 OP 同意页授予),与开发者平台的 **API key scope**(`internal/platform/devapi`)分属两套凭据、两条授予路径,不可混用。常量落在 catalog handler 包内,与 image 服务把 `image:upload` 写在自己鉴权中间件旁的先例一致。**唯一同名的是 `catalog:read`**(2026-09-06 起):`/v2/catalog` 只读面接受密钥**或**带该 scope 的用户令牌,所以同一个词在两条授予路径上都成立——仍然是一条请求一个凭据,不是把两套凭据合并。见 §5 的 public v2 face 条与 [developer-platform/10 §18](../developer-platform/10-native-app-integration.md)。

**第三方应用准入(wave R3,2026-08-17 起)**:自助注册的 user_login 应用**可以申请 `catalog:edit`**(此前 `selfServiceUserScopes` 按名拒绝)。第三方令牌走的就是本节这同一个面——**没有单独的 /v1 编辑路由**(E4 的裁定原文:「同一引擎 op 的 Bearer 投影,不是新写面」)。三条第三方专属规则:

1. **裁决帽**:第三方 client 的令牌永远 `ModerationCapped`——提案可,review/automerge/decline/revert 永不可,schema 投影里对它 `can_review=false`、`would_automerge=false`。这不是权限配置,是面的属性。
2. **未决提案帽**:经第三方 client 提交时,若该用户名下 open 状态的提案已有 **20** 条(跨租户计数、含第一方面提交的——提案表不记录提交面),新建被拒 **429**,message 给出数字与出路(等审核或撤回)。第一方面提交不受此帽。
3. **两句契约实话**(所有面共享,对第三方自动化尤其要紧):
   - **引用类校验发生在批准合并时,不在提案时**——`Validate` 只校形状(拿不到 db),撞上游键、被引用 id 存在性、车道归属都在 Apply 里查。提案保存成功 ≠ 能合入;审核者批准时可能得到 **422**(自 wave R3 起这些失败**保证**是 422 而非 500,提案可正常 decline 不再卡死)。不提供提案期预检:预检天生 best-effort(提案与合并之间随时可撞),写它进契约反而制造虚假承诺。
   - **提案引用的实体在提案期间被合并走 = 批准时拒绝**(404/422),不做静默 rebase——修订史永不记录提案人没写过的值。客户端经公开 redirects 面(`GET /v1/catalog/redirects`)重解析后重提。
- **前缀不相交**:`/api/v1/user/catalog` 与 `/api/v1/catalog`、`/api/v1/admin/catalog` 三者互不为前缀——Huma 注册在 Fiber **app** 上,路径域 `Use` 是唯一的闸,前缀一旦互相包含,S2S 的 Basic 链就会拦在用户调用前面。
- **spec**:两个写面同在 `docs/catalog/openapi.yaml`(tag `catalog-user`);运行时它是**独立的 humafiber API**,只是共用一份契约文档,便于调用方并排比较「断言 actor」与「令牌即 actor」。

### 4.1 `PUT|DELETE /user/catalog/works/{workID}/covers/{coverID}/vote` — 最佳封面投票(写)

用户写面的**首批 op**。语义、service、表、拒绝映射与 §2.13 **逐字相同**,只有两个身份值的来路不同:

- **无请求体**。S2S 面要断言的两个值(`site`、`actor.user_id`),恰是本面拒绝从线上读的两个值。
- 响应同形:`{ cover_id, vote_count, voted }`。
- 一人一作一票、`PUT` 到另一张封面 = 票搬家、`DELETE` 幂等 200、作品/封面不可投 → 404 —— 这些是**表的唯一键与 service 的规则**,不是某一张脸的意见,故跨面成立。
- `site` 仍只作来源标注、不入唯一键:同一个人经两个 client 登录投票,仍是**一张会移动的票**。

### 4.2 编辑提案与审核(写 + 只读投影,wave 177 三件套 + wave 178 审核面)

> ⚠️ **S2S 的编辑裁决端点已在 wave 181 删除**:`getEditProposal` / `amendEditProposal` / `mergeEditProposal` / `declineEditProposal` / `revertEditEntity` / `getEditSnapshot` 六条不复存在(404/405,不是 410)。理由同 §2.13——断言式 actor 意味着「后端说是谁就是谁」,一个 BFF 的 bug 或凭据泄漏即可代任意用户**裁决**编辑;跨仓普查确认它们零外部调用方。请改用本节的 op。两面**共用同一 editing engine、同一 registry、同一套站点 overlay**,只有 actor 的来路不同,故策略结论跨面一致。
>
> ⚠️ **过渡期留下的三条也已在 wave 185 删除**:`createEditProposal` / `withdrawEditProposal` / `getEditSchema` 不复存在(404/405,不是 410)。它们当初留着只为 **kun-letmoe-community 仍在实调**;letmoe 迁 Bearer 之后,跨仓普查(各兄弟仓 origin 分支)与 **48 小时生产访问日志**都确认零调用方,故按 wave 181 的同一套办法删除。孪生分别是 `createEditProposalUser` / `withdrawEditProposalUser` / `getEditSchemaUser`。**wave 183 起 `trust_tier` 在 infra 侧已有事实来源**——用户面在门口用权限键 `catalog.edit.trusted` 推导信任层级(见下方与 docs/auth/04 §2.3),letmoe 的 `ProposeTrusted` 通道在 Bearer 面同样成立,故删除不留能力缺口。
>
> S2S 编辑面**至此只剩读**,三条,各有各的理由,都不是过渡:
>
> - `listEditProposals` —— 第三人称统计(forum 个人主页、patch 创作者统计):那里的 `proposer_uid` 是**被看的那个人**,不是断言的「我」,故不属于清理的范畴。
> - `listEditRevisions` / `diffEditRevisions` —— **版本史读**,任何人都可读的公共投影,没有「令牌本人」这一维。

| op | 方法 · 路径 | 是什么 |
|----|-------------|--------|
| `createEditProposalUser` | `POST /user/catalog/edit/proposals` | 以令牌本人的名义提交编辑提案(策略允许时当场直编) |
| `withdrawEditProposalUser` | `POST /user/catalog/edit/proposals/{id}/withdraw` | 撤回**自己**的开放提案 |
| `getEditSchemaUser` | `GET /user/catalog/edit/schema/{entity_type}?entity_id=` | 字段 schema + **本令牌**的逐字段能力投影 |
| `getEditProposalUser` | `GET /user/catalog/edit/proposals/{id}` | 提案详情(含 amendments 与 effective_patch),wave 181 起是**唯一**的提案详情面 |
| `amendEditProposalUser` | `POST /user/catalog/edit/proposals/{id}/amendments` | 以本人名义修订开放提案(`{set?, unset?, note?}`;逐字段需 review 权) |
| `mergeEditProposalUser` | `POST /user/catalog/edit/proposals/{id}/merge` | 以本人名义合并开放提案(`{note?}`;逐字段 rebase,409 带冲突字段表) |
| `declineEditProposalUser` | `POST /user/catalog/edit/proposals/{id}/decline` | 以本人名义拒绝开放提案(`{note?}`,理由落 `decision_note`) |
| `revertEditEntityUser` | `POST /user/catalog/edit/revert` | 以本人名义回滚实体到历史版本(`{entity_type, entity_id, to_seq, note?}`;**无 `site`**——租户取自令牌 client) |

- **create 请求体 = 已删除的 S2S `EditProposalCreateRequest` 减去 `actor` 与 `site`**,即 `{entity_type, entity_id, patch, note?}`。这不是「精简版」,而是**把可以撒谎的地方全部删掉**:提案人 = 令牌 `id` claim,租户 = 令牌 client 的 `catalog_site`。响应与 S2S 逐字相同(`{proposal, merged, revision?}`)。
- **roles 取自令牌**:`middleware.JWTAuth` 的 `user_roles`(全局 `roles` claim ∪ `site_roles`)直接喂进该实体 family 的权限词表。因此**管理员令牌在本面同样触发自动合并**(kungal overlay:propose=open / automerge=review),与它在 S2S 面断言 `roles:["admin"]` 的结论一致;站点局部 moderator 只在**该站 client 签发的令牌**上成立(site_roles 的既有语义)。
- **withdraw 无请求体**:已删除的 S2S 撤回请求体只有一个 `actor`,减去之后什么也不剩。检查两道——先比对提案的租户与令牌 client 的 `catalog_site`(跨租户 → **403**),再由引擎校验「提案人 == 本人」(否则 **403** `ErrNotProposer`);已关闭的提案 → **409**,不存在 → **404**。
- **schema 投影不接受任何 actor 查询参数**:已删除的 S2S 版所带的 `user_id` / `roles` / `trust_tier` / `is_entity_owner` / `site` 在本面**从来不存在**——调用方无法询问「换成别人会怎样」。保留的 `entity_id` 描述的是**投影对象**(实体感知的 overlay 对它求值),不是调用者。
- **审核四件套(amend / merge / decline / revert)请求体 = S2S 版减去 `actor`(revert 再减 `site`)**,响应与 S2S 逐字相同(amend → `EditAmendmentView`,merge → `EditRevisionView`,decline → 关闭后的 `EditProposalView`,revert → `{proposal, revision}`)。审核者 = 令牌本人,`amender_uid` / `decided_by_uid` / 回滚 revision 的 `actor_uid` 都写它。
- **租户闸(四件套 + 详情读共用)**:先比对提案的 `site` 与令牌 client 的 `catalog_site`,不符 → **403**(先于任何引擎规则,跨租户调用方只知道「不是你的」);revert 无提案可比,租户即令牌 client 绑定值,直接作为 overlay 键与写入租户。
- **归属(ownership)是 catalog 自己持有的事实了(wave 178)**:`catalog_work.owner_user_id`(可空 bigint,**write-once**)——提交铸造(§2 submit)与**认领诞生**(claim 动作,`from_state IS NULL` 的那一次)各写一次,之后**永不覆盖**;NULL = 未知/历史行(手工回填脚本 `apps/api/cmd/migrate/backfill/owner-user-id.sql`,由 forum `galgame.creator_user_id` 与诞生事件两路补齐)。引擎经 spec 的 `OwnerUserID` 钩子**推导** `IsEntityOwner`(仅当钩子存在、调用者 uid 非 0、且存储 uid == 调用者 uid),因此 **kungal 的 owner-review 通道在用户面天然成立**,无需任何后端断言,forum 侧的镜像权限闸可以删除。
  - **推导只会把标志置 ON,永不置 OFF**:S2S 面断言的 `is_entity_owner` **照旧被采信**(某些 family 没注册钩子、某些产品有自己的归属定义),两者是并集关系。
  - **`trust_tier` 自 wave 183 起有了 infra 侧的事实来源**:令牌的角色若持有 catalog 权限键 **`catalog.edit.trusted`**,本面即以 `TrustTier = 2`(引擎的 `TrustedTier`,也是引擎唯一比较的层级值)求值策略;否则仍是 0。代码捆只给 admin/ren(等价于 letmoe 旧 S2S 断言给 staff 的标准),**产品站把这把键授给自己的角色(如 letmoe 的 `creator`)走权限矩阵控制台的叠加层,热替换 resolver,无需改代码或部署**。因此 **letmoe 的 ProposeTrusted 通道不再需要 S2S 后端代为担保**。S2S 面断言的 `trust_tier` 照旧被采信——两者是并集,推导只会把能力置 ON。(2026-09-09 起本键**只**管编辑引擎的信任层级;建档投稿免审是另一把键 `catalog.claim.trusted`,拆分动机与行为见 v2-implementation-notes 的 Stage 6 write。)
  - **贡献写入配额(2.23.0 起)**:`POST /v2/me/claims` 与 `PATCH /v2/me/claims/{id}` 共用一个按人滑动窗口计数器,窗口 `catalog.write_quota_window_hours`(默认 24 小时),超过 `catalog.claim_writes_per_day`(默认 100)回 **429 `QUOTA_EXCEEDED`**;持 `catalog.claim.trusted` 者按更高的 `catalog.claim_writes_per_day_trusted`(默认 500)。`POST /v2/me/proposals` 有同形的一对 `catalog.proposals_per_day` / `_trusted`,后者按 `catalog.edit.trusted` 判。**闸按动作而不按角色**:建档本来就**不需要任何权限键**(只要一把绑定了 catalog 站点的用户令牌),落 `pending` 的作品**已经在默认公开列表与搜索里**(两条读路径只排除 `hidden`),而 `catalog.claim.trusted` 只决定落 `live` 还是 `pending`——没有它,作品主人再发两条 `PATCH`(`withdrawn` → `live`)同样到得了 `live`。所以按权限设闸等于谁也没拦住。计数取自 `catalog_claim_event.actor_uid`(建档自己也写这张表),**零新表零迁移**。值设为 `0` 是该档位的紧急停摆开关,不是「不限」——没有「不限」这个取值,只有很大的取值。
- 错误映射沿用 S2S 面的口味:未注册字段键/空 patch/空 delta → **422**,策略拒绝 → **403**,实体/提案/目标 revision 不存在 → **404**,rebase 冲突/提案已关闭 → **409**;令牌缺失或无效 → **401**,缺 `catalog:edit` scope → **403**(message 含 scope 字样)。

**第三方应用的姿态封顶(wave 186b)**:令牌**签发自哪个应用**是权限的一维。经**第三方开发者应用**(`oauth_clients.owner_user_id` 非空)签发的用户令牌,**永远拿不到 `editing.TrustedTier`**,即使其 roles 持 `catalog.edit.trusted`;它只能**提案**(走各租户的 open/queue 通道),绝不自动合并。同理,它**永远不是审核面**:认领裁决四动作(`approve`/`decline`/`ban`/`unban`)与开放面的审核队列视图(§4.5)对它一律 **403**,先于权限检查。理由是**信任与审核都是「人 × 第一方 client」这一对的属性,而不是人单独的属性**:用户的 roles 会随令牌进入他授权的**任何**应用,不封顶的话,某站用权限台授出的信任只要成员在一个第三方 UI 上登录一次就被借走,而该站从未同意被那里编辑。封顶**只减不增**:人在产品自家面上的一切权限一字未改。

**封顶下沉进引擎与后台面(wave 187)**:186b 留下的两个洞已闭合,三个面现在说同一句话。

- **187a — 编辑引擎有了 client 维度**。`editing.PolicyContext` 新增 `ModerationCapped bool`(装配点断言「这个**面**不是下裁决的地方」,引擎本身仍对 OAuth/client 一无所知);用户面的 `policyCtx` 由 `isThirdPartyClient(clientFromCtx(ctx))` 唯一地填它——本包里 PolicyContext 只在这一处诞生,故任何现有或将来的 op 都不可能忘记问。置位后引擎**两个咽喉点**同时失败:`Policy.AllowsReview`(amend / merge / decline / revert 与 schema 投影的 `can_review` 全部经此解析审核资格)与 `allowsAutomergeWithOwner`(automerge 的**全部**规则)。因此第三方令牌**无论 roles 持不持 `edit.catalog.work.review`、无论租户姿态多开放**(含 `automerge=always`、`automerge=review`、`automerge=owner`、以及 catalog 已推导出的 owner 归属),都**只能提案入队**,且**不能裁决自己排进去的那条**。之所以必须落在引擎而非只包一层 HasPerm:`always`/`trusted`/`owner` 三条 automerge 规则**根本不查权限键**,只包 HasPerm 会让开放租户照旧当场落盘。**保留的**是 tier-0 陌生人本就有的:提案、以及撤回自己的提案(withdraw 不是裁决)。
- **187b — 后台面有了 client 绑定**。`/api/v1/admin/catalog` 的 `AdminGate` 在两条权限分支(`catalog.review` / `catalog.claim.review`)**之前**先解析令牌的 client(与用户面同一个 `OAuthClientLookup` 注册表):第三方应用 → **403**「a third-party application is not a moderation surface」;令牌所指 client 未注册 → **403**。先于权限判定,故答复不因人是不是 staff 而变,不能当探针用。
- ⚠️ **明知的缺口(已在测试里钉住)**:平台自家控制台经 `/auth/login` 登录,其令牌**根本不带 `client_id` claim**(见 `utils.TokenClaims.ClientID`),因此 `AdminGate` 对**空** client id 放行。空 claim 只可能出自本 OP 自己的第一方会话流(即正被放行的那个面),缺口窄;但它只在这一点为真时才窄。待第一方会话流也有自己的注册 client(OIDC 标准化,docs/auth/03)后,应删掉该放行分支,改为像用户面 `UserGate` 一样 fail-closed。
- **线上形状零变化**:三个 spec(`openapi.yaml` / `admin-openapi.yaml` / `public-openapi.yaml`)逐字节不变——封顶只改谁被拒,不改请求/响应形状。

**行级压制字段 `<field>.suppressed`(wave R1a,2026-08-16 起在产)**:上游 importer 拥有的行不属于编辑面(编辑面只看 curated 车道),但人有时需要让某一行**不再出现在任何读面**。办法不是删它——下一轮导入会把它重新推回来——而是给它记一条负知识。

- **形状**:凡支持此能力的字段 `F`,`getEditSchemaUser` 的 `fields[]` 里**多一个** key `F.suppressed`(`kind=list`、`diff_hint=items`),策略与 `F` 逐字相同(继承父字段的站点 overlay)。目前五个:`catalog.work.titles.suppressed`、`catalog.work.tag_ids.suppressed`、`catalog.work.credits.suppressed`、`catalog.work.roster.suppressed` 与 `catalog.character.aliases.suppressed`。
- **值 = 严格升序、去重的字符串数组**(不是集合语义的任意顺序数组)。乱序或重复 → **422**。元素是**内容派生**的行身份键:标题是 `title:<kind>:<lang>:<title>`(`kind` 是数字:0 official / 1 alias / 2 abbreviation),角色别名是 `alias:<kind>:<lang>:<name>`。之所以不用行 id:importer 删了重插同一行会换 id,压制会正好在它该生效的时候失效。
- **文本段必须是规范形式(wave 柱 7,2026-08-16 起)**:键里的自由文本段(标题、别名名)以**剥掉不可见控制符(零宽/BOM/bidi/word joiner)并去掉首尾空白(含全角空格)后的形式**参与身份。发一个非规范键 → **422**,错误里会把规范键递回来。原因:目录侧有一个字符串卫生作业会原地重写这些文本列,若键按原始文本组合,它跑过之后压制会静默失配、被压制的行重新出面且无任何东西报错。**注意这只抹「语义为零」的差异**——上游把文本本身改了(改错别字),压制过期是正确语义,不在此列。
- **悬空键合法**:只校格式,不校该行此刻是否存在——上游今天没推、明天推回来的行,压制照旧等在那里。
- ⚠️ **不要自己拼键**:格式在此列出是为了让你读懂请求,不是让你从渲染出来的文本反推。文本段的规范化、未来可能出现的实体 id 段,都会让手拼的键与服务端算出的键错开——而错开的后果是「保存 200、回读得到、永远不生效」。全部不可见字符构成的文本(生产有 1 行)规范化后为空,**没有合法键,因而不可压制**,只能走数据修复。
- **被压制的行仍物理留在表里**(importer 仍拥有它),只是**不出任何读面**,标题搜索与搜索索引同规排除。父字段 `F` 的编辑快照**照旧包含**这些行(它是全量替换语义,过滤掉会导致下一次保存把它们物理删掉)。
- **例外:作品标签 `catalog.work.tag_ids.suppressed`(forum todo #268,2026-10 起)是写侧压制,不是读侧排除**。键是 `tag:<canonical tag id>`(规范标签 id,即 `/v2/catalog/tags` 的 id,**不是**某个来源的标签名),压的是「这个规范标签不属于这部作品」,对**每个来源**都生效:合入时同一事务里删掉该作品上经 `catalog_tag_source_map` 解析到该标签的**所有来源**的 `catalog_work_tag` 行;此后 VNDB / Bangumi / DLsite 各标签导入作业写入前跳过该 (作品, 标签) 对(VNDB 周同步还会删掉漏进来的行),作品合并时压制随作品搬到存活作品并同样清掉存活作品上的对应行;规范标签合并(tagcanon merge)把被并标签上的压制键改指胜出标签,同样清行。所以读面**没有**任何压制过滤——行根本不存在。与人工车道互斥:`tag_ids` 里含一个已被压制的标签 → **422**(指向 `tag_ids.suppressed`,先单独解除压制);压制一个正在 `tag_ids` 里的标签 → **422**(指向 `tag_ids`);同一次编辑里「从 `tag_ids` 去掉 + 压制」是合法的。解除压制**不会**恢复行,下一轮导入自然补回。已知缺口:词表波新增一条 `catalog_tag_source_map`(把此前未映射的来源名映到一个已被压制的标签)不回头清既有行——VNDB 周同步会删掉,Bangumi / DLsite 行留到人工处理。
- 压制与解除各产一条 `entity_revision`,可 diff、可回滚、有归属,与普通编辑同一条审计通道。
- ⚠️ **通用渲染的 UI 注意**:如果编辑器是「遍历 `fields[]` 逐个渲染」,`F.suppressed` 会作为一个裸字符串数组出现。它要么按压制 UI 渲染(在 `F` 的行旁边给一个「隐藏此行」),要么显式跳过 `.suppressed` 后缀——**不要**当普通文本数组交给用户手打。

**撞上游键 → 显式 422(wave R1c,2026-08-16 起)**:凡存储唯一键**不含 source 维度**的列表字段,人工新建的行若与 importer 既有行同键,保存**整体拒绝(422,message 点名第一个撞键元素)**,而不是静默丢弃——此前的行为是「先删光 curated 车道再 `ON CONFLICT DO NOTHING`」:撞键行插不进去且无任何报错,一次保存就把人工车道整体蒸发。本波覆盖 `catalog.work.covers` / `catalog.work.screenshots`(撞 `(work_id, image_hash)`)、`catalog.work.labels`(撞 `(work_id, label_id, kind)`;存量 NULL source 边按机器行对待)、`catalog.work.links` 与 `catalog.label.links`(撞 `(source_id, external_id)` 锚且既有行非 curated)。credits(§2.5)与 character aliases 在各自字段波已按同一裁定落地。**这些新覆盖的字段今天没有 `.suppressed`**,422 文案如实说「上游行暂不可经编辑器重加/改样」,不指向不存在的压制字段;压制原语到位是后续字段波的事。

**已注册的 entity_type(wave R2a,2026-08-16 起)**:`catalog.work` · `catalog.character` · `catalog.release`(wave R2b)· `catalog.label` / `catalog.tag` / `catalog.engine` / `catalog.series`。编辑面按 `entity_type` 泛化,**新增一个类型不新增任何路由**——`getEditSchemaUser` 换个 `entity_type` 即可,三份 spec 逐字节不变。

- `catalog.character` 开的是**内容**:14 个标量(`display_name` / `lang` / `latin` / `description` / `gender` / 生日月日 / 血型 / 身高体重三围 / cup)+ `aliases`(**只含人工车道行**,上游别名不进字段值,要隐藏走 `aliases.suppressed`)+ `intros`(多语言,人工车道)。**身份不开**:`instance_of`(角色折叠)与外部锚仍归合并机器,永不注册。
- `catalog.release`(wave R2b,2026-08-16 起)开的是**既有行的就地编辑 + 隐藏**,六个字段:`kind`(冻结词表 0-4)/ `title` / `lang`(olang 词表 + 6 个 vndb 补码)/ `platform`(47 码冻结词表)/ `released`(**复合日期对象 `{y,m,d}` 或 null**,y∈[1950,2200] 必填、d 要求 m 在场;engine `KindDate` 的第一个使用者,这里就是该 Kind 的值形状定义)/ `hidden`(bool)。**没有新建 op、没有删除 op**(D8 裁定:能力缺席优于能力泛滥,引擎里没有这条路)。实体 id = `catalog_release.id`。
  - **`hidden` 的语义 = 写 `deleted_at`**,不是 `edit_suppressed_row`:该表全部渲染面与派生 job 本就过滤软删、importer 把软删行当占位不复活(有钉死测试)、release 行永不合并去重——三个先决齐备,压制因此零读路径改动。隐藏/解除隐藏都是普通字段编辑(可提案、可回滚、有归属)。锚→work 的身份解析**有意**不看软删(隐藏的 release 仍锚定身份,与 importer 占位语义一致)。
  - **人工编辑受柱 6 保护**:六字段全部盖 `field_provenance` 戳;`releasemeta`(填空日期)与 `workplatforms`(填空平台)在既有「只填空」守卫之上追加人工戳排除——人**清空**的日期/平台不再被机器回填。用户投稿铸的 curated 行日期自带 `user` 戳(「curated release」从此有实体标记)。
  - **隐藏行的发现面**:`getCatalogWorkByIDUser` 传 `include_hidden=true` 时返回含隐藏行的 `releases[]` 并逐行给 `hidden` 标记;缺省载荷与 S2S/公开面逐字节不变(`hidden` 字段 omitempty)。
- kungal 租户下 character 的 `automerge` 是 **never**(与词表同档,不与 work 同档):一个角色被它出现过的每一部作品共享,直落的波及面接近词表。有 review 权也只入队。
- **多语言简介的折叠规则修正(同波)**:作品与角色的简介读面都是「每 lang 只渲染一条」,此前排序让 **curated(source 12)排在所有上游 importer 之后**,于是人工写的同 lang 简介保存成功、回读得到、却永远不出面。现已改为**同 provenance 档内人工车道优先**(顺序:`provenance` → 人工车道 → 其余)。生产上有 10 部作品的简介渲染文本因此改变——**这是修复不是回归**,每一条都是「人保存过的文本终于开始出面」。`provenance` 仍排在最前,所以机翻永远不会盖过原文。

### 4.3 认领生命周期(投稿 + 八动作 + 我的认领,wave 179)

> ⚠️ **S2S 的两条认领写端点已在 wave 185 删除**:`submitCatalogWork`(`POST /api/v1/catalog/works/submit`)与 `actOnCatalogClaim`(`POST /api/v1/catalog/works/{id}/claim-actions/{action}`)不复存在(404/405,不是 410)。理由同 §4.2——断言式 actor 意味着「后端说是谁就是谁」,一个 BFF 的 bug 或凭据泄漏即可代任意用户投稿、撤回,乃至**裁决**别人的投稿。它们当初留着只为 **kun-galgame-patch(moyu)仍在实调**;moyu 迁 Bearer 之后,跨仓普查与 48 小时生产访问日志确认零调用方,故按 wave 181 的同一套办法删除。孪生即本节的 `submitCatalogWorkUser` / `actOnCatalogClaimUser`——两面**曾共用同一 service、同一状态机、同一 `catalog_claim_event` 账本**,只有身份的来路不同,故删除的是门,不是任何语义。

| op | 方法 · 路径 | 是什么 |
|----|-------------|--------|
| `submitCatalogWorkUser` | `POST /user/catalog/works/submit` | 以令牌本人的名义投稿:铸造 pending 认领(注册行 + 内容 + 诞生事件,一个事务),并把本人盖成 `owner_user_id` |
| `actOnCatalogClaimUser` | `POST /user/catalog/works/{id}/claim-actions/{action}` | 以令牌本人的名义推动认领:`claim`/`submit`/`publish`/`withdraw`(须**本人是条目所有者**——**或该条目尚无主时的第一认领人**,此时动作即认领)或 `approve`/`decline`/`ban`/`unban`(须令牌 roles 持 `catalog.claim.review`) |
| `listCatalogClaimsMine` | `GET /user/catalog/claims/mine?claim_state=&before=&limit=` | **本人**在**本令牌站点**上动过的认领(即 S2S `listCatalogClaimsByUser` 的自照版),响应同为 `CursorPage<UserClaimItem>` |

- **请求体 = 已删除的 S2S 版减去 `site` 与 `actor`**:submit 为 `{product_work_id?, fields, released?}`,action 为 `{product_work_id?, reason?}`。投稿人/操作者 = 令牌 `id` claim,租户 = 令牌 client 的 `catalog_site`。响应形状与 S2S 版逐字相同(`WorkSubmitResponse` / `ClaimActionResult`),幂等规则(`product_work_id` 给了 = claim 键精确;没给 = 只认 payload 里的身份锚;两者皆无 = 重试会二次铸造)也逐字相同。
- **权威一分为三**:
  - **审核四动作**——令牌 roles 经 catalog family 的权限词表解析 `catalog.claim.review`,与 S2S 面解析断言 actor 的**同一个 resolver**(由 DB 权限 overlay 热替换,故权限台授权即刻生效);不足 → **403**。
  - **所有者三动作(`submit`/`publish`/`withdraw`)——「无主即认领,有主即他人」**:
    - `owner_user_id` 是**别人** → **403**。这是本波**新长出的牙**:S2S 面只校验租户(uid 是后端断言的、只能采信),在 uid 无法断言的面上,把它和所有者对一次是免费的。
    - `owner_user_id` 为 **NULL** → **放行,并在同一条 UPDATE 里把调用者盖成所有者**(write-once,与 `claim` 动作、投稿铸造同一套规则)。这不是宽容,**这就是产品的主手势**:注册表的大宗是机器导入的镜像存量,躺在 `draft` 且无主(prod 2026-08:kungal 有 **53,486** 条这样的 draft;pending/declined **零**条无主),forum 向导的「认领这部游戏」正是一个人对其中一条调 `publish`。若把无主判成拒绝,等于用一个看起来像安全检查的规则 403 掉整个功能。**第一个动它的人成为主人**,此后上一条把其他人挡在外面。
    - 检查与盖章同在 `SELECT ... FOR UPDATE` 事务内:两个认领者被串行化,输的那个撞上的是**迁移规则的 409**(它要的起始状态已经没了),而不是半盖的所有权。
    - **staff 面不参与认领**:`RequireOwner` 未置时(staff 审核队列)移动无主认领**不盖任何所有者**——curator 按定义是在裁决别人的认领,移动一条不该把它变成他的。
  - **`claim`(none→draft)**——任何已登录用户皆可,因为这个动作**就是**上一条所检查的归属的诞生;它照旧要求 `product_work_id`,并沿用 write-once 盖章(已有所有者的行永不改归属)。
- **租户对审核动作也传**(与 S2S 面不同:那里为让 curator 跨租户裁决而把 site 置空)。本面的 moderator 是经**某一个产品的 client** 到达的,该 client 绑定的站点是它唯一可裁决的租户;跨租户 → **403**(既有租户闸直接给出)。平台级队列是 staff 面(`/api/v1/admin/catalog`)的活,那面背后是 staff JWT 而非 per-product 令牌。
- **`mine` 无 uid 参数**:uid 与 site 全部取自令牌,故它天然只答「我的」。`claim_state` 用与全站一致的闭合词表解析器(非法值 → **400**,message 为同一句),`before` = 上一页末行的 `last_event_id`,`total` 即该用户的统计值(「我发布的」= `claim_state=live&limit=1`)。
- **S2S 认领面剩下的全是读**(wave 185 删掉两条写之后),不是过渡期的残留:`listCatalogClaimsByUser`(**读别人的**认领,forum 的个人资料页靠它)在用户面**故意没有对应 op**——`mine` 是本人的列表、不是任何人的;`listCatalogClaimEvents` / `listCatalogEditRevisions` 两条游标 feed(产品侧对账 cron 的面)、`revisions` / `diff` 两条版本史读、各类第三人称统计投影与 staff 审核队列**仍只在 S2S / admin 面**——它们要么是机器消费者的面、没有「令牌本人」可言,要么是公共读、本就不问是谁。wave 180 后**人类写与人类只读均已在用户面齐备**,wave 181 与 185 依次删掉了 S2S 上残留的孪生:S2S 面上**不再有任何写**,更没有任何需要断言 uid 的人类动作。
- 错误映射沿用 S2S 面:非法迁移 → **409**(带 `ClaimTransitionInfo`),重复投稿 → **409**(带 `WorkSubmitConflictInfo`),作品不存在 → **404**,未知 action → **400**,`decline` 缺 reason / `claim` 缺 `product_work_id` / 投稿缺 `display_name` → **422**,越权(条目属于他人、跨租户、无审核权)→ **403**。
- **铸造时年龄轴按 refs/anchors 派生(2026-08-26 起)**:铸造 stub 的每条路(wave R3 之后只剩 v2 `POST /v2/me/claims`,带 refs 且 `field_values` 未显式给 `catalog.work.content_rating`;wave R4 起显式给了就照给的铸,派生整条跳过)在落行前查 `src_vndb`(非补丁 release `minage>=18 OR has_ero`)与 `src_bangumi`(`nsfw` 或 wiki 维护的「R18」meta_tag),命中即铸 `content_rating=2`;查不到或 staging schema 缺席(dev/test)→ 照旧铸 0,**永不因派生失败拒绝认领**。派生值直写列、不盖 provenance 戳,人工编辑随时可改。兜底 = 每周三 `backfill-release-meta` 的分级车道,证据阶梯 **vndb → dlsite age → erogamescape `erogame` → bangumi(nsfw/meta_tag)**,只填 `content_rating=0` 的行;成因:认领波曾铸出 16 部年龄轴空默认 0 的成人作品,而 v2 认领把 refs 只转成 links 不落锚,周车道也救不了它们。
- **铸造前的同名软闸(2026-09-05 起)**:只有**铸造**路走这道闸(`work_id`、以及能解析到存量作品的 `refs`,两条都是**认领**,没有新行可重)。落行前把本次提交的 `display_name` 与 `catalog.work.titles` 逐条折叠(NFKC 小写 + 去掉含 U+3000 的全部空白),与**同 medium** 的存量作品比对:命中即整个事务回滚,答 **409 `DUPLICATE_SUSPECTS`**,`suspects[]` 列出这些作品(`id` + `display_name`,至多 8 条,因为答案是给人看的确认框、不是普查),**一行不写**。同一请求体带 `confirm_duplicates: true` 重发即照旧铸造,且铸后仍照旧把这些对子记成 pending match candidate——确认是投稿人说「这是两部不同的作品」,不是替对账车道下判决(那条车道拿着日期、refs、标签等投稿人根本不会传的证据)。折叠式与准入门槛**复用去重探测器自己的语料**(`WorkTitleFoldSQL` / `WorkDupeCorpusSQL`):正式标题与 `display_name` 折叠后 ≥2 runes 即参与比对(2026-11-06 起;此前要求 ≥4 runes 或恰好 3 个 CJK 汉字,`黄莓C` 因此对所有闸和探测器隐形),别名仍按 ≥4 runes / 3 个汉字;单字标题永不触发。闸与探测器的语义不许分叉;跨 medium 不比对,因为跨媒介同名改编是 xmedia-import 有意铸的。

### 4.4 用户令牌只读面(wave 180)

wave 176-179 把人类的**写**搬完了;本波搬的是搬完写之后还留在 S2S 面的**四件人类只读/取字节的活**——编辑器启动读、提案列表(自照 + 审核队列)、封面票数、编辑图上传。它们都还带着一个 forum 必须**断言** uid 的参数(`?uid=` / `proposer_uid` / `actor_uid` 表单字段),而那正是本面存在的意义要消灭的东西。搬完之后,**forum 在 catalog 上不再有任何断言人类身份的 S2S 调用**。

> **wave 181 收尾**:搬迁完成之后,S2S 面上那些已无外部调用方的孪生端点被**删除**(§2.12 / §2.13 / §4.2 的 ⚠️ 块列出全部八条 + 图片上传),`?uid=` 与 `covers[].voted` 也随之从 S2S 读面消失。此后「以某个人的名义」这件事在 catalog 上**只有一扇门**,即本面。

| op | 方法 · 路径 | 是什么 |
|----|-------------|--------|
| `getEditSnapshotUser` | `GET /user/catalog/edit/snapshot?entity_type=&entity_id=` | 实体当前的注册字段值(编辑器的 bootstrap 读),响应 `EditSnapshotResponse`(wave 181 起是**唯一**的 snapshot 面) |
| `listEditProposalsUser` | `GET /user/catalog/edit/proposals?entity_type=&entity_id=&status=&limit=&mine=` | 提案列表:`mine=true` 是**本人**的提交史,`mine` 缺省是**审核队列**;响应 = S2S `EditProposalListResponse` 逐字相同 |
| `listCatalogWorkCoversUser` | `GET /user/catalog/works/{id}/covers` | 一部作品的封面票数,每张带**本令牌用户**是否投过(`{work_id, covers:[{id, image_hash, vote_count, voted}]}`) |
| `getCatalogWorkByIDUser` | `GET /user/catalog/works/{id}?include_hidden=` | 按 catalog id 读一部作品(与 S2S work-detail 同一响应束,wave R2b 起);`include_hidden=true` 时 `releases[]` 含编辑者隐藏的行并逐行标 `hidden: true`——这是隐藏 release 唯一的枚举面(解除隐藏的入口) |
| — | `POST /user/catalog/edit/images`(multipart:`file`、`preset`) | 编辑面图片上传;**不在 spec 里**(multipart 不入 Huma 面,见下) |

- **`mine` 与队列是一条路径上的两份权威**,这是本波唯一的新规则:
  - **`mine=true`** = 本人的提交史,除网关链外**不需要任何权限**——问的是自己的事。`proposer_uid` **不是参数**(布尔正是为了让它指不了别人),`site` 也**不是参数**(恒为令牌 client 的 `catalog_site`),故没有任何写法能翻到别人的或别租户的列表。
  - **`mine` 缺省** = **审核队列**,读到的是别人的开放工作(含 patch、提案人、决策备注),因此要求与 §4.2 裁决三件套(amend/merge/decline)**对该 `entity_type` 完全相同的审核权威**:令牌 roles 经该 family 的权限词表,由该 family spec 自己的逐字段 review 规则求值(实现上即 `SchemaProjection` 至少投影出一个 `can_review=true` 的字段——**没有另造一个「队列专用」权限键**,否则就是第二套要和第一套保持同步的权威)。不足 → **403**(message 提示可改用 `mine=true`)。
  - `entity_id` 会一并参与求值,故 **kungal overlay 的 owner-review 通道在队列上同样成立**:条目的所有者可以读**自己那条**的队列(`entity_type` + `entity_id`),但读不了整个类型的队列——归属是关于一个实体的事实。
  - `entity_type` **必填**(权威是按类型解析的),`entity_id` 可选,`status` 词表与 `limit` 上限(200,默认 50)与 S2S `listEditProposals` 逐字相同,非法 status → **422**。
- **snapshot 与 covers 不设租户闸**,这是**读面的既有教义**(§4.3 之外的读一律跨站开放),写下来免得被当成漏检:
  - `snapshot` 投影的就是各公共读早已渲染的当前字段值,里面没有任何租户私有事实;闸住它只会挡住 kungal 的编辑者预览一部 letmoe 认领了的作品,却什么也没藏住。
  - 封面票数同理:票数与封面一样是公共的,令牌新增的只有「**我**投没投」这一条属于调用者自己的事实。
  - 两者仍在完整网关链之后(客户端绑定的 `catalog:edit` 令牌);作品不存在 → **404**,实体/未注册类型不存在 → **404**(引擎映射)。
- **封面票数读 = S2S 作品详情里那份票数投影加上「我」**:同一个 `ReadService.WorkByID` + `ReadService.CoverVotes`(**一次批量查询**,永不逐封面查),同一套语义(票**永不**改封面顺序、永不动编辑位 pin;它只在读面的竖版选举里排在编辑钉之后,spec 2.75.0)。item 形状是详情里 `WorkCover` 的投影子集(`id` / `image_hash` / `vote_count`)再加 `voted`,因为要票数的 UI 手里已经有详情了。**`voted` 只在本面存在**(wave 181 起 S2S 详情连字段都没有了):它需要一个已验的观看者,而那正是本面唯一多出来的东西。
- **图片上传:上传者取自令牌,无 `actor_uid` 表单字段**(wave 181 起 S2S 孪生已删,本面是唯一的上传面)。其余与它当初**逐字相同**——同一份 preset 白名单(`galgame_banner` → `catalog_cover`、`galgame_screenshot` → `catalog_screenshot`)、同一个 catalog 站身份(故日常 refping 照旧保活)、同一套上游限额与错误映射(配额/审核拒绝 → **400**,上游失败 → **502**,未配置图床 client → **503**)。上传者 `first_uploader_sub` 取自**令牌 `id`**;旧 S2S 孪生的 `actor_uid` 字段即使带上也**被忽略**。
  - **它不进 OpenAPI**:body 是 multipart,故是普通 Fiber 路由而非 Huma op。契约就写在这里。
- 其余三条 op 与 §4.1-4.3 同在 `docs/catalog/openapi.yaml`,tag `catalog-user`。

## 4.5 开放面的审核队列视图(wave 186a)

审核队列不止在员工面和用户面各有一份:**开放 API 的 works 列表**也开了一扇按租户钉死的队列门 —— `GET /v1/catalog/works?status=pending`。它在本目录出现,是因为它用的是**本域的权限与租户模型**,虽然端点住在开放面的 spec(`public-openapi.yaml`)里。

- **词面**:`status=live|pending`,缺省 `live` = 今天的公开人口,**与本波前逐字节一致**。`pending` 选的是 `claim_state=pending`(`ClaimLifecycleService.PendingClaims` 读的同一列),**不是**注册行的 status 值 —— 注册行 status 轴 `live|stub|merged` 里根本没有审核态,投稿铸造出来就是 `live`。
- **双凭据**:机器键走 `X-API-Key`,`Authorization` 留给**审核员本人**的访问令牌(`middleware.OptionalJWT`,永不拦截,故既有调用方零影响)。
- **四道 403**:无用户身份 / 令牌未绑 client 或 client 未绑 `catalog_site` / **第三方应用**(`owner_user_id` 非空)/ roles 不持 `catalog.claim.review`。
- **租户钉死**:队列只出该 client 的 `catalog_site`(与 §4 的 `userActor` 同一套推导);`site=` 指名别人的站是 403,**不是**静默改回自己。平台级队列仍只在 admin 面。
- **拒绝永远响亮**:绝不静默降级回 live 集合 —— 审核员拿到空页会判定队列是空的。

契约与全部条款见 [developer-platform/02 §3.2.9](../developer-platform/02-public-api.md)。

## 4.6 游戏时长上报面(开放 API,`/v1/playtime`)

**它不在本节其余四张脸的家族里** —— 它住在开放 API 面(`/v1/*`),契约在 `public-openapi.yaml`,开发者在**开发者门户**里就能读到。放在这份文档里,是因为它写的表(`catalog_user_playtime`)和它喂的聚合(`catalog_work_playtime` 的 `nextmoe` 源)都是 catalog 的。

### 凭证:只有用户令牌,没有 API key

开放 API 的其余每一扇门都以机器 key 开路,这一扇不是,理由是**一个凭证已经够了**:

> 绑定 client 的用户访问令牌本身就带齐两个身份 —— `id` 说是哪个人,`client_id` 说是哪个应用。

再加一把 API key,证明的是已经证明过的事,代价却是**同一个 scope 词写在两个注册表里**(`developer_api_keys.scopes` 和 `oauth_clients.allowed_scopes`),两处授予、两处撤销。于是必然出现「key 有而 client 没有」的工单,而排查的人要先知道存在两套 scope。所以:一个凭证、一处吊销。`playtime:read` / `playtime:write` **不再判定**——任何已开通用户登录的应用都可以调这张脸。

链是 `JWTAuth → PlaytimeGate`:
1. 令牌指名一个用户(时长是某个人的);
2. 令牌**绑定 client**(应用 id 是主键第三段,也是剔除坏应用的把手;`/auth/login` 的一等会话令牌无 `client_id`,在此被拒);
3. 按 (应用, 用户) 限流(120 次/分)。限流器故障时**放行** —— 它是防跑飞的护栏,不是授权判定,Redis 抖一下不该让所有人记不了时长。

**不要求 `catalog_site` 绑定**:catalog 三张写面从它解析租户,因为它们写的每行都归属某个产品站;而时长归属的是用户与应用。要求 catalog 租户等于把这张脸存在的意义全挡在门外。

### 开发者怎么拿到能登录的应用

在**开发者门户自助注册**,不进 admin.nextmoe.dev。建 app 时带上 `user_login`:

```json
{ "name": "Kurumi", "user_login": {
    "redirect_uris": ["http://127.0.0.1:53682/callback"],
    "scopes": ["openid", "profile"] } }
```

后端据此把 app 置为 `is_public` + `grants: [authorization_code, refresh_token]`,并把申请的 scope 写进 `allowed_scopes`。四道护栏见 [developer-platform/05](../developer-platform/05-developer-portal.md) 的自助登录一节:回调白名单(仅 `https://` 与 `127.0.0.1`/`[::1]` 环回)、强制 PKCE、保留名拒绝、第三方姿态。桌面管理器走 RFC 8252 原生应用模式,环回回调**按端口无关匹配**(端口是运行时才知道的)。

### 端点

| op | 路径 |
|---|---|
| `reportPlaytime` | `PUT /v1/playtime/works/{workID}` |
| `reportPlaytimeByRef` | `PUT /v1/playtime/by-ref/{source}/{externalID}` |
| `reportPlaytimeBatch` | `POST /v1/playtime/batch`(≤200,逐条成败) |
| `listOwnPlaytime` | `GET /v1/playtime/mine?updated_since=` |
| `getOwnPlaytimeForWork` | `GET /v1/playtime/works/{workID}` |

`by-ref` 决定这张脸**能不能被接入**:管理器手上是 VNDB id 或 DLsite workno,从来不是我们的 work id;强制要 work id 等于把映射问题推给每一个应用作者。**只有 exact 锚解析** —— probable 链接是线索不是身份,拿它归属别人的时长就是记到错的游戏上。

### 数据模型三条(细节见 `model.CatalogUserPlaytime` 类型注释)

1. **粒度 = (user, work, client)**。两个管理器是对同一件事的两次独立测量,谁也不权威。分开存意味着写入时不必猜谁覆盖谁,也意味着乱报的应用**可以按名字整体剔除**。**无 site 列** —— 对第三方启动器它永远是空的,而恒空的列是 schema 一直在问、没人回答的问题。
2. **上报绝对总量,永不是增量**。增量在每次重试上重复计数、在每次重装上归零。重发同一个数字是 no-op,这是本面可以无脑重试的根据。
3. **一人在一部作品上的时长 = 各 client 的 MAX,不是 SUM**。两个管理器盯同一个存档不是两周目。

### 公开聚合

由 `cmd/aggregate-user-playtime` 离线产出,**没有任何用户写入能同步移动已发布的数字**。只统计 `finished`;先按用户把各 client 折成 MAX 再对用户取中位数(`percentile_disc`,真实观测值,与 vndb / erogamescape 同语义);**少于 3 个完成者不发布且删行**(用户 2026-08-09 裁定)—— 两个人定义的中位数比没有更坏,跌破阈值必须停发而不是冻结。计入还要过 `minutes ∈ [10, 60000]`。**这些闸只管投票权不管存储**:用户自己的行原样存、原样读得回来。

## 4.7 用户评分(全网一人一作一份;`/v2/me/ratings` · `/v2/me/work-records` · `/v2/ratings`;2026-10-11)

论坛与 LetMoe 原本各有一张形状相同的评分表(整数 1-10 总分、八项可选子分、五档推荐、三档剧透、短评)。现在评分与游玩时长、游玩状态一样由 catalog 统一存储:在一个站写的评分,就是所有站上的那一份。

- **表 `catalog_user_work_rating`**:`(actor_uid, work_id)` 唯一——评分是人的判断,不是某个应用的测量,所以不像时长那样按 client 分行。`overall` 1-10;`art/story/music/character/route/system/voice/replay_value` 可空 1-10(空 = 未评;论坛历史上的 `0` 导入为空);`recommend` 1-5(strong_no…strong_yes);`spoiler_level` 0-2(none/portion/serious);`short_summary` ≤2000 字符,**Markdown**(2.83.0 起;@kungal/editor 写的 NextMoe 方言:CommonMark + GFM 删除线/自动链接,`||行内剧透||`、`:::spoiler … :::` 块剧透,每个换行都是硬换行,所以旧的纯文本短评保持原样分行),存的是原文、不改写;写入时由中央 `markdown.CookShort` 烹成 `short_summary_html`(消毒后的 HTML,站点原样显示;剧透为 `class="kun-spoiler kun-spoiler-hidden"`;原始 HTML、图片、标题、表格、数学、缩进代码块都作文本)、`short_summary_text`(纯文本,剧透一律 `███`,保留换行)、`short_summary_has_spoiler`,外加内部的 `short_summary_cooker`(烹它的 `markdown.ShortVersion`,0 = 未烹);版本变了由 `cmd/migrate catalog` 重烹,不动 `updated_at`/`changed_at`,再由手动的 `recook-rating-summaries -apply -bump` 推给各站镜像(顺序见 v2-implementation-notes 的 2.83.0 一节);审核仍看原文;`client_id`/`site` = **首次写入**它的应用,之后从别的应用编辑也不变。各取值范围由 CHECK 钉死。
- **评分带作者的游玩状态**:两站的评分卡都显示作者玩到哪了,而游玩状态当时没有公开读面(2.50.0 起有了,见 §4.8),所以每条评分都带 `work_state`——作者在该作品上**当前**的状态,读取时从 `catalog_user_work_state` 取,评分行里不存副本。状态改变或删除会推动该评分的 `changed_at`,从而进入 feed。
- **两个时间**:`updated_at` = 作者最后编辑评分的时间,导入保留源站的值;`changed_at`(不在评分对象上公开)= catalog 最后改动这一行的时间(编辑、状态变化、合并、导入),`/v2/me/ratings` 与 `/v2/ratings/changes` 都按它排序。只有一个时间的话,导入的评分带着历史 `updated_at`,会落在已经跑过的镜像游标之前、永远同步不到。
- **id 稳定**:编辑保留 id;作品合并时同一人在两边都评过,保留较新那条的 id,另一条留墓碑;删除写墓碑,之后再评得到新 id。各站的点赞与讨论串挂在这个 id 上。
- **`/v2/me/ratings`**:列表(按更新时间升序,`cur_` 游标,`work_ids=` 批量读)/ 读 / PUT / DELETE。PUT 替换全部字段,原样重发不写任何东西。不需要 scope(同游玩状态)。**任何应用都能写(2.49.0 起,同游玩时长)**:短评在所有站公开,第一方站点在自己的写入路径里先做内容审核;第三方应用送来的短评由中央在写入前过 trust 词表检查(site `nextmoe`,500ms 超时即放行),只在短评非空且与已存不同时检查,`deny` 是 `422 VALIDATION_FAILED`(`/short_summary`,work-records 上是 `/rating/short_summary`,reason `NOT_ALLOWED_VALUE`,整次不写);写入后异步送 trust 扫描(kind `user_rating`,subject_id 为评分 id),标记出的由版主经 `DELETE /v2/moderation/ratings/{id}` 删除。在 `/v2/me/work-records` 上第三方令牌不带评分时保留原评分(第一方不带则是删除),这是为兼容只写状态和时长的旧集成;第三方删评分走 `DELETE /v2/me/ratings/{work_id}`。
- **`/v2/me/work-records/{work_id}`**:GET / PUT 游玩状态 + 本应用的时长 + 评分,**一个事务**,给「一个弹窗同时提交」用。PUT 替换整条记录,缺省或为 null 的部分即删除(时长只删本应用那一行)。
- **`/v2/me/works`** 每项多一个 `rating`;只评过分的作品也算「记过」。
- **`/v2/ratings`**(应用密钥或带 `catalog:read` 的用户令牌):按 `work_id=` / `user_id=` 列表(按创建时间倒序)、`/v2/ratings/{id}`,以及**镜像信道 `/v2/ratings/changes`**:写入与删除按 `(changed_at, id)` 排序,与 `/v2/catalog/changes` 一样压后 5 秒,只有满页才给 `next_cursor`。作品被删除时,它上面的每条评分会以 `gone: true` 重新出现在本信道;作品恢复时再以在用记录重新出现(删除与恢复都会刷新这些评分的 `changed_at`,游标已越过它们的镜像也能收到)。
- **`DELETE /v2/moderation/ratings/{id}`**:版主删除,经 feed 传到所有站。门槛是专用权限 `catalog.rating.moderate`(moderator / admin / ren 角色默认具备,权限控制台可授予别的角色),**不是**「有任一审核权限」:生产上权限控制台给 creator 授了全部目录审核权限,2.46.1 之前这 80 人也能全网删任何人的评分。站点自己的「删他人评分」权限中央不认,没有这个权限的令牌回 403。**只认全局角色**(2.46.3 起):令牌里同时带着它所属站点授予的站点角色,别的权限按两者并集判,这一个不算站点角色。因为站点版主管的是本站,而评分删了是全网消失;2.46.3 之前,论坛和 moyu 各 41 名站点版主里有 39 人没有任何全局角色,也能全网删评分。收藏夹版主面(`catalog.folder.moderate`)仍按并集判。
- **`client_id`** 是首次写入这条评分的应用;站点拿它和自己的 client id 比较来区分「经本站写入」与「只是镜像来的」(动态、萌萌点只对前者)。`site` 不能这样用:moyu 的 client 也绑在 kungal 站点上。
- **公开聚合**:见 §2.4 `ratings` 块的 `nextmoe` 源。
- **生命周期**:注销账号删除其评分(写墓碑);作品合并见上。
- **初始导入(已退役)**:`cmd/import-user-ratings` 在上线和每站切换时把论坛 `galgame_rating`(保留原 id)和 LetMoe `game_rating` 导进中央;三站切换完成后于 2026-10-13 删除。它留下的唯一约束是 catalog 自己发的评分 id 从 1,000,001 起(迁移里的序列下限,论坛原 id 都在其下)。台账表 `catalog_user_work_rating_import` 不再由迁移创建,生产上的旧表待删除。

## 4.8 公开游玩记录与隐私开关(`/v2/work-records` · `/v2/me/privacy`;2026-10-13,spec 2.50.0)

各站个人主页要展示「想玩 / 在玩 / 玩过 / 搁置 / 抛弃」的游戏库。此前别人的游玩状态只能从他写过的评分上看到(`work_state` 随评分公开),没评分的状态与全部时长都只有本人可读。

- **`GET /v2/work-records?user_id=`**(应用密钥或带 `catalog:read` 的用户令牌,与 `/v2/ratings` 同闸):该账号**有游玩状态**的作品,每项是 `work_record`——与 `/v2/me/work-records/{work_id}` 答给本人的同一形状:`work_state`(此面恒非 null)、`playtime`(各应用上报的最大分钟数,无则 null)、`rating`(无则 null)。只有时长或只有评分的作品不列出:库的定义是「标了状态的作品」,标签页按状态分。
- **排序与分页**:按 `work_state.updated_at` 倒序、同时刻按 `work_id` 倒序,`cur_` 游标;`sort` 只有 `updated_desc`(缺省;2.87.0 起见 4.8.1)。走 `(actor_uid, updated_at)` 索引。
- **筛选**:`state=`(逗号分隔,五值封闭词表)、`content_limit=sfw|nsfw`(与 `/v2/catalog/works` 同一条显示轴,同一个 `displayLimitWhere`)。不是 live 的作品(stub / merged / quarantine)一律不列出,所以 `sfw` 与 `nsfw` 两次的计数之和等于不筛的计数。
- **计数**:`facets=state` 在同样的筛选之后给五个状态各自的数,**`state=` 也算在内**(与全平台的分面同一口径,检索通道同样如此),五个桶按词表顺序恒出现(0 也出);标签页的数字取自不带 `state=` 的那次请求(「全部」页,或单独一次 `facets=state&limit=1`);`include_total=true` 给总数。两者共用一条 `GROUP BY state` 查询。隐藏 nsfw 的读者带 `content_limit=sfw`,列表、总数与分面一起变,站点不必自己补算。
- **隐私开关**:表 `catalog_user_privacy (actor_uid PK, play_records_private bool, updated_at)`,**没有行即公开**——游玩记录默认公开,存量账号也一样(2026-10-13 产品裁定,知情于论坛曾在时长页写过「逐条游玩记录是私密的」;那句话需要论坛同步改掉)。设为 private 后,`/v2/work-records?user_id=` 对除本人以外一律 `403 PLAY_RECORDS_PRIVATE`(本人用自己的用户令牌仍可读,但那要 `catalog:read`,而三站与 App 的用户令牌都没有这个 scope,所以本人走下面的 `/v2/me/work-records`);不用 404,因为主页要能区分「没公开」和「什么都没标」。时长与状态共用这一个开关。
- **评分不受开关影响**:评分本来就是公开行为,`/v2/ratings` 照常公开,评分上的 `work_state` 也照常带。
- **`GET /v2/me/work-records`**(2.51.0):本人自己的列表,参数、排序、分面与公开面相同,只是没有 `user_id`;**不看隐私开关**(是本人看自己的主页);只要用户令牌、不要 scope,与 `/v2/me/work-records/{work_id}` 同闸。补这个面的原因:公开面的用户令牌通道要 `catalog:read`,而下游各站与 App 的令牌都没有,给它们加 scope 要改 client、补存量会话、App 还要重新登录。
- **`GET /v2/me/privacy`**:只要用户令牌,不要 scope;从未改过的账号答 `{"play_records":"public","updated_at":null}`。**`PATCH /v2/me/privacy`**:只改请求体给出的开关(`play_records`: `public|private`),空体不改任何东西;值没变不推 `updated_at`。读写都是任何应用的用户令牌即可(第三方也行,不要 scope),与 2.49.0 起第三方可写评分同一口径。
- **生命周期**:注销账号连同这一行删除(`PurgeAccount`)。无用户合并。
- **迁移**:`go run ./cmd/migrate catalog`(生产即部署自带的 `migrate-catalog` 任务)新建空表,纯增量,不回填。

### 4.8.1 游戏库排序、无状态记录与公开关注厂商(2026-11-14,spec 2.87.0)

论坛个人主页把「游玩时长」并进游戏库，并让访客看到「关注 → 厂商」。两条 work-records 面(`/v2/work-records`、`/v2/me/work-records`)同步加三项，缺省行为不变:

- **`record=state|playtime|any`**:`state`(缺省)同上，只列有游玩状态的作品;`playtime` 列所有有时长的作品(有没有状态都算);`any` 列有状态、时长或评分任意一项的。后两种下没有状态的条目 `work_state` 为 null,`state=` 多一个 `none` 筛它们,`facets=state` 多一个 `none` 桶(`record=state` 仍是五个桶)。隐私仍只看 `play_records`:它管的本来就是状态与时长。
- **`sort=`**:`updated_desc`(缺省)| `updated_asc` | `playtime_desc|asc`(`playtime.minutes`,即各应用上报的最大值)| `rating_desc|asc`(`rating.overall`)。没有该值的作品两个方向都排最后，同值按 `work_id` 沿排序方向。没有状态的条目按时长与评分中较新的 `updated_at` 参与 `updated` 排序。游标里带 sort 名，只对签发它的 sort 有效，换 sort 是 `400 INVALID_CURSOR`;`updated_desc` 仍发旧的 `时间|id` 游标，旧游标照常可用。单人记录量小(本地副本最多约 300 条状态),每页现算聚合排序。
- **`include_playtime_total=true`**:响应体多 `playtime_total_minutes`,筛选后全部作品(不只本页)的 `playtime.minutes` 之和，与列表显示的数字对得上。
- **`GET /v2/followed-companies?user_id=`**(应用密钥或带 `catalog:read` 的用户令牌，与 `/v2/work-records` 同闸):形状、分页同 `/v2/me/followed-companies`。新开关 `followed_companies: public|private` 在 `/v2/me/privacy`,列 `catalog_user_privacy.followed_companies_public`(NOT NULL DEFAULT false)——**缺省 private,存量账号也是**:此前的契约写明关注列表只对本人可见，用户是在这个承诺下关注的，默认公开等于追溯公开。未公开时除本人的用户令牌外一律 `403 FOLLOWED_COMPANIES_PRIVATE`。`follower_count` 不受影响。
- **迁移**:`go run ./cmd/migrate catalog`(`migrate-catalog` 任务)给 `catalog_user_privacy` 加一列，纯增量。

### 4.8.2 游戏动态推送到 community(2026-11-15)

用户在 catalog 里的游玩与收藏动作进 community 的关注动态流，读法与站点自己的动态相同。catalog 以独立租户 `site=catalog` 写入(一个 `community_site = 'catalog'` 的 OAuth 客户端)，每条都带 `object_ref`、不带 `url`:同一部作品在各站都有页面，由读的站点按 `object_ref` 拼本站链接、补名称;`title` 只是写入时的快照。全部 `notify=false`,`content_limit` 跟作品自己的分级(全年龄为 sfw，其余 nsfw)。

| 动作 | key | verb / object_kind | object_ref | 说明 |
|---|---|---|---|---|
| 设定游玩状态 | `ws:<uid>:<work>:<state>` | `mark` / `work_wish·work_doing·work_done·work_on_hold·work_dropped` | `work:<id>` | 状态变了才写;doing→done 两条都留，再设回旧状态会把旧条目恢复到今天;只改 completion 不算。删除状态撤回这部作品的全部 ws |
| 上报游玩时长 | `pt:<uid>:<work>:<北京日期 yyyymmdd>` | `play` / `work` | `work:<id>` | 每部作品每天一条，总时长(各应用上报的最大值)增加才写;excerpt「当日 +X · 累计 Y」，当日从当天第一次增长前的总量算起。该作品的上报全部删除后撤回它的 pt |
| 新建公开收藏夹 | `fd:<folder>` | `publish` / `folder` | `folder:<id>` | 收藏夹第一次公开时写一次(新建即公开，或私密改公开);之后私密再公开不再补发 |
| 往公开收藏夹加作品 | `fi:<folder>:<work>` | `favorite` / `work` | `work:<id>` | excerpt 为收藏夹名;移出撤回 |
| 关注会社 | `cf:<uid>:<company>` | `follow` / `company` | `company:<id>` | 只在 `followed_companies` 公开时写;取关撤回 |

**隐私。** `play_records` 改 private 撤回该用户全部 ws/pt，私密期间不写;`followed_companies` 改回 private 撤回全部 cf。切回公开不补发历史，只记之后的新动作(公开前已关注的会社不补)。收藏夹改为非公开(仅链接可见或私密)或被删除(本人、版主、注销)撤回它的 fd 与全部 fi;非公开收藏夹不产生事件。community 的全局「隐藏动态」照常在读端生效。作品合并、删除不改已推送的条目:读端按 `object_ref` 解析时会拿到 410/404。

**写入。** 每个写入路径在同一事务里改 `catalog_activity_item`(一 key 一行：应推送的当前内容、`revision`、`pushed_revision`)，不是事件日志:同一 key 连改多次只推最后一次。推送器在 catalog 进程里，每批 100 条、至多每秒 4 批，按 `revision` 从旧到新;community 的回执(包括 `invalid`)都算送达，`invalid` 记日志不重试;HTTP 失败整批不确认，30 秒后重试。已确认的撤回条目 30 天后清理。开关 `KUN_CATALOG_ACTIVITY_PUSH`(缺省 false)只管推送：关着时表照样写，打开后积压按原 `occurred_at` 推出。

**回填。** 状态表只保留最新一次变更，没有历史，所以只能把**当前状态**按它的 `updated_at` 回填一次:`backfill-activity-states -dsn <catalog DSN>`(缺省只计数)，加 `-apply` 才写入台账，之后由推送器按同样的限速推出;跳过私密账号和已有条目的 key,可重复执行。时长不回填。

**上线步骤。** ① 部署(迁移自动执行);② 建一个第一方 OAuth 客户端并 `UPDATE oauth_clients SET community_site = 'catalog' WHERE id = '<client_id>'`;③ 在 Dokploy 设 `KUN_CATALOG_COMMUNITY_CLIENT_ID`/`_SECRET` 与 `KUN_CATALOG_ACTIVITY_PUSH=true` 后重新部署;④ 低峰期执行回填。

- **迁移**:`go run ./cmd/migrate catalog`(`migrate-catalog` 任务)新建空表 `catalog_activity_item` 与部分索引 `idx_catalog_activity_item_pending`，纯增量。

## 4.9 收藏夹目录(排序 · 推荐语 · 收藏 · 广场 · 举报;2026-11-07,spec 2.86.0)

用户要的「galgame 目录」做在收藏夹上，而不是另起一套：公开收藏夹就是目录，下面几项都挂在 `catalog_user_folder` / `catalog_user_folder_item` 上，合并、撤销合并、作品删除、注销账号原本就覆盖这两张表。条目只认 catalog 自己的作品 id，不碰任何来源 id，也不预设媒介。

- **排序**:`folder_item.position`。新作品追加到末尾(当前最大值 + 1024);`PATCH /v2/me/folders/{id}/items/{work_id}` 带 `after_work_id` 或 `before_work_id`(二选一)把它移到新邻居的中点，没有空隙了就把整个收藏夹重新排成 1024 的网格，被挪动的每一行都刷新 `updated_at`。`GET …/items?sort=position` 按 `(position, work_id)` 列出;`sort=updated` 仍是缺省、仍是增量同步通道，游标只对签发它的那种排序有效。
- **推荐语**:`folder_item.note`(去首尾空白后 ≤500 字，空串 = 无)，同一个 PATCH 改。改了才写，写了就刷新条目和收藏夹的 `updated_at`。合并作品时，同一个收藏夹里两条折成一条，保留的那条没有推荐语就接过被折掉那条的。
- **收藏目录**:`PUT|GET|DELETE /v2/me/followed-folders/{folder_id}`、`GET /v2/me/followed-folders`(最新在前，`folder_ids=` 批量读)，形状照 followed-companies:只要用户令牌、不要 scope，每条带收藏夹本身。只能收藏公开收藏夹，不能收藏自己的(422)，每人最多 1000 个。收藏夹后来改私密:收藏关系保留，但从收藏者的列表里消失，重新公开后回来。收藏不推收藏夹的 `updated_at`。`folder.follower_count` 公开，收藏者是谁不公开。
- **广场**:`GET /v2/folders` 不带 `owner_uid`(此前必填)= 目录广场，只列「非默认收藏夹、名称非空、至少 3 部作品」的公开收藏夹——本地快照里 13,432 个公开收藏夹有 11,719 个是默认夹、10,640 个名字为空(都是收藏导入留下的)，不设门槛广场就是一片无名默认夹。`sort`:`followers_desc`(广场缺省)、`updated_desc`、`created_desc`、`id`;`contains_work_id=` 即作品页的「收录此作品的目录」。带 `owner_uid` 的个人通道不变(照旧列出该账号的全部公开收藏夹)，也接受同样的 `sort`。
- **分级**:每个收藏夹视图带 `content_rating` = 所含在库作品里最严的分级(没有作品为 `all_ages`)，按页现算、不落库(作品分级会被编辑改，存一份会漂)。广场上 `nsfw=false` 或不带时不列 r18 收藏夹，与作品列表同一条规则——公开收藏夹里 94% 含 r18 作品，展示 r18 作品的站点照作品列表的做法带 `nsfw=true` 再按 `content_rating` 决定怎么展示。个人通道不看 `nsfw`(它此前没有过滤，加上会让大多数主页的收藏夹消失)。
- **卡片预览与备注回显**:每个收藏夹视图带 `recent_work_ids`(最近加入的至多 4 部在库作品，最新在前)，广场卡片据此显示封面和作品名，站点把一整页的 id 合成一次 works 请求取回，r18 过滤在那里做。`GET /v2/me/folders/{id}/items/{work_id}` 读本人收藏夹里的一条收藏关系(含 `note`)，加入收藏弹窗用它回显已有备注;别人的收藏夹或作品不在其中都是 404。
- **封面**:`PATCH /v2/me/folders/{id} {cover_work_id}` 从收藏夹里的作品中选一部作封面，空串取消;收藏夹视图带 `cover_work_id`(没选为 null，站点用 `recent_work_ids` 拼图)。选择记在条目上(`is_cover`，每个收藏夹至多一条)，所以作品移出收藏夹就自动取消，作品合并时随条目迁移。
- **三档可见性**:`visibility` 增加 `unlisted`(仅链接可见):按 id 能读、能收藏、能举报、能复制，但不出现在广场、夹主主页通道、`contains_work_id`、标签和搜索里。公开和仅链接可见期间文本都送扫描。
- **复制收藏夹**:`POST /v2/me/folders/copies {folder_id, name?}`(要 `folder:write`)把公开、仅链接可见或自己的收藏夹复制成一个新的私密收藏夹，带上全部在库作品、顺序、推荐语、标签和封面选择;简介开头写「源自「原名称」」再接原简介，保不保留由用户自己改。副本的 `copied_from_folder_id` 记着源收藏夹 id,复制时写入、之后不变;源收藏夹删除或改私密后仍保留，所以读源回 404 时站点就不显示链接。同一个源可以再复制;"已经复制过"的提示由站点在本人收藏夹里按这个字段查。受每人 200 个收藏夹的上限约束。
- **标签**:每个收藏夹最多 5 个标签、每个 ≤16 字(去首尾空白、去开头 #、忽略大小写去重)，创建和 PATCH 时传 `tags`，同样先过 trust 词表(`/tags`)。`GET /v2/folders?tag=` 按标签筛广场，`GET /v2/folders/tags` 给出广场里各标签的收藏夹数(nsfw 规则与广场相同)。
- **搜索**:`GET /v2/folders?q=` 在名称、简介和标签里做不区分大小写的子串匹配，排序仍按请求的 `sort`。广场只有一千多个收藏夹，直接用数据库匹配，不进 OpenSearch。
- **收藏的收藏夹更新提醒**:收藏关系记 `seen_at`;`GET /v2/me/followed-folders` 每条带 `new_item_count`(上次看过之后新加的作品数，封顶 100)，`GET /v2/me/followed-folders/updates` 给小红点数，`POST /v2/me/followed-folders/{folder_id}/seen` 在用户打开收藏夹时调用、清掉提醒(账号级，跨站共用)。community 的关注动态流按"关注的人"组织，站点想让"某人发布了收藏夹"进动态流，由站点自己推 activity。
- **我的进度**:`GET /v2/me/folders/progress?folder_ids=`(1–50 个，要 `folder:read`)对每个能读的收藏夹给出在库作品数、其中本人在自己其他收藏夹里也收藏了多少(`collected`)、以及各游玩状态的数量，用于「你已玩其中 12/50」。逐部标记仍用 `GET /v2/me/works?work_ids=`。
- **内容审核**:名称、简介、推荐语每次改动都先过 trust 词表检查，所有调用方都过(没有站点在发给中央之前审收藏夹文本)。`deny` 是 422(`/name`、`/description` 或 `/note`)，什么都不写;检查不可达照常写入。收藏夹公开期间，文本改动后以 `(nextmoe, user_folder)` 送扫描(subject_id = 收藏夹 id)，推荐语以 `(nextmoe, user_folder_note)`(subject_id = `<收藏夹 id>:<作品 id>`);改为公开时扫描文本和全部推荐语;私密收藏夹的文本不送扫描。
- **举报**:`POST /v2/me/folder-reports {folder_id, reason, note?, work_id?}`，只要用户令牌、不要 scope(挂在 `/v2/me` 下，因为 `/v2/folders` 对用户令牌要 `catalog:read`，三站与 App 的令牌都没有)。`reason` 是 trust 的全局原因(abuse / spam / illegal / rating_mislabel / copyright / other);带 `work_id` 举报那条推荐语(没有推荐语 422)。当前文本作为快照、夹主作为作者随举报提交。两个 kind 都没有执法回调，与 `user_rating` 一样由版主在 catalog 处置:`PATCH /v2/moderation/folders/{id}`(清空名称——同时把它移出广场——或改为私密)、`DELETE /v2/moderation/folders/{id}`，以及新增的 `PATCH /v2/moderation/folders/{id}/items/{work_id} {note}`。
- **评论**:在社区服务，`anchor_kind=5`(`catalog_folder`)、`anchor_id` = 收藏夹 id，与作品、人物评论一样跨站共用一串。社区不校验收藏夹;站点只在 `GET /v2/folders/{id}` 答得出来的收藏夹上开评论区，那个答案变成 404(改私密或删除)后不再展示。
- **迁移**:`go run ./cmd/migrate catalog`(`migrate-catalog` 任务)加 `follower_count`、`position`、`note` 三列(NOT NULL 带默认值，不重写表)、索引 `idx_catalog_user_folder_item_order`、`idx_catalog_user_folder_item_recent`、`uq_catalog_user_folder_item_cover`，条目列 `is_cover`、收藏列 `seen_at`，以及空表 `catalog_user_folder_follow`、`catalog_user_folder_tag`，并把仍为 0 的 position 按加入顺序排在各收藏夹已有最大值之后——不推 `updated_at`，所以增量同步不会重拉约 40 万条。`go run ./cmd/migrate trust` 预置两个 subject kind;`go run ./cmd/migrate community` 把 `uq_community_thread_anchor_comments_global` 重建为 `anchor_kind IN (3, 4, 5)`。三者都是增量的，随部署自动执行。

## 5. 鉴权形态

- **S2S face(`/api/v1/catalog/*`)**:`Authorization: Basic <b64(client_id:client_secret)>`,对 `oauth_clients` 注册表校验。任何有效一等 client 可**认证**;但——
- **写路径 per-client site 绑定**:`oauth_clients.catalog_site`(可空 text,size 64,无唯一约束——一站可多 client)。`POST /catalog/works/claim` 要求认证 client 的 `catalog_site` **非空**且 **== 请求体 `site`**,否则 **403**(未绑定或站点不匹配的信息写在 message)。未绑定的 client 根本不能 claim。**只读端点(resolve / redirects / by-anchor / credits / search)不受此限。** `site` 值即租户键(写入 `catalog_work.site`),**无白名单/注册表**——合法性只由「client 绑定值 == 请求 site」把关;新增消费站 = 给其 client 设 `catalog_site`,别无它步。
- **消费站开通(SQL,无管理 UI)**:直接设 `oauth_clients.catalog_site`。
  - galgame wiki(第一消费站):`UPDATE oauth_clients SET catalog_site='galgame_wiki' WHERE image_site_key='galgame_wiki' AND id <> 'galgame-wiki-admin';`
  - **letmoe(第二消费站,同人为主)**:`UPDATE oauth_clients SET catalog_site='letmoe' WHERE <letmoe client 定位>;`(dev = 本地主库执行即可复现;**prod = 用户 ops**,随 letmoe 上线 runbook 同批,核验 `SELECT id,catalog_site FROM oauth_clients WHERE catalog_site='letmoe'` 命中 letmoe 机密 client)。
- **admin face(`/api/v1/admin/catalog/*`)**:Bearer JWT(accept-both verifier)+ **ren 角色(超管专属)**,与 site 绑定列无关;wave 187b 起还要过 **client 闸**——令牌若签发自第三方应用(没有 `catalog_site`、`owner_user_id` 非空的 client,同 `cmd/catalog/binding.go` 的 `isThirdPartyEditClient`)一律 403,先于权限判定(空 `client_id` 的第一方会话令牌放行,见 §4.2 的缺口条)。
- **user face(`/api/v1/user/catalog/*`,wave 176)**:Bearer **用户**访问令牌(同一 accept-both verifier)+ `catalog:edit` scope + **client 绑定**。这里 `oauth_clients.catalog_site` 的用法与 S2S 写面**不同**:S2S 校验「绑定值 == 请求体 site」,user face **根本不收 site**——绑定值**就是**写入的租户。因此新增消费站的动作仍是同一条(给其 client 设 `catalog_site`),但一等登录令牌(无 `client_id`)在本面**永远**拿不到租户,只能走 OAuth 授权码流取得 client 绑定令牌。详见 §4。
- **编辑引擎提案桥面已死**(曾为 09-open-api-phase2 06b 的过渡参考):`/internal/edit/*`(scope `galgame:propose`、计量 face `galgame_internal_propose`)随 galgame 面退役**整体移除**——今天这些路径连 410 都不是,就是 404。编辑引擎的 S2S 面(`/api/v1/catalog/edit/*`)在 wave 181/185 两轮收缩后只剩 list(第三人称统计读)/revisions/diff **三条只读**,写与裁决全在用户面。「第三方实际开放」已于 **wave R3(2026-08-17)裁定并落地**:不复活桥面、不开 /v1 编辑路由,第三方经自助 user_login 申请 `catalog:edit` 用户 scope 后走用户面(见 §4 的第三方准入段)。
- **playtime face(`/v1/playtime/*`)**:Bearer 用户访问令牌 + **client 绑定**,**无 API key**,**不要求** `playtime:read` / `playtime:write`(任何已开通用户登录的应用都可以调),**不要求** `catalog_site`。详见 §4.6。
- **public face(`/v1/catalog/*`)**:开发者平台 API key(`Authorization: Bearer nm_live_…`)+ `catalog:read`,过 `internal/platform/devapi` 的中间件链(凭据解析 → 用量记账 → 限流 → 日配额 → scope)。**唯一例外 `GET /v1/catalog/stats` 无鉴权**:它只发布「目录有多大」的聚合数(LIVE works × medium + 身份族存量,无 `nsfw` 参数、人人同一份 payload),是公开站与开发者门户在任何人持 key 之前就要渲染的那几个数字;不计量、不限流,由 `Cache-Control: s-maxage=3600` 兜住。**该路由裸挂在 app 上且必须排在 `/v1/catalog` 分组之前**——Fiber 按注册序匹配、分组的 handler 即前缀 `Use`,挪到分组之后路由仍然通,只是悄悄退回 key 闸后面(钉子:`cmd/catalog/public_stats_route_test.go`,带反序对照)。
- **public v2 face(`/v2/catalog/*`,2026-09-06 起双凭证)**:`Authorization: Bearer` 收**应用密钥 `nmk_live_…`**(带 `catalog:read`)**或**带 `catalog:read` 的**用户访问令牌**,二选一,一条请求只带一个(refs/api-v2 D1)。闸按那一个值的前缀分道:`nmk_` 走密钥链,其余走用户令牌链;失败不互相兜底。用户令牌按 `u<uid>` 计量(该用户跨所有已授权应用共池,默认 100/分钟 + 10000/UTC 日),密钥仍按 tier 计量。**2026-10-11 起(spec 2.39.0)也可以完全不带**:没有 `Authorization` 头即匿名,拿到的 body 与带凭证时逐字节相同(`TestLiveAnonymousCatalogReadsMatchTheKeyedBody`),按 IPv4 地址或 IPv6 /64 计 `apiv2.anon_*`(默认 30/分钟 + 1000/UTC 日,刻意低于任何凭证档)。**只有完全不带才算匿名**:带了却无效、过期、吊销的凭证仍是 401,不降级——否则一把失效的密钥会让服务无声地掉进匿名额度。闸与 OpenAPI 的 `security`(多一个空要求 `{}`)读同一个 `v2Security`。`/v2/folders`(他人公开收藏夹)不在匿名范围内。**四条例外仍只收密钥**(也不收匿名):`GET /v2/catalog/claim-events`(额外要运营授予的 `claim_events:read`)、`GET /v2/folders/holders`(额外要运营授予的 `folder_holders:read`,2026-09-09 起)、`GET /v2/browsing-history/changes`(额外要运营授予的 `history_changes:read`,2026-11-26 起)与整个 `/v2/store`。claim-events 与后两条的拒绝码**故意不同**:claim-events 对用户令牌回 401 `INVALID_CREDENTIAL`,holders 与 browsing-history/changes 回 403 `SCOPE_REQUIRED`——那把令牌本身是合法的,401 会把客户端推进一轮又一轮刷新一把没过期的令牌。原生桌面应用的完整接入见 [developer-platform/10 §18](../developer-platform/10-native-app-integration.md)。
- **v2 用户面(`/v2/me/*`、`/v2/moderation/*`)**:Bearer 用户访问令牌。这两族**默认按人判权**,不按「应用被同意了什么」判权;两组例外各有自己的 scope,因为它们动的都不是这个人独占的东西:
  - **编辑面**——`/v2/me/proposals`、`/v2/me/claims`、`/v2/me/cover-votes`、`/v2/me/edit-images`、`/v2/moderation/{proposals,claims,snapshots,reverts}`——要 **`catalog:edit`**,缺则 `403 SCOPE_REQUIRED`。名单落在 `apiv2/handler/identity.go` 的 `editingPlanePrefixes`,**OpenAPI 里那句 scope 说明由同一张表生成**,所以闸与文档不会各说各话;`TestEveryMeAndModerationPathDeclaresItsScope` 会在新路径未归类时红。
  - **收藏夹**——`/v2/me/folders`、`/v2/me/works`——要 `folder:read` / `folder:write`(写 scope 同时给读)。`GET /v2/me/folders/holdings`(批量成员关系)在前者之下;`GET /v2/me/works`(2.25.0 起,一次答多部作品的收藏夹、时长与游玩状态;2.27.0 起不带 `work_ids` 时按作品 id 分页走完持有人记过的全部作品)答案里带收藏夹,所以吃同一条闸。两个前缀落在 `identity.go` 的 `folderScopedPrefixes`,闸与归类测试读同一张表。`/v2/me/followed-folders`(收藏别人的公开或仅链接可见的收藏夹)和 `/v2/me/folder-reports`(举报)不在其中:它们不读写本人的收藏夹，与 followed-companies 一样只要用户令牌。
  - **浏览记录**——`/v2/me/history`(2.81.0 起)——默认按应用隔离:每个应用只读写自己记下的(`scope=app`),**不要 scope**。只有 `GET …?scope=all`(按作品合并所有应用的记录)要 **`history:read`**,且账号要在 `PATCH /v2/me/privacy` 把 `browsing_history_sharing` 设为 `shared`,否则分别是 `403 SCOPE_REQUIRED` / `403 BROWSING_HISTORY_NOT_SHARED`;删除带 `scope=all` 两者都不要。前缀落在 `identity.go` 的 `historyScopedPrefixes`。`browsing_history=off` 在同一事务里删掉该账号所有应用的行,之后 `PUT /v2/me/history/works/{work_id}` 照常 204 但不落库(写入与关闭按用户取 advisory 锁,关闭期间不会漏进一行)。第三方应用(没有 `catalog_site`、`owner_user_id` 非空的 client,同 `cmd/catalog/binding.go` 的 `isThirdPartyEditClient`)只能把这两个开关往更私密的方向拨,反向是 422 `NOT_PERMITTED`。存储 `catalog_user_work_view`,每 (用户, 应用, 作品) 一行,保留 90 天、每应用最新 500 条(写入时裁剪 + catalog 进程内每小时清过期);作品合并**不搬**这张表(见 `mergeRefExclusions`:搬动会在 `catalog_merge_movement` 留副本,用户清空后仍在服务器上)。**2.93.0 起**,站点自己的对象(论坛话题、moyu 资源)的浏览记录由站点存在自己的库里,catalog 只管两条全站都得守的规则:关闭就哪里都不留,跨应用清空就每个站都清。`catalog_user_history_control` 每账号一行(`cleared_at`、`changed_at`):开关 off↔on 推进 `changed_at`,关闭和 `DELETE /v2/me/history?scope=all` 同时推进 `cleared_at`;站点经 **`GET /v2/browsing-history/changes`**(只收应用密钥,`catalog:read` + 运营授予的 **`history_changes:read`**,用户令牌 403)拉取后删掉 `cleared_at` 及以前的条目、off 期间不记;`/v2/me/privacy` 同时多出 `browsing_history_cleared_at`,站点渲染历史页时用它立刻隐藏旧条目。接入写法见开发者门户 user-data 指南 `#site-history`。
  - **云存档**——`/v2/me/saves`(2.95.0 起)——不要 scope,但只收第一方站点应用(`requireFirstPartyUser`:client 绑定了 `catalog_site` 且不是第三方),因为它私密且占存储。版本表 `catalog_user_save` 在 kun_catalog,字节在 artifact 服务(独立 client 与 site_key,`public=false`)。规则与上限见 [v2-implementation-notes](./v2-implementation-notes.md) 的 2.95.0 一节。
  - **能力面**——`GET /v2/me/edit-capabilities/{object}`——回答「**我**能对这个族做什么」:逐字段的 `can_propose` / `can_review` / `would_automerge` / `locked`,由编辑引擎实算。它**不能**并进 `/v2/catalog/schemas/{object}`:那个面免凭证,而 **B34** 禁止同一个 URL 按凭证返回不同字段集(依据 A10),所以是两个 URL,按 `fields[].key` 关联,能力面不重复 schema 已经发过的形状元数据。站点开放 owner 通道时要带 `entity_id=`,否则 `would_automerge` 回答的是类型级问题。此前 v2 没有这个面,`SchemaProjection` 是死代码,下游只能把 `can_review` 写死成 true,于是给每个登录用户都画了审核按钮而服务端一律 403。
  - **编辑包**——`GET /v2/me/edit-bundle/{object}/{id}`——一次读回编辑一个条目所需的全部:schema、snapshot、能力、edit-context、配额,每个成员都与各自单独的面逐字节同形(同一套 `Catalog` 方法);schema 与 snapshot 失败则整体失败(404 同 snapshot),其余三项失败时省略该成员。配套 **`GET /v2/catalog/names?keys=family:id,…`**:跨族一次解析显示名(≤500 个键,按各族 `ids=` 批量通道取名,可见性与 nsfw 门完全一致,另给 `name_zh`)。二者都是为每人 100/min 的 v2 桶给的批量面——编辑台一页原本 ~20 次调用。
  - `/v2/moderation/folders`、`/v2/moderation/users/{uid}/folders` **不要** `catalog:edit`:它们属收藏夹域,按权限判;拿目录编辑的同意去开收藏夹审核的门是错配。判的是专用权限 `catalog.folder.moderate`(moderator / admin / ren 角色默认具备,权限控制台可授予别的角色),**不是**「有任一审核权限」:生产上权限控制台给 creator 授了全部目录审核权限,2.46.2 之前这 80 人能改名、清空、删除任何人的收藏夹,还能清空一个账号的全部收藏夹。与 `catalog.rating.moderate` 是两把键,互不包含。
  - **历史与迁移**:v1 的 `UserGate` 在整个 `/api/v1/user/catalog` 前缀上要这条 scope,wave R3 删 v1 时没搬到 v2,`/v2/me/proposals` 因此接受只带 `openid profile` 的令牌并把编辑合入,直到 2026-09-08 补回。**补闸之前必须先补存量会话**——grant 在 `/authorize` 当场定死,refresh 永远加不宽 scope:当时 109,320 条存活会话里 61,502 条(69%)没有 `catalog:edit`,直接上闸就是全站编辑 403 且 90 天不自愈。补法是对**首方 auto_consent 且已 `catalog_site` 绑定、`allowed_scopes` 已含该 scope**的 client 的会话 `UPDATE sessions.scope`,第三方会话一律不动。
- `GET /openapi.json`(S2S spec)、`GET /healthz` 无鉴权。

## 6. 生成 spec

> wave R3(2026-08-27)只剩两个目标:S2S 的 `-catalog` 与公开 v1 的 `-catalog-public` 两个 flag 已随面删除,`docs/catalog/openapi.yaml` 与 `public-openapi.yaml` 两份 spec 亦然。

- admin:`go run ./cmd/gen-openapi -catalog-admin -o docs/catalog/admin-openapi.yaml`。
- v2(Huma 真路由,88 op):`go run ./cmd/gen-openapi -catalog-v2 -o docs/catalog/v2-openapi.yaml`——CI 的 freeze 门(test.yml)冻着它,另有 oasdiff 破坏门(spec-breaking.yml)与 developer 门户 docs-model 门(docs-model.yml)两个下游。
- 契约以生成的 spec 为准(Huma code-first,DTO 即契约);本 markdown 是语义说明。

## 7. 运维注记

- **schema 迁移**:`cmd/migrate catalog` 是 `kun_catalog` 的**唯一** schema 入口,幂等(AutoMigrate + `IF NOT EXISTS` 原始 SQL + 存在性守卫 seed)。生产随部署自动跑(compose `migrate-catalog` gate,catalog 服务 `depends_on: service_completed_successfully`);catalog 服务自身**不跑迁移**,只连接 + 就绪检查。
- ⚠️ **导入类 cmd 不随部署自动跑**:`reconcile-galgame-works` / `import-*` / `reindex-catalog` 等是手动运维工具(经 `tools` 镜像 + env-file),**部署不会触发**。跑完批量导入后需**手动** `reindex-catalog` 重建搜索索引(批量脚本不走写穿钩子)。
- **主库变更提醒**:`oauth_clients.catalog_site` 列落在**主库 `kun_galgame_infra`**(经 `cmd/migrate` AutoMigrate)——见工程侧变更时的迁移铁则。
- **服务拓扑**:catalog 内网端口 9281,产品后端经 `http://catalog:9281` 走 dokploy-network(无公开域名);web(oauth admin 前端)SSR 经 `NUXT_CATALOG_API_BASE_SSR=http://catalog:9281/api/v1`。

## 8. 展示轴镜像:`/v2/catalog/changes` 是镜像信道

产品站会把 catalog 的编辑展示判定(§1 的 `content_limit`)缓存成自己的一列,好在 SQL 里过滤列表页。此前**没有任何 feed 被声明**承载这个字段——论坛的代码里留着原话:「There is no feed for that field — the claim-event feed carries claim state only — so a full sweep is the only way an editor's flip reaches the local lists.」于是论坛与 moyu 各自退回夜间全量扫(约 300 次请求扫 ~7.8k 行),编辑翻一个标志最坏要等一整夜才到本地列表。**信道其实一直在**:`GET /v2/catalog/changes` 按 `(updated_at, id)` 升序翻 `catalog_work`。本节把它声明成契约。

**不变量**:凡改动作品的 **claim 状态**、**编辑展示轴**(`display_nsfw` / `content_rating` / `cover_art_all_explicit`)、**原语言 `olang`** 或**作品存在性**的写路径,都会 bump `catalog_work.updated_at`,因而必在本 feed 现身。当前这些写路径是:编辑面 `applyWorkColumn`、claim 生命周期八动作、周跑 `releasemeta` 评级泳道、合并的认领转移、字段存留与来源退役、导入(只 INSERT,新行自带新时间戳),以及子资源写路径统一走的 `repository.TouchWorks`。**其余字段(封面/标签/标题/简介/评分)尽力而为**——它们多数也会 touch 作品,但只有上面四项是承诺。

`olang` 自 2.38.1(2026-10-01)起列入承诺:论坛按原语言决定一部作品的资源归哪个站、默认列表显不显示,于是把 `olang` 也镜像成本地一列。现存行上 `olang` 只有两个写入者——编辑面字段 `catalog.work.olang` 与合并的字段存留——二者都 bump `updated_at`;导入只在铸造时写它,之后**不随源站回刷**。`olang` 在 `/v2/catalog/works?ids=` 的每一行上都带,水合照 `content_limit` 的回路走即可。

**判定**:直接读作品顶层的 `content_limit`——2.26.0 起**每部作品都带**,认领与否;已认领作品的 `claim.content_limit` 是同一个值。服务端语义源 `model.WorkShelf.NSFW`:

```
nsfw  若 cover_art_all_explicit(有可选封面且全部被判 explicit),不论认领与分级
      否则若已认领:display_nsfw
      否则若 title_nsfw 已判定:title_nsfw
      否则:content_rating == r18
```

**2026-10 起多一个输入:标题判定**。`cmd/text-safety` 用 LLM 判每部作品**页面上显示的全部名字**(`display_name` + official/alias 标题;search hint 不显示、不判。发行版标题**逐条单独判**,不参与作品的分级:SFW 页上判定不是「safe 且置信度 ≥ 0.8」或尚未判定的发行版,`releases[].title` 留空),`safe` 且置信度 ≥ 0.8 记 `title_nsfw = false`,其余(`suggestive`/`explicit`/把握不足)记 `true`;从未判过的作品是 `NULL`,沿用年龄轴回落,所以这一条**只会在判过之后**移动作品。已认领作品读的仍是 `display_nsfw`:同一个任务把判定写进**没有人工来源**的 `display_nsfw`(provenance 记 `derived`),编辑面人工写过的值(`user`/`curated`)一律不动。两种写入都 bump `updated_at`,照常在本 feed 现身。

**简介随展示轴分两面**。`content_limit = sfw` 的作品,`intros[]`(详情、`include=intros`、`/works/{id}/intros` 三处同一选举)**只出判定放行过的文本**:原文判 `safe` 就出原文,否则出删句版或改写版(改写版 `machine: true`),都不行就整条不出;**未判定的文本一律不出**,该语言回落到下一个来源。只有 `nsfw=true` **且**作品本身在 `nsfw` 架上才出原文——与封面选举同一条规则。下游渲染 SFW 页时**不需要改任何代码**:拿到的 `intros[]` 已经是能上公开页的版本。

**角色简介同理**(角色详情与 `/v2/catalog/characters?include=intros`):角色只要出现在**任何一部** `content_limit = sfw` 的作品里,它的页面就是 SFW 页,`intros[]` 只出判定放行过的文本(规则同上,判定存 `catalog_character_intro_safety`);只有 `nsfw=true` **且**它出现的全部作品都在 `nsfw` 架上时才出原文。

**下游不要重算**。2.26.0 之前这里写的配方只有后两条,论坛照抄了它:未认领作品按分级判 sfw,于是 18 部封面全 explicit、分级却不是 r18 的未认领作品(2026-09-24)被展示给没选成人内容的读者。第一条是 09-14 加进 `NSFW` 的,配方没有跟着改。`cover_art_all_explicit` 由触发器维护,翻转时 bump `updated_at`,所以同样在本 feed 现身。

**镜像回路**:

1. **冷启动**:从空游标翻本 feed。它按「最旧更新优先」枚举**整个人口**,所以第一次翻完就是一次全量清点——不需要另一个「列全部 id」的面。每页拿到的 id 以 **≤100 一批**打 `/v2/catalog/works?ids=`,**两道闸全开**(`nsfw=true`,且**不传** `content_limit`),否则被闸掉的作品会在本地留成空洞。
2. **稳态**:存下 `next_cursor`,按自己的节奏轮询;游标是不透明串,原样回传。注意 feed 有 5 秒的在途事务水位,刚写的行会晚一拍出现——这不是丢失。
3. **`gone: true`**:该 id 已离开公开人口(被合并,或不再被服务),删掉本地行。
4. **被合并的 id** 同时出现在 `/v2/catalog/redirects`,那里给出接替它的规范 id——有 redirect 就**重指**而不是删除。redirect 每次变化(新建、被并入的幸存者又被合并而改指、合并被撤销)都会刷新 `merged_at`,从而重新出现在 feed 尾部,按 `(entity_type, old_id)` upsert 即可;`revoked: true` 表示合并已撤销、`old_id` 以原 id 恢复上线(此时 `current_id = old_id`),删掉本地的重定向。
5. **拆分**(2026-10-21 起):审核通过的拆分会把一部作品的若干发行移到一部新作品。新作品以新 id 出现在本 feed;`GET /v2/catalog/splits` 按变化时间升序列出每次拆分(`original_id`、`new_work_id`、`release_ids`、`state`)。发行 id 不变,只是改挂到新作品——按发行或版本挂了本站资源的镜像,应把这些资源跟到 `new_work_id`(是否搬、搬哪些由站点自己决定)。拆分被撤销时同一条以 `state: undone` 重新出现在 feed 尾部:发行回到 `original_id`,`new_work_id` 经 `/v2/catalog/redirects` 重定向到 `original_id`。

**结构性操作对照表**(2026-10-21 起;用户裁定「合并等操作的所有副作用必须被彻底处理，尽力保留」)。每种操作 catalog 侧的副作用都有逆操作完整还原;下游要做的,是对**自己的数据**做同样的事——尤其是**记下合并/拆分时自己搬了哪些行**,撤销时按记录搬回,合并之后在幸存者上新产生的行留在幸存者:

| 操作 | 下游会看到 | catalog 侧同时发生 | 下游应做 |
|---|---|---|---|
| 合并 A→B | redirects 新增 `A→B`(此前指向 A 的 redirect 一并改指 B,各自刷新 `merged_at`);changes 里 A `gone`、B 变化;`/v2/catalog/works/A` 回 404 `ENTITY_MERGED` + `current_id=B`;`/v2/ratings/changes` 以原 id、`work_id=B` 重发 A 的评分,同一用户两边都有评分时较旧的一条以 `gone` 出现 | 收藏夹条目、游玩状态、时长移到 B(`updated_at` 刷新);A 上未决的编辑提案关闭;每夜 23:30(北京时间)的评论回收把 A 页面上的评论串移到 B(或并入 B 已有的串),并逐条记录 | 把本站挂在 A 上的数据改挂 B,并按 `(old_id, merged_at)` **记下搬了哪些行**;A 作为 B 的别名保留 |
| 撤销合并 | redirects 里 A 那条以 `revoked: true`、`current_id=A` 重现(合并时被改指的 redirect 指回 A,同样刷新 `merged_at`);changes 里 A、B 都变化;`works/A` 回 200;`/v2/ratings/changes` 以原 id 重发所有搬过的评分(`work_id` 回到 A),合并时因重复被删的评分以原 id 复活 | 用户数据(含合并时因同一用户两边都有而被折叠、被覆盖的行)按记录还原到合并前——只在被折叠进去的那一行仍然存在时才拆回;合并后用户自己删掉或改过的、所在收藏夹已删除的、账号已注销的,都保持现状;被合并关闭的提案重新打开;下一次评论回收把评论串放回 A(A 页上已经有人开了新串时保留在 B,并在报告里列出) | 按合并时的记录把行搬回 A;合并后在 B 上新产生的行留在 B;删掉本地 redirect |
| 拆分 O→N | `/v2/catalog/splits` 出现 `{original_id: O, new_work_id: N, release_ids, state: executed}`;changes 里 O、N 都变化(N 是新 id) | `release_ids` 改挂到 N(发行 id 不变);用户数据、评论都留在 O | 按发行挂的本站数据可改挂到 N(记下搬了哪些);按作品挂的不动 |
| 撤销拆分 | 同一条拆分以 `state: undone` 重现;redirects 新增 `N→O`(按合并处理) | 发行回到 O;N 在存续期间收到的用户数据并入 O(折叠规则同合并) | 按拆分时的记录搬回;N 上新产生的数据按合并处理并入 O |
| 删除 W | `works/W` 回 410 `ENTITY_DELETED`(带 `deleted_reason`、`deleted_at`);changes 里 W `gone`;`/v2/ratings/changes` 把 W 的每条评分以 `gone: true` 重发 | 外部锚全部保留(导入不会重铸);用户数据保留但各读面隐藏;W 上未决的编辑提案关闭;评论串原样保留 | 隐藏 W 与本站挂在它上面的数据,**不要清除** |
| 恢复 W | `works/W` 回 200;changes 里 W 变化;`/v2/ratings/changes` 把 W 的每条评分作为在用记录重发 | 用户数据重新可见,收藏夹条目、游玩状态、时长刷新 `updated_at`(增量镜像会重新收到);被删除关闭的提案重新打开 | 取消隐藏 |

按 id 直接读的面立即反映上述变化;站内搜索由每夜重建索引追上(新出现的作品——拆分出的 N、撤销合并复活的 A、恢复的 W——最迟在下一次重建后可搜到)。

**本地谓词写法**:缓存列用可空列,`NULL` 表示「尚未同步」并且**放行**,例如 `WHERE content_limit IS NULL OR content_limit = 'sfw'`。冷启动期间未水合的行因此照常可见而不是整站空白;真正的权威始终是水合时 catalog 自己的闸,本地列只是列表页的快筛。

## 9. 作品合并的存留语义:幸存者优先(2026-10-12)

合并(`ExecuteMerge`,经 admin `POST /proposals/{id}/execute`、`cmd/work-dedup`、`cmd/catalog-dedup-batch`、`cmd/merge-work-dups` 等全部调用方)与每夜 21:40Z 的残留回收(`SweepStragglers`,对合并后才写到旧 id 上的行重放同一套规则)共用一套语句。**不变量**:合并后,幸存者的对外身份——`display_name`、每个语言的当选标题(`localized`)、每个语言的当选简介、当选的竖版封面 / 横幅 / 列表封面、每个来源的 exact 锚——与合并前**完全相同**;只有幸存者在某一格**本来空着**时,输方的值才可以补进来。此前合并把输方的行原样并入,读面再按偶然的排序选举,幸存者的展示被悄悄换掉:生产上 2,720 部 olang=ja 的作品 `localized.ja ≠ display_name`,其中 2,718 部是合并幸存者(211826 并入 3993 后 ja 显示的是「魔女っ娘ア・ラ・モード2」而不是 3993 自己的「…II」);输方的 DLsite ja 简介进来后,zh 机翻与 intromt 改去翻译输方原文;同源 exact 冲突时**两边**都被降为 probable(厂牌合并 47793→5147 把 5147 自己的 DLsite `VG03026` 也降了)。

- **标题**:幸存者在语言 L 已有可当选标题(official / alias / abbreviation,未被压制;它的 `display_name` 占住它的 `olang`)时,输方在 L 的 source 标题改为**无语言别名**(`lang=''`,official→alias,与幸存者已有的同字标题去重),机翻标题丢弃;幸存者在 L 没有标题时,输方在 L 的行原样搬入;search hint 原样搬入。9453 这类「zh-Hans 名是一条带语言的 alias」的作品因此不会被输方的 zh official 顶掉。
- **简介**(作品、厂牌、人物、角色同规):幸存者在 L 有 source 简介 → 输方在 L 的全部简介丢弃;幸存者在 L 只有机翻 → 输方的 source 简介搬入(机翻升级为原文,同源的那条幸存者机翻让位),输方机翻丢弃;幸存者在 L 没有 → 全部搬入。
- **外部锚**(五个实体族同规):幸存者的锚**从不改动**。输方某来源的 exact 与幸存者同来源的另一个 exact 冲突时,只降输方:分版本来源(Bangumi、EGS)降为 related,其他非 curated 来源降为 probable(进人审桶);curated 锚恒保持 exact。幸存者没有的来源,输方的 exact 原样保留(补锚);输方自带多个分版本来源 exact 时留最短的一个,其余 related。残留回收沿用既有规则:晚到的第二个 exact 一律 related。
- **封面 / 截图**:输方的封面搬入后标 `catalog_work_cover.merged_in = true`、清掉 `portrait_pinned`、`sort_order` 接在幸存者最大值之后;截图同样标 `merged_in` 并接续编号。**每一处封面选举**(详情 `cover_slots`、列表 `cover`、`include=covers` 的各列表泳道、`repincovers` 的候选)都把 `merged_in` 行排在作品自己的**全部**行(含打码替身)之后:作品自己的行选不出竖版时才用它;横幅的梯子是「自己的横版封面 → 自己的截图 → 合并来的横版封面 → 合并来的截图」。因此 `origin=screenshot` 的横幅仍然意味着「作品**自己**没有横版封面」。
- **别名**(厂牌 / 角色 / 署名名义):与标题同规——幸存者在 L 已有可当选别名时,输方在 L 的别名改为无语言别名(`is_primary_for_locale=false`),机翻别名丢弃;完全同名同语言的行仍按既有键冲突规则处理(角色的 curated 行照旧顶替上游行)。
- **归档**:合并**丢弃而非搬移**的每一行(上面各规则丢弃的行、唯一键冲突的重复行、absorb 丢弃的导入行)都在同一事务里先写进 `catalog_merge_archive(proposal_id, table_name, row jsonb)`。用户数据(收藏夹、游玩状态、评分、时长)仍按原规则以「较新的意图」去重,不入归档;缓存表(角色简介面板裁决)直接丢。
- **撤销合并**(`MergeService.Unmerge` / `cmd/unmerge-work`):除了从快照重建实体行与标题,还把该提案归档的行恢复到重建出的新 id 上(凡指向旧 id 的合并引用列改写为新 id);唯一键或外键已不容纳的行跳过并逐条报告,幸存者一侧被替换的行(例如被升级掉的机翻简介)只记录不恢复。旧 id 的 redirect 指向新 id,`reason` 改为 `unmerge of proposal N`。**合并时搬走的行仍留在幸存者上**,与此前相同。

**absorb 模式(一部作品的某个版本并入它的本体)**。作品的边界跟随 VNDB 的 VN:Bangumi / EGS 的版本条目只以 **related** 锚挂在本体上,既不成为作品,也不成为 exact 锚。提案在既有的 `field_resolution` 里写 `{"mode":"absorb"}`(`MergeService.ProposeAbsorb`,或 `cmd/work-dedup -mode pairs -absorb`;`-mode approve` / `-mode execute` 与 admin 面不变,`field_resolution` 原样随提案列出)。执行时:

- 输方全部作品级外部锚以 **related**(`matched_by='merge:absorb'`)挂到本体,原行归档;发行版本连同其发行级锚整体搬入。
- 输方全部标题改为无语言别名(去重),机翻标题丢弃。
- 输方的**导入行**全部归档后丢弃,不搬:简介、封面、截图、标签、来源评分、热度、来源时长、平台、引擎、署名、厂牌归属、作品关系(来源为人工车道 user/curated 以外的,含无来源行)、系列成员、花名册。人工车道写的行(curated 简介、标签等)按普通合并规则搬入。对导入封面的封面投票先改指本体上同图的那一行,改不了的随封面归档。
- 用户与社区数据照普通合并搬:收藏夹、用户评分、游玩状态、用户时长、封面投票、认领、编辑压制行、站点使用记录。
- redirect 的 `reason` 以 `absorb: ` 开头,残留回收据此对日后写到被吸收 id 上的行同样执行 absorb 规则。
- **护栏**:输方持有 VNDB exact 锚时拒绝 absorb(那是同一 VN 的重复条目,不是版本),提案与执行两处都会返回错误;admin 面为 409。

迁移:`go run ./cmd/migrate catalog`(部署时的 `migrate-catalog` 任务)对 `kun_catalog` 新增 `catalog_work_cover.merged_in`、`catalog_work_screenshot.merged_in`(`boolean NOT NULL DEFAULT false`)与表 `catalog_merge_archive`(含 `idx_catalog_merge_archive_proposal`)。纯加法;本次之前的合并搬进来的封面无从识别,保持 `false`。

**幸存者的认领不能是隐藏的(2026-10-13)**。目标作品的认领是 hidden、来源不是(无认领、live、draft、pending、declined 都算)时,提案(`ProposeMerge` / `ProposeAbsorb`)、批准、执行三处都拒绝(`ErrHiddenSurvivor`,admin 面 409):合并结果会从所有读面消失,站点也没法把自己的数据折进打不开的页面。10-12 有七次论坛折叠因此每 30 分钟重试一次,八个来源里只有两个有认领,幸存者都是 07-31 `w1-resite backfill` 才隐藏的。两边都是 hidden 时照常合并。判重普查把「一边 hidden 认领」的作品对放进人审桶 `hidden-claim`,LLM 队列记 `kept_apart_hidden_claim` 并搁置:隐藏可能是封禁,也可能是过时的回填,只能由人判断——先解除隐藏,或者把隐藏的一方并入另一方。

**幸存者的认领不能弱于来源的(2026-11-06)**。认领按 `model.ClaimWeight` 排序:live 3 > pending 2 > draft 1 > declined / 无认领 0(hidden 另由上一条处理)。两边都有认领、来源的认领更强时,提案、批准、执行三处都拒绝(`ErrWeakerSurvivorClaim`,与 `ErrHiddenSurvivor` 同属 `ErrSurvivorClaim`,admin 面 409;合并预览的 blocker 为 `weaker_survivor_claim`):合并保留目标的认领、丢弃来源的,已发布页并进草稿会让合并后的作品归一个未发布的页面所有。目标无认领时来源的认领照旧整体搬过去,并且连同 `claim_state` 与(目标没有时)`owner_user_id` 一起搬——此前只搬 `site` / `product_work_id`,草稿认领一搬就成了 live;撤销合并时这两列随认领一并还原。`cmd/work-dedup -mode approve` / `-mode execute` 遇到上述两种提案不报错,保留原状态并计入 `survivor_claim_held`。

**两边都有认领不再阻止合并(2026-11-06)**。此前判重普查把两边都有认领的作品对放进人审桶 `both-kungal`,LLM 队列记 `kept_apart_both_claimed` 永久搁置;论坛 54607 只是一个未发布的草稿,就把它已发布的孪生作品 224163(黄莓C)挡在了所有合并之外。现在两种认领与无认领的作品走同一套判定,存活方取认领更强的一方(其次 exact 锚更多、id 更小);站点经 `/v2/catalog/redirects` 折叠被并入方,论坛的折叠在两边都有页面时合并计数、`published` 取或。

## 9.1 作品身份:判重普查与铸造筛查(2026-11-06,spec 2.85.0)

- **身份键**(`service.WorkIdentityKeysSQL`):作品自身与其 live 发行上的 exact / probable 引用,统一投影到作品上、小写比较。来源分两类:**注册表**(VNDB、Bangumi、ErogameScape、AniList、MAL、curated)的 id 就是作品本身,两部作品共有即同一作品;**商品**(DLsite、Steam、DMM、Getchu、HowLongToBeat)的 id 是 SKU,FD、追加盘、合集包与本体合售时合法共有。VNDB 的 release id 不入投影:一个 VNDB 发行列多个 VN 时会复制到每个作品的发行上。
- **否决**(`model.WorkIdentityVetoSourceIDs`):只有把版本并为一条记录的注册表——VNDB、AniList、MAL——的 exact id 不同才证明是两部作品。ErogameScape / Bangumi 按版本拆条目,商店 id 一款游戏有多个 SKU,都不否决;但它们的分歧会挡住「只凭标题」的自动合并,交给 LLM 判。
- **自动合并的条件**:共有注册表 id;或共有商品 id 且共有正式标题(无论多短);或标题证据充分(≥2 个共享规范名、同标签、发行日相近)且无任何来源分歧、无年份冲突。只共有商品 id、只共有短标题、只共有别名的作品对一律交 LLM 判。
- **铸造筛查**(`service.ScreenMintedWorks`):每条导入车道(vndb-works、bgm-type4-gated、eg-dlsite、dlsite-games、eg-works、getchu)铸造后,新作品若与同 medium 的 live 作品共有正式标题(≥2 runes)或身份键,即转为隔离并记 pending match candidate(每部至多 3 条);VNDB 否决与 `catalog_match_rejection` 记录的「此来源记录不是那部作品」不算命中。bgm-type4-gated 另把 infobox 声明的 Steam appid 带进筛查——那条引用要等商店车道日后才写。

## 10. 攻略(walkthrough;2026-10-24,spec 2.64.0)

攻略是挂在作品上的**选项图**,不是正文。来源是一次性抓取的两个攻略站(誠也の部屋 `seiya`、愚者の館 `sagaoz_foolmaker`),只保留结构——入口、存档点、游戏内选项原文、结局及其所属角色;站长写的说明、心得、后记一律不入库、不对外发,`source_url` / `source_author` 用于署名与回链。

- **读面**:`GET /v2/catalog/walkthroughs`(`work_id=` / `character_id=` 过滤,`ids=` 批量,按 id keyset 分页,条目不含 `chart`);`GET /v2/catalog/walkthroughs/{id}`(含 `chart`)。可见性与 `GET /v2/catalog/works/{work_id}` 完全一致:r18 作品的攻略需要 `nsfw=true`。
- **两条轴(spec 2.66.0)**:`nsfw=` 只管年龄轴 `content_rating`;展示轴是所属作品的 `content_limit`,列表用 `content_limit=sfw|nsfw` 过滤(语义同 `/v2/catalog/works`,在 SQL 里过滤,keyset 分页不会被筛空),列表项与详情都带 `work_content_limit`。两者互相独立,约九成 galgame 是 r18 而多数 `content_limit=sfw`,所以对不看成人内容的读者应传 `nsfw=true&content_limit=sfw`,而不是 `nsfw=false`;详情页按 `work_content_limit` 自行加闸门。
- **图的读法**:`segments[]` 是边,从 `from_node`(入口 / 存档 / AFTER 所接的结局)经 `steps[]` 走到 `to_node`(结局 / `collect` 收集终止 / `open`);段内的 `save` 步骤表示在此处建立该存档,画图时按存档步骤把一段切成多条边。`sections[]` 是原页面的分节标题(通常一条路线一节),`character_keys` 指向 `characters[]`。同名结局按出现次数各算一个。
- **文本与翻译**:文本字段是原文(导入的攻略 `lang` = `ja`),旁边的 `localized` 是 zh-Hans 机翻(`is_machine: true`)。人名只按作品花名册里**来源数据**(`provenance = 0`)的 zh-Hans 别名翻译;没有可靠译名的人名保持原文,译文改动了这类人名的整条译文作废,只显示原文。玩家多数玩日文原版,消费端应以原文为主、译文为辅。
- **角色**:`characters[].character_id` 是 catalog 角色 id——在该作品花名册内按姓名/别名匹配到的既有角色,或导入时新建的只有名字的角色(会出现在该作品的 `characters` 子资源里,`roster_role` 为 `unknown`)。
- **导入**:`go run ./cmd/import-walkthroughs --stage extract|regate|match|translate|apply`(详见实现笔记)。手动运行,不随部署执行;`apply` 默认 dry-run。攻略只挂 galgame 作品:`match` 只在 galgame 中找作品,`apply` 不写落在别的媒介上的匹配。商店编号与唯一的精确 galgame 标题不一致时以标题为准(页面上的编号常属于同系列的另一个商品)。`--stage repair --plan <tsv>` 按审过的清单把挂错的攻略(挂在别的媒介上,或挂在同系列的另一部 galgame 上)改挂到正确的 galgame(或隐藏),在新作品的角色表上重配角色,并把 `work_id` 记为 `curated`,之后再跑 `apply` 也不会改回;只需 `--dsn`,默认 dry-run。
- **编辑与新建(spec 2.67.0)**:攻略是编辑引擎的 `catalog.walkthrough` 类型(家族名 `walkthrough`),走 `/v2/me/proposals` 与审核队列,策略同作品/发行(受信编辑者与审核者直接生效,作品所有者可审,其余排队;审核权限 `edit.catalog.walkthrough.review`)。字段五个:`catalog.walkthrough.chart`(整张图,新字段类型 `document`、diff 提示 `tree`,整体替换、整体校验——严格解码,未知键 422,key 形如 `^[A-Za-z0-9_]{1,32}$` 且同类不重复,引用必须落在图内)、`catalog.walkthrough.pins`(`[{chart_key, character_id}]`,人工确认的关联写 `matched_by = 'curated'`;图里删掉的角色 key 其关联随之删除)、`catalog.walkthrough.lang`(`ja` / `zh-Hans`)、`catalog.walkthrough.hidden`、`catalog.walkthrough.work_id`(所属作品,改错挂的作品;只能改到 galgame 作品,别的媒介 422)。新建走 `POST /v2/me/creations`,`object = walkthrough`、`params.work_id` 必填,patch 必含 chart 与 lang;新建的攻略 `source = nextmoe`、`source_url = null`(库里存 `editor:<uuid>` 只为保持唯一键)、其 `localized` 译文 `is_machine: false`,`lang = zh-Hans` 的图不再输出 zh-Hans 译文。**人工改过的字段导入不再覆盖**:`field_provenance` 的 `chart` 头是人工来源时 `apply` 跳过整篇(计入 `kept_edited`),`pins` 头是人工来源时只同步图、不动关联,`work_id` 头是人工来源时保留人工选的作品。
- **待补全(spec 2.68.0)**:提取闸门判为 `review` 的图(结构合法、文字全是原文,但漏了选项或少连了结局)也会导入,但以隐藏状态写入,并在 `import_review` 记下漏掉的选项原文、原页面标注的结局数与图里连到的结局数、选项覆盖率。`GET /v2/me/walkthrough-backlog`(编辑面,需 `catalog:edit`;`work_id=` / `ids=`)列出「隐藏且 `import_review` 非空」的攻略并带上 `import_review`,不受年龄分级限制;公开读面看不到它们。编辑取消隐藏时 `import_review` 一并清空,攻略随之离开待补全列表。
- **游戏自带路线提示(spec 2.69.0)**:作品字段 `catalog.work.route_hints`(列 `has_route_hints`,默认 false)标记游戏本身能打开路线/选项提示(如 2024 年的 ToHeart 重制版)。攻略列表项与详情带 `work_route_hints`,消费端在为 true 时应先提示读者可以用游戏自带的提示,再让读者选择是否展开攻略。
- **适用版本(spec 2.70.0)**:编辑字段 `catalog.walkthrough.work_release_id`(可空)把攻略挂到所在作品的某个发行上,用于选项文字随版本而变的情形(官方中文版、汉化补丁等)。只能选本作品的发行;攻略改挂到别的作品时它被清空;拆分作品时,跟随被拆出版本的攻略随该版本一起搬走(撤销拆分时搬回)。读面带 `release`(`id`、`title`、`release_kind`、`lang`、`companies`——该发行署名的厂商/汉化组),不限定版本时为 null。
- **从文字生成草稿(spec 2.71.0)**:`POST /v2/me/walkthrough-drafts`(编辑面,需 `catalog:edit`)把一段文字攻略交给语言模型,用导入时同一套提示词、结构约束与闸门整理成选项图草稿,返回 `chart`(与 `catalog.walkthrough.chart` 取值同形)、`verdict`(ok / review / rejected / no_chart)、`coverage`、`missed`、`not_verbatim` 与当日剩余次数。不写资料库、不存原文,只在 `catalog_walkthrough_draft_log` 记用户、字数与时间以计每人每滚动 24 小时 20 次的上限(账号注销时清除)。未配置模型时 503。
- **步骤类型与前提结局(spec 2.79.0)**:`step_type` 增加 `heading`(给后续步骤分组的小标题:日期、第几天、章节、楼层,管到下一个 heading 或本段结束)与 `note`(写给读者的说明,多以 ※ 开头);两者都不是要选的项,消费端给选项编号时应跳过,遇到不认识的 `step_type` 应照常显示 `text` 但不编号。原来被记成 `choice` 的地图路线(`１→２→３`)改为 `action`。`saves[]` 与 `entries[]` 增加 `localized`(与 endings/sections 同形),段增加 `requires_ending_keys`(必须先看过的结局 key,导入时只在 `condition` 提到的每个结局都能对应到本图结局时才填,`condition` 仍是完整原文);坏结局在所属分节只有一个角色时,`character_keys` 补为该角色。编辑器可直接编辑这几项。
- **备注与符号说明(spec 2.79.0)**:`choice` / `action` 步骤增加 `remark` 与 `remark_localized`——来源写在选项后面的结果或效果(`推理正解`、`不正解`、`好感度+1`、`雪乃+1`),原文照录,不属于游戏内文字;没有时为 null。图增加 `legend[]`(`text`、`localized`):来源页面对 ★、☆、⇒、( ) 等符号的定义,每句一条——这些符号在每个页面含义不同,只按这里理解;页面的其他说明文字不收录。`achievement` 只在步骤本身写明「実績 / トロフィー」或其符号在 `legend` 中被定义为成就时为 true(此前把 ★ / ☆ 一律当成就)。

## 11. 评分排行榜(`GET /v2/catalog/rankings`;2026-11-01,spec 2.82.0)

把作品按评分排名:跨全部来源的**共识分**,或任一来源单独排名。是批评空间 `toukei_median` 一类统计榜的超集。**原生分数一律不动**——每个条目的 `per_source[].score` 就是 `catalog_work_rating.score`;旁边并列模型的派生数字。

- **单源估计(经验贝叶斯)**:每源一个分层正态模型。作品真实均值 ~ N(m(n), τ²),先验均值 m 是票数 n 的对数线性样条(全部六源都观察到「票少的作品整体偏低」,例如 Bangumi 3 票以下均分 5.61、千票以上 7.48),每票噪声方差取该源的池化值 `Within`;`prior_votes = Within/τ²` 由加权矩估计从数据得出(2026-11-01 本地副本:vndb 3.63 / bangumi 1.49 / dlsite 8.49 / erogamescape 1.97 / nextmoe 1.60 / howlongtobeat 1.58)。`mean` 为后验均值,`lower`/`upper` 为 90% 区间(标准差用池化 `Within`,不用作品自身的离散度),`median` 是同样收缩后的中位票(EG 从其发布的中央值出发,其余源从直方图内插),`spread` 是投票标准差,`percentile` 是该源内的百分位。
- **共识分**:各源后验均值在源内经「可靠作品」(票数 ≥ 4·prior_votes)的经验分布转成正态分数 g;在多源共有作品上用 EM 拟合单因子模型 g = a + b·θ + ε(θ ~ N(0,1),ε 方差 = 源残差 σ² + 作品自身的测量方差),再按精度加权合并成 θ 的后验。σ² 下限 0.1(EM 曾把 EG 的 σ² 压到 0,共识退化为 EG 一家;留出一源的回测在 0.1 时对全部六源最好)。对外按**偏差值**读:`score = 50 + 10θ`,50 是被两个及以上来源评过的典型作品;另给 `percentile`(在所有有共识的作品里)、`divergence`(票数 ≥ 4·prior_votes 的来源之间最高与最低源内百分位之差)。`sources=` 子集在查询时由各源存的 `num/den` 重新求和(OpenSearch painless 脚本排序/过滤)。
- **默认排序**:`metric=lower`(区间下端,有把握的好作品在前);`order=asc` 时默认 `metric=upper`(只有确定地差才进地雷榜)。另有 `mean`、`median`、`native`、`percentile`、`spread`、`votes`、`sources`、`divergence`。
- **范围**:`scope=vn`(默认)只排视觉小说;`scope=all` 连同目录导入带进 galgame 分类的家用机/PC 普通游戏(RPG、动作等)一起排。作品算视觉小说,当且仅当有一个只收视觉小说或成人游戏的来源为它作保:VNDB 关联、DLsite 关联(作品或发行)、有站点认领、Bangumi 条目的类型标签为 Galgame/VN/乙女(或 ADV/AVG 且带 R18/全年龄标签)或用户标签 galgame/黄油 类至少 3 票,或是 R18 作品且没有 Steam/HowLongToBeat 关联。判定在重建索引时算成 works 文档的 `not_vn`;库里没有 `src_bangumi` 镜像时不判定,全部算视觉小说。模型拟合不受范围影响。
- **筛选**:`/v2/catalog/works` 搜索通道上的全部筛选,另加 `year=`、`circulation=`(`commercial`:有游戏品牌参与;`doujin`:只有同人社团;两者皆无则不归类)、`platform=`(与注册表 `platform=` 同一集合:发行平台、发行 `extra.platforms`、未被压制的作品级平台)、`playtime_min/max=`(分钟,各来源时长估计的中位数)、`min_votes=`/`max_votes=`(裸数字作用于 `by`,共识时为总票数;`源:数字` 按源)、`score_min/max=`(按列表 `unit`)、`min_sources=`、`facets=`(含 `platform`、`circulation`)。
- **存储与刷新**:每次拟合一行 `catalog_rating_model`(参数 jsonb + 报告,保留最近 14 次)。`reindex-catalog` 在重建 works 索引**之前**拟合并保存,所以每日 06:10 的索引重建同时刷新模型;works 文档新增 `rank.<source>.*`、`rank.consensus.*`、`platforms`、`circulation`、`playtime`、`not_vn`(增量映射,不升 `SchemaVersion`)。逐作品的写穿同步读 10 分钟缓存的最新模型。尚无模型时文档不带 `rank`,本面返回 503。
- **诊断**:`go run ./cmd/fit-rating-model --dsn … [--backtest] [--top 30]` 只读拟合并打印参数、回测与榜首;`--apply` 才写入一行模型。

**迁移**:`go run ./cmd/migrate catalog` 创建空表 `catalog_rating_model`(部署的 `migrate-catalog` 任务自动执行);随后一次 `reindex-catalog` 拟合首个模型并填充索引字段。


## 12. 名义署名与角色登场的作品数(2026-11-16,spec 2.88.0)

`GET /v2/catalog/credit-names/{id}/credits` 与 `GET /v2/catalog/characters/{id}/appearances` 新增两个查询参数:

- **`content_limit=sfw|nsfw`**(逗号分隔,与 `/v2/catalog/works` 同一展示轴):在 SQL 里过滤,条目、offset 游标与总数一起变。隐藏 nsfw 的读者带 `nsfw=true&content_limit=sfw`,每页都是满页,站点不必再逐页丢弃作品。
- **`include_total=true`**:列表带 `total`——在本次请求的 `nsfw` 与 `content_limit` 下,所有页合起来列出的**不同作品数**。合并、删除、隔离的作品与全部署名被压制的作品不计入,与条目同一口径。不带时不跑计数查询。

`nsfw=false`(或缺省)的 r18 过滤也挪进了 SQL:过去 r18 作品在分页之后才被剔除,页面会短、offset 也把它们算在内;现在页与 offset 只覆盖可见作品。旧游标仍能解析,但跨版本续页可能错位一页内的几条。

成本:计数走 `idx_catalog_credit_credit_name_id` / `idx_catalog_work_character_character_id` 加 `catalog_work` 主键回表。2026-11-16 本地副本上最多产的名义(4,608 行署名)约 7ms,登场最多的角色约 1.5ms,不需要计数表或缓存。
