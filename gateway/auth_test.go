package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// requireAuth 的语义：除 PWA manifest 这个精确白名单外，一切请求都要会话。
// 历史背景见 auth.go 的 doc 注释——曾经按 Sec-Fetch-* 放行「资源请求」，
// 结果 curl 伪造一个头就能绕过认证，下面第一条用例就是那个回归。
func TestRequireAuthRequiresSession(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		mode      string
		dest      string
		withLogin bool
		wantOK    bool // false = 应 302 登录页
	}{
		// H1 回归：伪造 Sec-Fetch 头不再放行
		{"伪造 Sec-Fetch 读 /config", "/config", "cors", "empty", false, false},
		{"伪造 Sec-Fetch 读首页（会泄露 dsh 令牌）", "/", "cors", "empty", false, false},
		{"伪造 module 头读 bundle", "/assets/index.js", "navigate", "script", false, false},
		{"伪造样式头", "/assets/index.css", "no-cors", "style", false, false},
		{"伪造 image 头", "/favicon.svg", "no-cors", "image", false, false},
		// 普通导航与数据面本来就要会话
		{"页面导航（document）", "/", "navigate", "document", false, false},
		{"无 Sec-Fetch 头（curl）", "/", "", "", false, false},
		{"数据面 /api", "/api/settings", "", "", false, false},
		{"数据面 /plugins", "/plugins/x/client.js", "", "", false, false},
		// 唯一白名单：PWA manifest 由浏览器无凭据抓取
		{"manifest 无会话放行", "/manifest.webmanifest", "no-cors", "manifest", false, true},
		// 有会话时一切放行
		{"已登录读首页", "/", "navigate", "document", true, true},
		{"已登录读 /config", "/config", "navigate", "document", true, true},
		{"已登录读 bundle", "/assets/index.js", "navigate", "script", true, true},
		{"已登录调 /api", "/api/settings", "cors", "empty", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hit := false
			h := requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
			req := httptest.NewRequest(http.MethodGet, c.path, nil)
			if c.mode != "" {
				req.Header.Set("Sec-Fetch-Mode", c.mode)
			}
			if c.dest != "" {
				req.Header.Set("Sec-Fetch-Dest", c.dest)
			}
			if c.withLogin {
				req.AddCookie(&http.Cookie{Name: cookieName, Value: newSession()})
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if c.wantOK && !hit {
				t.Fatalf("应放行却被拦: %s（%d）", c.path, rec.Code)
			}
			if !c.wantOK {
				if hit {
					t.Fatalf("应拦截却放行: %s mode=%s dest=%s", c.path, c.mode, c.dest)
				}
				if rec.Code != http.StatusFound {
					t.Fatalf("应 302 登录页，实际 %d", rec.Code)
				}
			}
		})
	}
}

// clientIP 只在内网/本机直连（可信反代）时才采信 X-Forwarded-For，且取最右侧
// 不可信跳；外部直连一律用 RemoteAddr，否则换一个 XFF 就能绕过 5 次锁定，
// 或者把别人 IP 锁死。
func TestClientIPTrustsForwardedForOnlyFromTrustedPeer(t *testing.T) {
	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		want       string
	}{
		{name: "公网直连忽略 XFF", remoteAddr: "203.0.113.9:5555", xff: "1.2.3.4", want: "203.0.113.9"},
		{name: "公网直连无 XFF", remoteAddr: "203.0.113.9:5555", xff: "", want: "203.0.113.9"},
		{name: "内网反代取 XFF", remoteAddr: "172.18.0.1:40000", xff: "198.51.100.7", want: "198.51.100.7"},
		{name: "多层反代取最右不可信跳", remoteAddr: "172.18.0.1:40000", xff: "1.2.3.4, 198.51.100.7, 10.0.0.5", want: "198.51.100.7"},
		{name: "XFF 非法退回直连方", remoteAddr: "192.168.0.3:40000", xff: "not-an-ip", want: "192.168.0.3"},
		{name: "反代但无 XFF", remoteAddr: "127.0.0.1:40000", xff: "", want: "127.0.0.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, loginPath, nil)
			r.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := clientIP(r); got != tc.want {
				t.Fatalf("clientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}

// 并发记录失败不能丢计数（原来直接改 *attempt 字段，map 命中率高时计数会丢，
// 5 次锁定形同虚设），也不应该让 -race 报数据竞争。
func TestRecordFailureCountsConcurrently(t *testing.T) {
	const ip = "203.0.113.77"
	clearFailures(ip)
	var wg sync.WaitGroup
	for i := 0; i < maxFailures-1; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recordFailure(ip)
		}()
	}
	wg.Wait()
	if limited(ip) {
		t.Fatal("还没到 maxFailures 就被锁了")
	}
	recordFailure(ip)
	if !limited(ip) {
		t.Fatal("达到 maxFailures 次后应该锁定")
	}
	clearFailures(ip)
	if limited(ip) {
		t.Fatal("clearFailures 之后不应该还锁着")
	}
}
