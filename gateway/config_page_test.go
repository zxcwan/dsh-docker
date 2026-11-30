package main

import (
	"strings"
	"testing"
)

func TestMaskSK(t *testing.T) {
	cases := map[string]string{
		"sk-714f9c3a2b1d":     "sk-714f****",
		"sk-98e5":             "sk-****", // 太短整段隐藏，不泄漏
		"前导 sk-abcdef1234 后缀": "前导 sk-abcd**** 后缀",
		"没有密钥的一行":             "没有密钥的一行",
	}
	for in, want := range cases {
		if got := maskSecrets(in); got != want {
			t.Errorf("maskSecrets(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaskSecretsKeyValueLines(t *testing.T) {
	in := strings.Join([]string{
		"providers:",
		"  waw:",
		"    apiKey: abcdefghijkl",
		"    token: \"xyz123456\"",
		"    model: deepseek-v4.1-flash",
		"    password: 12345678",
	}, "\n")
	got := maskSecrets(in)
	for _, secret := range []string{"abcdefghijkl", "xyz123456", "12345678"} {
		if strings.Contains(got, secret) {
			t.Fatalf("密钥 %q 未被打码: %q", secret, got)
		}
	}
	if !strings.Contains(got, "model: deepseek-v4.1-flash") {
		t.Fatalf("普通字段被误改: %q", got)
	}
}

// 键名里只是"含"敏感词、并不以它结尾的，不该打码（否则 apiKeyEnv 和
// maxOutputTokens 会被误伤，前者看不到变量名、后者看不到数值）。
func TestMaskKeepsNonSecretLookalikes(t *testing.T) {
	in := "    apiKeyEnv: WAW_API_KEY\n    maxOutputTokens: 512\n    token: real-secret-1234\n"
	got := maskSecrets(in)
	for _, keep := range []string{"apiKeyEnv: WAW_API_KEY", "maxOutputTokens: 512"} {
		if !strings.Contains(got, keep) {
			t.Fatalf("%q 不该被打码: %q", keep, got)
		}
	}
	if strings.Contains(got, "real-secret-1234") {
		t.Fatalf("token 值未打码: %q", got)
	}
}

func TestMaskSecretsIdempotent(t *testing.T) {
	once := maskSecrets("  apiKey: abcdefgh\n  key2: sk-714f9c3a2b1d\n")
	twice := maskSecrets(once)
	if once != twice {
		t.Fatalf("重复打码结果不同:\n once=%q\n twice=%q", once, twice)
	}
}
