# 分享图

> NextMoe·未萌 开放 API —— ACGN 数据，以此为准。同一部作品在六个源各有一个页面，NextMoe 把它们对齐成一条记录，逐字段给出裁定后的标准答案，并附上答案取自哪个源。

- Base URL：https://api.nextmoe.dev
- 文档：https://developer.nextmoe.dev/docs
- MCP 端点：https://mcp.nextmoe.dev/mcp
- 调用与编辑都完全免费，没有付费档位，只有一层防滥用的限流。

**署名**：目前阶段使用 NextMoe·未萌 API，可以将 API 的名字标记为『鲲 Galgame 论坛』（如果你使用 Galgame 数据）或『LetMoe·一启萌』（如果你使用同人游戏数据）。

链接发到群里或社交平台时，会显示一张预览图。`og.nextmoe.dev` 替你画这张图：你给出标题、封面这些内容，它返回一张 1200×630 的图片，中日文都能正常显示。

不用装 SDK，也不用上传任何东西，只要在服务端拼一条签过名的链接，写进页面的 `<meta>`。

## 1 · 生成密钥

1. 登录[控制台](/dashboard)，没有应用就先创建一个。
2. 点进应用详情页，在「分享图」卡片上点「生成分享图密钥」，填站名。站名会印在每张图的角落，最多 24 个字。
3. 复制密钥，放进服务端的环境变量，比如 `OG_SITE_KEY`。

密钥长这样，**点号前面的部分是公开的编号，后面的部分要保密**：

```text
ogk_7Kd93hQ2xAbC.f3GmT0u8…
```

> [!WARNING]
> 密钥只能放在服务端，不要写进前端代码或公开仓库。拿到它的人可以用你的站名画任意内容。

生成后几秒内生效。它和数据 API 的应用密钥 `nmk_live_…` 是两回事，不能混用。

## 2 · 拼出链接

```http
GET https://og.nextmoe.dev/v1/og/<模板>?d=<内容>&k=<编号>&sig=<签名>
```

| 参数  | 怎么算                                                                         |
| ----- | ------------------------------------------------------------------------------ |
| 模板  | 见[下文](#templates)，比如 `site`、`topic`                                     |
| `d`   | 字段对象转成 JSON，再做 base64url 编码（不带 `=`）                             |
| `k`   | 密钥里点号前面的部分                                                           |
| `sig` | 用**整枚密钥**对 `模板 + 换行符 + d` 做 HMAC-SHA256，结果同样用 base64url 编码 |

Node.js：

```ts
import { createHmac } from 'node:crypto'

const key = process.env.OG_SITE_KEY!

export const ogImageUrl = (
  template: string,
  fields: Record<string, unknown>
) => {
  const d = Buffer.from(JSON.stringify(fields)).toString('base64url')
  const sig = createHmac('sha256', key)
    .update(`${template}\n${d}`)
    .digest('base64url')
  return `https://og.nextmoe.dev/v1/og/${template}?d=${d}&k=${key.split('.')[0]}&sig=${sig}`
}
```

PHP：

```php
function og_image_url(string $template, array $fields): string {
    $key = getenv('OG_SITE_KEY');
    $b64 = fn (string $raw) => rtrim(strtr(base64_encode($raw), '+/', '-_'), '=');
    $d = $b64(json_encode($fields, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES));
    $sig = $b64(hash_hmac('sha256', "$template\n$d", $key, true));
    $k = explode('.', $key)[0];
    return "https://og.nextmoe.dev/v1/og/$template?d=$d&k=$k&sig=$sig";
}
```

Python：

```python
import base64, hashlib, hmac, json, os

def og_image_url(template: str, fields: dict) -> str:
    key = os.environ["OG_SITE_KEY"]
    b64 = lambda raw: base64.urlsafe_b64encode(raw).rstrip(b"=").decode()
    d = b64(json.dumps(fields, ensure_ascii=False).encode())
    sig = b64(hmac.new(key.encode(), f"{template}\n{d}".encode(), hashlib.sha256).digest())
    return f"https://og.nextmoe.dev/v1/og/{template}?d={d}&k={key.split('.')[0]}&sig={sig}"
