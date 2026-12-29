# 接入 NextMoe 登录

> NextMoe·未萌 开放 API —— ACGN 数据，以此为准。同一部作品在六个源各有一个页面，NextMoe 把它们对齐成一条记录，逐字段给出裁定后的标准答案，并附上答案取自哪个源。

- Base URL：https://api.nextmoe.dev
- 文档：https://developer.nextmoe.dev/docs
- MCP 端点：https://mcp.nextmoe.dev/mcp
- 调用与编辑都完全免费，没有付费档位，只有一层防滥用的限流。

**署名**：目前阶段使用 NextMoe·未萌 API，可以将 API 的名字标记为『鲲 Galgame 论坛』（如果你使用 Galgame 数据）或『LetMoe·一启萌』（如果你使用同人游戏数据）。

在你的网站上放一个「用 NextMoe 账号登录」按钮。注册应用全程自助：不用联系管理员，也不需要 `admin.nextmoe.dev` 的权限，那是平台内部的管理后台。

协议是标准的 OAuth 2.0 授权码 + PKCE，同时也是 OpenID Connect，现成的 OIDC 库可以直接用。

| 你在做什么                                | 怎么接                                                  |
| ----------------------------------------- | ------------------------------------------------------- |
| 有服务端的网站（Nuxt、Next.js、Go、PHP…） | 照本页做                                                |
| 纯前端网页                                | 需要一个小服务端来换令牌，见[限制](#limits)             |
| 桌面或手机应用                            | 第 1 步相同，之后看[原生桌面应用接入](/docs/native-app) |
| 登录之后还想读写用户的收藏夹、游玩记录    | 先照本页登录，再看[接入用户数据](/docs/user-data)       |
| 只想读作品资料                            | 不需要登录，看[快速上手](/docs/quickstart)              |

## 1 · 创建应用

1. 用你的 NextMoe 账号登录[控制台](/dashboard)，点「创建应用」，填一个名字。
2. 点进应用详情页，在「用户登录」卡片上点「开启用户登录」。创建弹窗里没有这一项，很多人卡在这里。
3. 选应用类型（见[下文](#client-secret)），填回调地址，勾选需要的 scope，保存。之后随时能改。
4. 复制详情页上的 `client_id`。

> [!NOTE]
> 应用名会显示在同意页上，所以不能含 NextMoe、kungal、官方、official、admin 这类字样。每个账号最多 5 个应用，每个应用最多 5 个回调地址。

### 回调地址

| 写法                                | 是否接受 | 说明                                                                    |
| ----------------------------------- | -------- | ----------------------------------------------------------------------- |
| `https://example.com/auth/callback` | 是       | 必须与授权请求里的 `redirect_uri` 逐字相同，多一个尾斜杠也算不同        |
| `http://127.0.0.1/auth/callback`    | 是       | 本地调试用。端口会被忽略，不用写，实际跑在哪个端口都行                  |
| `http://localhost/auth/callback`    | 否       | 请改用 `127.0.0.1`                                                      |
| `http://example.com/auth/callback`  | 否       | 线上地址必须是 `https`，也不能是裸 IP                                   |
| `myapp://callback`                  | 否       | 不支持自定义 scheme，移动端的做法见[原生桌面应用接入](/docs/native-app) |

### scope

登录一般用 `openid profile email` 就够了。

| scope     | 拿到什么                                     |
| --------- | -------------------------------------------- |
| `openid`  | 用户的稳定标识 `sub`。始终授予，表单里不用勾 |
| `profile` | 用户名 `name`、头像 `picture`                |
| `email`   | 邮箱 `email`                                 |

表单里勾选只代表**允许请求**，授权链接的 `scope` 参数里也要写上才会生效。

## 2 · 要不要 client_secret

开启用户登录时要选应用类型，之后可以改：

| 类型                             | 适合谁                                       | `client_secret`  | PKCE           |
| -------------------------------- | -------------------------------------------- | ---------------- | -------------- |
| 有自己服务端的网站               | 自己写的网站后端，以及必须填写密钥的建站程序 | 发放，只显示一次 | 可选，建议打开 |
| 桌面、手机应用，或不用密钥的网站 | 程序会发到用户手里，或者你不想保管密钥       | 不发             | 强制，`S256`   |

- 密钥在选择第一种类型时自动生成，**只显示一次**。丢了就在「用户登录」卡片上重新生成，旧的立即失效，没有宽限期。
- 密钥只能放在服务端，不要写进前端代码、安装包或公开仓库。泄漏了就马上重新生成。
- 它只用于登录（换令牌和刷新），不能用来调用 NextMoe 的其他接口。调用数据 API 用的是应用密钥 `nmk_live_…`，两者不能混用。

## 3 · 登录流程

| 用途         | 地址                                                           |
| ------------ | -------------------------------------------------------------- |
| 授权         | `https://account.nextmoe.com/api/v1/oauth/authorize`           |
| 换令牌、刷新 | `https://account.nextmoe.com/api/v1/oauth/token`               |
| 用户信息     | `https://account.nextmoe.com/api/v1/oauth/userinfo`            |
| 登出         | `https://account.nextmoe.com/api/v1/oauth/logout`              |
| OIDC 发现    | `https://account.nextmoe.com/.well-known/openid-configuration` |

### 跳转到授权页

生成两个随机串：`code_verifier`（43–128 个字符）和 `state`，存进一个 10 分钟的 HttpOnly cookie，然后把浏览器跳转到：

```http
GET https://account.nextmoe.com/api/v1/oauth/authorize
  ?response_type=code
  &client_id=<client_id>
  &redirect_uri=https%3A%2F%2Fexample.com%2Fauth%2Fcallback
  &scope=openid%20profile%20email
  &state=<state>
  &code_challenge=<BASE64URL(SHA256(code_verifier))>
  &code_challenge_method=S256
```

> [!WARNING]
> 不要把 `state` 和 `code_verifier` 存进 `sessionStorage`。部分手机浏览器和应用内网页在跳走再跳回之后会清空它，用户就永远登录不上。

### 用 code 换令牌

用户同意后，浏览器回到你的回调地址，带着 `code` 和 `state`。先核对 `state`，再**从你的服务端**请求：

```http
POST /api/v1/oauth/token
Content-Type: application/x-www-form-urlencoded

grant_type=authorization_code
&client_id=<client_id>
&code=<code>
&redirect_uri=<与授权时逐字相同>
&code_verifier=<第一步存下的 code_verifier>
```

有密钥的应用再加上 `client_secret`，放在请求体里或用 HTTP Basic 认证都可以。

`code` 只能用一次，10 分钟内有效。成功时返回：

```json
{
  "access_token": "eyJ…",
  "token_type": "Bearer",
  "expires_in": 900,
  "refresh_token": "…",
  "scope": "openid profile email",
  "id_token": "eyJ…"
}
```

如果用户点了取消，回调地址收到的是 `error=access_denied`，没有 `code`。

### 读取用户信息

```http
GET /api/v1/oauth/userinfo
Authorization: Bearer <access_token>
```

```json
{
  "id": 12345,
  "sub": "3f0c…",
  "name": "鲲",
  "email": "user@example.com",
  "picture": "https://…",
  "roles": []
}
```

- 用 `sub` 关联你自己的用户表。用户名和邮箱都可能改，不要拿来当主键。
- 没有请求 `profile` 或 `email` 时，对应的字段**整个不出现**，不是空字符串。不要拼一个假邮箱来补。
- `id_token` 里只有 `sub`，没有用户名和邮箱。有些库默认只读 `id_token`，要另外打开 userinfo。

到这里登录就完成了：在你的库里找到或新建这个用户，再发你自己的会话 cookie。只做登录的话，NextMoe 的令牌可以不存。

### 刷新

登录之后还要代表用户调用 API，才需要刷新。`access_token` 有效期 15 分钟：

```http
POST /api/v1/oauth/token
Content-Type: application/x-www-form-urlencoded

grant_type=refresh_token
&client_id=<client_id>
&refresh_token=<refresh_token>
```

有密钥的应用同样要带 `client_secret`。每次刷新都会换一个新的 `refresh_token`，必须立刻覆盖旧的。旧的只在很短的时间内还能重试，之后再用会让整个会话失效，用户要重新登录。`refresh_token` 是不透明的随机串，默认 90 天有效，只存在服务端。

### 登出

清掉你自己的会话就算登出了你的网站。如果还想让用户同时退出 NextMoe 账号，把浏览器**跳转**到下面的地址（用 `fetch` 请求没有效果）：

```http
GET https://account.nextmoe.com/api/v1/oauth/logout
  ?client_id=<client_id>
  &post_logout_redirect_uri=https%3A%2F%2Fexample.com%2F
```

`post_logout_redirect_uri` 必须与某个已注册的回调地址同域名。

## 4 · 可以直接运行的示例

一个文件，不需要安装依赖，Node.js 20 以上。把 `http://127.0.0.1/auth/callback` 加进应用的回调地址，填好 `CLIENT_ID`，运行 `node server.mjs`，打开 `http://127.0.0.1:3000`。

```js
import { createHash, randomBytes } from 'node:crypto'
import { createServer } from 'node:http'

const CLIENT_ID = 'your-client-id'
const CLIENT_SECRET = '' // 没有密钥的应用留空
const OAUTH = 'https://account.nextmoe.com/api/v1/oauth'
const REDIRECT_URI = 'http://127.0.0.1:3000/auth/callback'

const random = () => randomBytes(32).toString('base64url')

const readCookie = (req, name) =>
  (req.headers.cookie ?? '')
    .split('; ')
    .find((c) => c.startsWith(`${name}=`))
    ?.slice(name.length + 1)

const startLogin = (res) => {
  const state = random()
  const verifier = random()
  const query = new URLSearchParams({
    response_type: 'code',
    client_id: CLIENT_ID,
    redirect_uri: REDIRECT_URI,
    scope: 'openid profile email',
    state,
    code_challenge: createHash('sha256').update(verifier).digest('base64url'),
    code_challenge_method: 'S256'
  })
  res.writeHead(302, {
    // 上线后加上 Secure
    'set-cookie': `oauth=${state}.${verifier}; HttpOnly; SameSite=Lax; Path=/auth; Max-Age=600`,
    location: `${OAUTH}/authorize?${query}`
  })
  res.end()
}

const finishLogin = async (req, res, query) => {
  if (query.get('error')) throw new Error(query.get('error'))
  const [state, verifier] = (readCookie(req, 'oauth') ?? '').split('.')
  if (!state || state !== query.get('state')) throw new Error('state 不一致')

  const tokenRes = await fetch(`${OAUTH}/token`, {
    method: 'POST',
    body: new URLSearchParams({
      grant_type: 'authorization_code',
      client_id: CLIENT_ID,
      code: query.get('code'),
      redirect_uri: REDIRECT_URI,
      code_verifier: verifier,
      ...(CLIENT_SECRET && { client_secret: CLIENT_SECRET })
    })
  })
  const token = await tokenRes.json()
  if (!tokenRes.ok) {
    throw new Error(`${token.error}: ${token.error_description}`)
  }

  const userRes = await fetch(`${OAUTH}/userinfo`, {
    headers: { authorization: `Bearer ${token.access_token}` }
  })
  const user = await userRes.json()

  // 在这里按 user.sub 找到或新建你自己的用户，再发你自己的会话 cookie
  res.writeHead(200, {
    'content-type': 'application/json; charset=utf-8',
    'set-cookie': 'oauth=; Path=/auth; Max-Age=0'
  })
  res.end(JSON.stringify(user, null, 2))
}

createServer(async (req, res) => {
  const url = new URL(req.url, REDIRECT_URI)
  try {
    if (url.pathname === '/auth/login') return startLogin(res)
    if (url.pathname === '/auth/callback') {
      return await finishLogin(req, res, url.searchParams)
    }
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' })
    res.end('<a href="/auth/login">用 NextMoe 账号登录</a>')
  } catch (e) {
    res.writeHead(400, { 'content-type': 'text/plain; charset=utf-8' })
    res.end(`登录失败：${e.message}`)
  }
}).listen(3000, '127.0.0.1')
```

用现成的 OIDC 库时，填这几项就够了：

| 配置项                       | 值                                                                    |
| ---------------------------- | --------------------------------------------------------------------- |
| issuer                       | `https://account.nextmoe.com`                                         |
| client id                    | 控制台里的 `client_id`                                                |
| client secret                | 有就填，没有留空                                                      |
| `token_endpoint_auth_method` | 有密钥用 `client_secret_basic` 或 `client_secret_post`，没有用 `none` |
| PKCE                         | 打开，`S256`                                                          |
| scope                        | `openid profile email`                                                |
| 用户信息来源                 | userinfo 端点，不要只读 `id_token`                                    |

## 5 · 本地调试

不需要在本地搭任何 NextMoe 服务，直接用线上地址和你自己的账号就能调。

1. 给应用加一个回调地址 `http://127.0.0.1/auth/callback`，不写端口。
2. 浏览器里也用 `127.0.0.1` 打开你的网站，**不要用 `localhost`**。两者的 cookie 互不相通，混用时回调里会读不到 `state`。
3. 不确定 `client_id` 对不对时，先查一下。能看到你的应用名就说明没填错：

```bash
curl "https://account.nextmoe.com/api/v1/oauth/client-info?client_id=<client_id>"
```

4. 换令牌失败时，打印完整的响应体，`error_description` 里写着具体原因。

### 报错对照

| 你看到的                                    | 原因                                                        | 怎么办                                                   |
| ------------------------------------------- | ----------------------------------------------------------- | -------------------------------------------------------- |
| 授权时 `15001` 无效的客户端                 | `client_id` 不对                                            | 用上面的命令核对                                         |
| 授权时 `15002` 无效的回调地址               | `redirect_uri` 与登记的不一致                               | 逐字比对协议、域名、路径和尾斜杠                         |
| 同意页上提示「无效的权限范围」（`15006`）   | 请求了应用没有勾选的 scope                                  | 到「用户登录」卡片勾上                                   |
| 回调收到 `error=access_denied`              | 用户点了取消                                                | 回到登录页即可，不是故障                                 |
| 换令牌或刷新 `401 invalid_client`           | `client_id` 不对，或者密钥没带、填错、已被重新生成          | 核对 `client_id`；有密钥的应用检查 `client_secret`       |
| 换令牌 `400 invalid_grant`                  | `code` 用过或过期，`redirect_uri` 或 `code_verifier` 对不上 | 看 `error_description`；回调页被刷新或请求了两次时最常见 |
| 换令牌 `400 invalid_request`，提示需要 PKCE | 没有密钥的应用，授权链接里又没有 `code_challenge`           | 在库里打开 PKCE                                          |
| 浏览器控制台报 CORS 错误                    | 在前端页面里直接请求了令牌端点                              | 改到服务端请求，见[限制](#limits)                        |
| 用户信息里没有邮箱或用户名                  | 授权链接的 `scope` 没写 `email` 或 `profile`                | 补上并让用户重新授权；刷新令牌不会增加 scope             |
| 登录十几分钟后调用 API 返回 `401`           | `access_token` 过期                                         | 按[刷新](#refresh)处理                                   |
| 刷新时 `400 invalid_grant`                  | 用了旧的 `refresh_token`，或会话已失效                      | 确认每次刷新后都保存了新的；仍失败就让用户重新登录       |

## 限制

- **纯前端网页不能直接换令牌。** 令牌端点不向第三方域名开放跨域请求，换令牌、刷新和读取用户信息都要由你的服务端来做，一个云函数就够。
- **同意页会标出「第三方应用」。** 所有自助创建的应用都有这个标记，去不掉。
- **用户登录开启后不能关闭**，只能改回调地址和 scope。不再使用时，在控制台删除应用。

## 接下来

- [鉴权与凭据](/docs/authentication)：用户令牌和应用密钥分别能调用什么。
- [接入用户数据](/docs/user-data)：登录之后读写收藏夹、评分和游玩记录。
- [原生桌面应用接入](/docs/native-app)：Tauri、Wails 等桌面客户端的完整流程。

---
本页来源 · NextMoe 开发者平台 · https://developer.nextmoe.dev/docs/oauth-login
