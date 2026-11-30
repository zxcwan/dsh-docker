package main

import (
	"html"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// configPath 是网关自留的只读配置查看页（同样在会话认证之后）。
const configPath = "/config"

// configDocuments 是写死的白名单：只读这几个文件，不接受任意路径，杜绝目录穿越。
var configDocuments = []struct {
	Title string
	Path  string
}{
	{"profile 补丁层（手写的这份）", "/root/.dsh/profiles/web/cordis.patch.yml"},
	{"profile 生成结果（勿手改）", "/root/.dsh/profiles/web/cordis.yml"},
}

// maxConfigBytes 防止误配到大文件时把内存和浏览器拖垮。
const maxConfigBytes = 512 * 1024

var (
	// sk-xxxxx 形式的密钥（含 sk- 前缀保留前 4 位，便于你自己认出是哪把 key）
	skPattern = regexp.MustCompile(`sk-[A-Za-z0-9_-]{4,}\*{0,4}`) // 末尾 * 一并吃进来，保证重复打码不变
	// 敏感词必须落在键名结尾：apiKey/promptApiKey 打码，apiKeyEnv(变量名)与 maxOutputTokens 不打码
	kvPattern = regexp.MustCompile(`(?i)^(\s*-?\s*[\w.]*(?:api_?key|token|secret|password|passwd|authorization|cookie)\s*:\s*)("?)(\S.*?)("?)\s*$`)
)

// maskSK 把 sk-abcdef123456 变成 sk-abcd****（保留 4 位便于辨认是哪把 key）；
// 太短的一律整段隐藏，避免「打码」反而把整个密钥露出来。
func maskSK(match string) string {
	body := strings.TrimPrefix(match, "sk-")
	if strings.Contains(body, "****") { // 已打过码，保持原样（保证幂等）
		return match
	}
	const keep = 4
	if len(body) <= 2*keep {
		return "sk-****"
	}
	return "sk-" + body[:keep] + "****"
}

// maskSecrets 把配置文本里的密钥打码；只影响展示，存储的文件不动。
func maskSecrets(text string) string {
	text = skPattern.ReplaceAllStringFunc(text, maskSK)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		m := kvPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		value := m[3]
		// 已经是打码值（例如 sk-abcd****）就不再套一层
		if strings.Contains(value, "****") {
			continue
		}
		masked := "****"
		if len(value) > 4 {
			masked = value[:4] + "****"
		}
		lines[i] = m[1] + m[2] + masked + m[4]
	}
	return strings.Join(lines, "\n")
}

// handleConfigPage 渲染只读、已打码的配置页；任何读取失败都退化成页面内的提示，不 panic。
func handleConfigPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	index := 0
	if raw := r.URL.Query().Get("doc"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 && parsed < len(configDocuments) {
			index = parsed
		}
	}
	doc := configDocuments[index]

	notice := ""
	data, err := os.ReadFile(doc.Path)
	if err != nil {
		notice = "读取失败：" + err.Error()
	}
	content := string(data)
	if len(content) > maxConfigBytes {
		content = content[:maxConfigBytes]
		notice = "文件过大，仅显示前 512 KB。"
	}
	truncated := false
	if len(data) > maxConfigBytes {
		truncated = true
	}
	_ = truncated

	body := html.EscapeString(maskSecrets(content))

	var tabs strings.Builder
	for i, d := range configDocuments {
		class := "tab"
		if i == index {
			class = "tab active"
		}
		tabs.WriteString(`<a class="` + class + `" href="` + configPath + `?doc=` + strconv.Itoa(i) + `">` + html.EscapeString(d.Title) + `</a>`)
	}

	page := `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<title>配置文件 · ` + html.EscapeString(doc.Title) + `</title>
<style>
  :root { color-scheme: light dark; }
  body { margin: 0; font: 14px/1.5 -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif; background: #fafafa; color: #222; }
  header { padding: 14px 18px 10px; border-bottom: 1px solid #e3e3e3; background: #fff; position: sticky; top: 0; }
  h1 { font-size: 15px; margin: 0 0 6px; font-weight: 600; }
  .meta { font-size: 12px; color: #666; word-break: break-all; }
  .tabs { margin: 8px 0 0; display: flex; gap: 8px; flex-wrap: wrap; }
  .tab { font-size: 12px; padding: 4px 10px; border: 1px solid #d8d8d8; border-radius: 999px; color: #444; text-decoration: none; background: #fff; }
  .tab.active { background: #222; border-color: #222; color: #fff; }
  .notice { margin: 12px 18px 0; padding: 8px 12px; font-size: 12px; color: #8a5a00; background: #fff6e5; border: 1px solid #f0dcae; border-radius: 6px; }
  pre { margin: 12px 18px 40px; padding: 14px 16px; background: #fff; border: 1px solid #e3e3e3; border-radius: 8px; overflow: auto; font: 12.5px/1.6 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; white-space: pre; }
  @media (prefers-color-scheme: dark) {
    body { background: #16181c; color: #ddd; }
    header { background: #1c1f24; border-color: #2b2f36; }
    .meta { color: #9aa2ad; }
    .tab { background: #1c1f24; border-color: #333; color: #bbb; }
    .tab.active { background: #ddd; border-color: #ddd; color: #16181c; }
    pre { background: #1c1f24; border-color: #2b2f36; }
    .notice { background: #3a2f18; border-color: #5a4a22; color: #f0c67a; }
  }
</style>
</head>
<body>
<header>
  <h1>配置文件（只读 · 密钥已打码）</h1>
  <div class="meta">` + html.EscapeString(doc.Path) + `</div>
  <div class="tabs">` + tabs.String() + `</div>
</header>
` + func() string {
		if notice == "" {
			return ""
		}
		return `<div class="notice">` + html.EscapeString(notice) + `</div>`
	}() + `
<pre>` + body + `</pre>
</body>
</html>
`

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(page))
}