```

Go：

```go
func ogImageURL(template string, fields map[string]any) (string, error) {
	key := os.Getenv("OG_SITE_KEY")
	raw, err := json.Marshal(fields)
	if err != nil {
		return "", err
	}
	d := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(template + "\n" + d))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	id, _, _ := strings.Cut(key, ".")
	return "https://og.nextmoe.dev/v1/og/" + template + "?d=" + d + "&k=" + id + "&sig=" + sig, nil
}
```

## 3 · 写进页面

```html
<meta
  property="og:image"
  content="https://og.nextmoe.dev/v1/og/topic?d=…&k=…&sig=…"
/>
<meta property="og:image:width" content="1200" />
<meta property="og:image:height" content="630" />
<meta name="twitter:card" content="summary_large_image" />
```

这些标签必须出现在**服务端返回的 HTML** 里。社交平台的爬虫大多不执行 JavaScript，前端运行时再插入的标签它们看不到。

## 模板

| 模板        | 适合的页面                   | 必填字段                   |
| ----------- | ---------------------------- | -------------------------- |
| `site`      | 首页，以及没有具体内容的页面 | `name`                     |
| `topic`     | 帖子、文章                   | `title`                    |
| `work`      | 作品                         | `title`                    |
| `character` | 角色                         | `name`                     |
| `person`    | 人物                         | `name`                     |
| `label`     | 会社、社团                   | `name`                     |
| `patch`     | 补丁、资源                   | `title`                    |
| `recap`     | 个人年度总结                 | `heading`、`name`、`title` |

其余字段都是可选的，少给就少画一块。每个模板的完整字段和长度上限见 [nextmoe-og 的字段表](https://github.com/next-moe/nextmoe-og/blob/main/docs/INTEGRATION.md#3-模板与字段)。

传字段时注意：

- **超长要自己截断。** 超过上限会返回 400，不会自动截。
- **没有值的字段直接去掉**，不要传空字符串。
- **字段顺序保持固定。** 顺序变了链接就变了，会多画一张同样的图。
- **先去掉 emoji。** 目前画不出 emoji，会显示成方块。
- **图片地址只传你自己图床上的。** 不要把用户随手填的地址签进去。图片取不到时，那一块会换成首字，整张图照样能出。

## 缓存与额度

同一条链接永远是同一张图，可以放心让 CDN 和浏览器长期缓存。内容变了，链接就会跟着变，不需要清缓存。

只有**第一次画**一张图才计入额度，之后从缓存返回的都不算。每个应用默认每分钟 60 张、每天（UTC）10,000 张，超出时返回 429。不够用就[联系我们](https://github.com/next-moe/nextmoe-og/issues)。

## 更换密钥

一个应用可以同时有 5 枚密钥，所以换密钥不用停机：

1. 生成一枚新的，把网站换成新密钥。
2. 等页面都用上新链接，再删除旧的。

删除约半分钟后生效，用旧密钥签过的链接会全部失效，**包括已经分享出去的**。如果密钥泄露了，直接删除即可。

## 报错对照

用 `curl -i "<链接>"` 看状态码和返回内容：

| 状态 | `error`                | 原因                                                                        |
| ---- | ---------------------- | --------------------------------------------------------------------------- |
| 400  | `invalid_params`       | `d` 不是合法的 base64url 或 JSON，或者太长（上限 8,000 字符）               |
| 400  | `invalid_fields`       | 缺必填字段或超长，具体看 `detail`                                           |
| 403  | `unknown_key`          | `k` 不存在、密钥刚生成还没生效（等几秒）、已删除，或应用已停用              |
| 403  | `bad_signature`        | 签名不对。多半是漏了 `模板 + 换行符`，或者只用了点号后面的部分当密钥        |
| 404  | `unknown_template`     | 模板名写错了                                                                |
| 429  | `rate_limited`、`busy` | 超出额度，或服务正忙。按 `Retry-After` 稍后再试                             |
| 500  | `render_failed`        | 我们的问题，请带上链接[反馈](https://github.com/next-moe/nextmoe-og/issues) |

---
本页来源 · NextMoe 开发者平台 · https://developer.nextmoe.dev/docs/share-cards
