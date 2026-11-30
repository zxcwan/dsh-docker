package main

import (
	"bytes"
	"strings"
	"testing"
)

// 子进程环境：网关凭据必须被剔除，其余（dsh 自己要用的）必须原样透传。
// 白名单式过滤会把 DEEPSEEK_API_KEY / 代理 / 时区一起清掉，这里就是防它回归。
func TestChildEnvDropsOnlyGatewaySecrets(t *testing.T) {
	t.Setenv("AUTH_USER", "didiao")
	t.Setenv("AUTH_PASSWORD", "secret-pass")
	t.Setenv("AUTH_TRUSTED_PROXIES", "off")
	t.Setenv("DEEPSEEK_API_KEY", "sk-keep-me")
	t.Setenv("TZ", "Asia/Shanghai")

	env := childEnv()
	joined := strings.Join(env, "\n")
	for _, want := range []string{"DEEPSEEK_API_KEY=sk-keep-me", "TZ=Asia/Shanghai"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("应透传却被剔除: %s", want)
		}
	}
	for _, bad := range []string{"AUTH_USER=", "AUTH_PASSWORD=", "AUTH_TRUSTED_PROXIES="} {
		for _, kv := range env {
			if strings.HasPrefix(kv, bad) {
				t.Fatalf("网关凭据泄漏进子进程: %s", kv)
			}
		}
	}
	if strings.Contains(joined, "secret-pass") {
		t.Fatal("明文密码出现在子进程环境里")
	}
}

// 日志打码：令牌不能进容器日志，但正常日志要照常输出。
func TestTokenMaskWriterMasksLaunchToken(t *testing.T) {
	var out bytes.Buffer
	w := &tokenMaskWriter{w: &out}

	line := "dsh web: http://127.0.0.1:3080/?token=abc123def456 ready\n"
	// 故意切成三段写，模拟跨 Write 边界（不能因此漏打码）
	w.Write([]byte(line[:20]))
	if out.Len() != 0 {
		t.Fatal("整行未结束就输出了，跨边界场景会漏打码")
	}
	w.Write([]byte(line[20:40]))
	w.Write([]byte(line[40:]))

	got := out.String()
	if strings.Contains(got, "abc123def456") {
		t.Fatalf("令牌未被打码: %q", got)
	}
	if !strings.Contains(got, "token=***") {
		t.Fatalf("打码形态不对: %q", got)
	}
	if !strings.Contains(got, "dsh web: http://127.0.0.1:3080/") {
		t.Fatalf("正常日志被破坏: %q", got)
	}

	// 不含令牌的行原样通过
	out.Reset()
	w.Write([]byte("listening on 0.0.0.0:8080\n"))
	if out.String() != "listening on 0.0.0.0:8080\n" {
		t.Fatalf("普通日志被改动: %q", out.String())
	}
}
