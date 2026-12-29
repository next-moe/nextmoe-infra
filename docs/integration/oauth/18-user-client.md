# 18. 用户信息客户端实现指南

> **OAuth 这边不提供 SDK 代码**。接口契约见 [03-cross-service.md](./03-cross-service.md)。每个 consumer 服务自己实现一个薄客户端 —— 通常是 30-150 行 Go 代码，按工作负载需要的复杂度选实现层级。

## 1. 为什么自己写

- **API 是契约，不是 SDK 代码**。HTTP + JSON 任何语言都能调；强行共享 Go 代码会把 Go-only 实现细节绑进契约。
- **每个服务的负载特征不同**：高并发渲染需要 singleflight，单线程脚本不需要；批量大需要分片，每次只查一两个不需要。让 consumer 按需要选层级，比一刀切的"功能齐全 SDK"更合身。
- **代码不跨仓库飘移**。SDK 复制到 N 个仓库之后，API 演化时这 N 份代码各自漂；自己写的客户端，只针对自己业务的本仓库代码，演化清晰。

## 2. L1：最小实现（30-50 行，无缓存）

适用：脚本工具、低 QPS 的后台任务、原型验证、快速接入。

```go
// userclient.go - L1 最小实现
package userclient

import (
    "context"
    "encoding/base64"
    "encoding/json"
    "fmt"
    "net/http"
    "strconv"
    "strings"
    "time"
)

type Brief struct {
    ID     uint     `json:"id"`
    UUID   string   `json:"uuid"`
    Name   string   `json:"name"`
    Avatar string   `json:"avatar"`
    Bio    string   `json:"bio"`
    Status int      `json:"status"`
    Roles  []string `json:"roles"`
}

type Client struct {
    baseURL    string
    authHeader string
    http       *http.Client
}

func New(baseURL, clientID, clientSecret string) *Client {
    creds := clientID + ":" + clientSecret
    return &Client{
        baseURL:    strings.TrimRight(baseURL, "/"),
        authHeader: "Basic " + base64.StdEncoding.EncodeToString([]byte(creds)),
        http:       &http.Client{Timeout: 5 * time.Second},
    }
}

func (c *Client) Users(ctx context.Context, ids []uint) (map[uint]*Brief, error) {
    if len(ids) == 0 {
        return map[uint]*Brief{}, nil
    }
    parts := make([]string, len(ids))
    for i, id := range ids {
        parts[i] = strconv.FormatUint(uint64(id), 10)
    }
    url := fmt.Sprintf("%s/users/batch?ids=%s", c.baseURL, strings.Join(parts, ","))
    req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
    req.Header.Set("Authorization", c.authHeader)
    resp, err := c.http.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    if resp.StatusCode >= 400 {
        return nil, fmt.Errorf("oauth: status=%d", resp.StatusCode)
    }
    var env struct {
        Code int `json:"code"`
        Data struct {
            Users []Brief `json:"users"`
        } `json:"data"`
    }
    if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
        return nil, err
    }
    if env.Code != 0 {
        return nil, fmt.Errorf("oauth: code=%d", env.Code)
    }
    out := make(map[uint]*Brief, len(env.Data.Users))
    for i := range env.Data.Users {
        u := env.Data.Users[i]
        out[u.ID] = &u
    }
    return out, nil
}
```

用法：

```go
cli := userclient.New(
    "https://account.nextmoe.com/api/v1",
    os.Getenv("OAUTH_CLIENT_ID"),
    os.Getenv("OAUTH_CLIENT_SECRET"),
)
users, err := cli.Users(ctx, []uint{1, 2, 3})
```

**什么时候要升级到 L2**：每秒 > 几十次相同 ID 的查询 / 评论列表渲染会拿到大量重复 user_id / OAuth 端响应延迟开始影响 P99。

## 3. L2：加 TTL 缓存（+30 行）

在 L1 基础上加进程内 TTL 缓存。命中后省一次 HTTP 往返。

关键改动：

```go
type cacheEntry struct {
    brief   *Brief
    expires time.Time
}

type Client struct {
    // ... L1 fields
    cache    sync.Map      // uint → cacheEntry
    cacheTTL time.Duration // e.g. 10 * time.Minute
}

func (c *Client) Users(ctx context.Context, ids []uint) (map[uint]*Brief, error) {
    out := make(map[uint]*Brief, len(ids))
    missing := make([]uint, 0, len(ids))
    now := time.Now()

    // 1. 命中缓存的直接放进 out
    for _, id := range ids {
        if v, ok := c.cache.Load(id); ok {
            e := v.(cacheEntry)
            if e.expires.After(now) {
                out[id] = e.brief
                continue
            }
        }
        missing = append(missing, id)
    }

    if len(missing) == 0 {
        return out, nil
    }

    // 2. 缺失的去 API 拉
    fetched, err := c.fetchBatch(ctx, missing)
    if err != nil {
        return out, err
    }

    // 3. 写入缓存 + 合并到 out
    expires := now.Add(c.cacheTTL)
    for id, brief := range fetched {
        c.cache.Store(id, cacheEntry{brief: brief, expires: expires})
        out[id] = brief
    }
    return out, nil
}

// fetchBatch 是把 L1 的 Users 重命名为 fetchBatch，纯走 API 不查缓存
```

**主动失效**：用户改资料后调 `cli.Invalidate(uid)`，删 cache.Store 那条。

**TTL 怎么选**：

| 场景 | TTL 建议 |
|------|---------|
| name/avatar/bio 展示（容忍少量滞后） | 5–10 分钟 |
| status（封号判断需要快） | 30 秒–1 分钟 |
| 内部脚本 / 任务（数据不能错） | 0（不缓存）或 30 秒 |

如果不同字段需要不同 TTL，最简做法是 `status` 的判断不走这个 cache，而是在权限决策时直接解 JWT roles claim（即时、无 RPC）。

**什么时候要升级到 L3**：高并发场景下，缓存 miss 时同一个 user_id 被多个 goroutine 同时查询，重复打 OAuth；或者一次请求里要查 >100 个 user_id（API 单次上限）。

## 4. L3：加 singleflight + 负缓存 + 分片（+50 行）

适用：高并发 HTTP 服务（论坛页面、社区评论流）。

### singleflight：合并并发的相同请求

10 个 goroutine 同时 cache miss 查 user_id=42 → 不要发 10 次 HTTP，只发 1 次。

```go
import "golang.org/x/sync/singleflight"

type Client struct {
    // ...
    sf singleflight.Group
}

func (c *Client) fetchBatch(ctx context.Context, ids []uint) (map[uint]*Brief, error) {
    key := singleflightKey(ids) // 把 sorted ids 拼成 string
    v, err, _ := c.sf.Do(key, func() (any, error) {
        // ... 实际 HTTP 调用
    })
    if err != nil { return nil, err }
    return v.(map[uint]*Brief), nil
}

func singleflightKey(ids []uint) string {
    cp := append([]uint(nil), ids...)
    sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
    parts := make([]string, len(cp))
    for i, id := range cp {
        parts[i] = strconv.FormatUint(uint64(id), 10)
    }
    return strings.Join(parts, ",")
}
```

### 负缓存：避免反复查不存在的 ID

如果传一个不存在的 ID（比如评论指向的用户被删了），API 会把它放进 `not_found` 数组。下次再问还是不存在 —— 短 TTL 缓存它的"不存在"状态，避免反复 RPC。

```go
type Client struct {
    // ...
    notFound        sync.Map      // uint → time.Time (until)
    notFoundTTL     time.Duration // 推荐 1 分钟
}

// 在 Users() 的 1. 检查缓存阶段加：
if v, ok := c.notFound.Load(id); ok {
    if v.(time.Time).After(now) {
        continue // 跳过这个 id，不再请求
    }
}

// 在写入缓存阶段加：把 API 返回的 not_found 数组每个 id 加进 notFound
```

### 自动分片：>100 个 ID 拆成多次请求

API 单次最多 100 个 ID。consumer 不应该让上层调用方关心这个限制。

```go
func chunk(ids []uint, n int) [][]uint {
    out := make([][]uint, 0, (len(ids)+n-1)/n)
    for i := 0; i < len(ids); i += n {
        end := i + n
        if end > len(ids) { end = len(ids) }
        out = append(out, ids[i:end])
    }
    return out
}

// 在 Users() 实际调 API 时：
for _, batch := range chunk(missing, 100) {
    fetched, err := c.fetchBatch(ctx, batch)
    if err != nil { return out, err }
    // 写缓存 + 合并到 out
}
```

### 输入去重

重复 ID 应该折叠成一次：

```go
func dedupe(ids []uint) []uint {
    seen := make(map[uint]struct{}, len(ids))
    out := make([]uint, 0, len(ids))
    for _, id := range ids {
        if _, ok := seen[id]; ok { continue }
        seen[id] = struct{}{}
        out = append(out, id)
    }
    return out
}
```

## 5. 决定哪一级

| 工作负载 | 推荐层级 |
|---------|---------|
| 一次性脚本、低频后台任务 | L1（无缓存） |
| 中频后端服务（每分钟数十–数百次 user 查询） | L2（TTL 缓存） |
| 高并发 HTTP 服务（评论流、社区主页） | L3（全套：singleflight + 负缓存 + 分片） |
| 单机 dev 环境调试 | L1 即可 |

升级路径是单调的：L1 → L2 → L3，每步增量可控。**不要从一开始就上 L3** —— 没并发的场景里 singleflight 是死代码。

## 6. 不在客户端做的事

这些**不应该**进 consumer 的 OAuth 客户端，避免责任错位：

| 事 | 为什么不做 |
|----|-----------|
| 把 user brief 写到本地 user 表 | 那是双写反模式：OAuth 是用户信息的唯一来源 |
| 鉴权（"这个 user 是 admin 吗"） | 用 JWT roles claim 即可，不用查 OAuth |
| 用户列表分页 | OAuth 没暴露这个（也不该暴露）；管理后台直接用 OAuth admin 自己 |
| 修改用户字段 | PATCH /auth/me 走终端用户 token 路径，是另一套客户端 |

## 7. 测试策略

不需要打真 OAuth。用 `httptest.NewServer` 模拟一个返回固定 JSON 的 HTTP server，测客户端的：

- 缓存命中
- 缓存过期
- 不存在 ID 的负缓存
- 并发请求合并（用 `time.Sleep` 让 server 慢）
- 大 ID 列表的分片

参考实现里这些测试加起来约 250 行；按需写。
