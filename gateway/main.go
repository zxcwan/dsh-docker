package main

import (
	"bytes"
	_ "embed" // go:embed 所需
	"flag"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"
)

//go:embed static/login.html
var loginTemplate string // 登录页模板，启动时由编译器嵌入

var (
	listen         = flag.String("listen", "127.0.0.1:8080", "监听地址（容器内接线见 Dockerfile CMD，本机运行默认回环）")
	backend        = flag.String("backend", "http://127.0.0.1:3080", "上游地址（dsh web 子进程也按此 host:port 启动）")
	insecureCookie = flag.Bool("insecure-cookie", false, "本地 http 调试时关闭 cookie 的 Secure 标志")
	tlsListen      = flag.String("tls-listen", "", "自签 HTTPS 监听地址（如 0.0.0.0:8443），空则关闭")

	// dsh web 子进程守护（容器内由 Dockerfile CMD 传入；本机单独用 dsh-gateway 时留空 = 纯代理）
	dshBin  = flag.String("dsh-bin", "", "dsh web 的 bin.js 路径，非空则作为子进程守护")
	workDir = flag.String("work-dir", "/root", "dsh 工作目录（cwd，工作区根目录；配置固定在其下 .dsh/），仅 -dsh-bin 非空时使用")
)

const restartDelay = 2 * time.Second // dsh web 崩溃后的重启间隔

// 认证入口在网关自留命名空间（见 auth.go），旧 /login 已不保留
func main() {
	log.SetPrefix("[dsh-gateway] ")
	flag.Parse()

	user := os.Getenv("AUTH_USER")
	if user == "" {
		log.Fatal("需要环境变量 AUTH_USER（登录用户名）")
	}
	pass := os.Getenv("AUTH_PASSWORD")
	if pass == "" {
		log.Fatal("需要环境变量 AUTH_PASSWORD（登录密码）")
	}

	backendURL, err := url.Parse(*backend)
	if err != nil {
		log.Fatal(err)
	}

	// 容器内即时哈希，不落盘
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	authUser, authHash = user, string(hash)

	// 显式 mux：HTTP 与自签 HTTPS 共用同一套 handler
	mux := http.NewServeMux()
	mux.HandleFunc(loginPath, handleLogin)
	mux.HandleFunc(logoutPath, handleLogout)

	// 认证边界在 requireAuth 内：数据面与页面导航需会话，浏览器资源请求公开
	mux.Handle(homePath, requireAuth(proxyHandler(backendURL)))
	// 信任插件 bundle：具体 pattern 优先于 catch-all，走会话认证
	mux.Handle(trustPluginPath, requireAuth(http.HandlerFunc(serveTrustPlugin)))
	// 只读配置查看页（替代 dsh 设置里那个调本机编辑器的按钮，容器里没有编辑器）
	mux.Handle(configPath, requireAuth(http.HandlerFunc(handleConfigPage)))

	log.Printf("认证用户: %s", user)
	log.Printf("listening on %s -> %s", *listen, *backend)
	log.Printf("auth portal: http://%s%s", *listen, loginPath)

	// 本进程是容器 PID 1：docker stop 的 SIGTERM 只发给它，由 supervise 转发给 dsh web
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// 自签 HTTPS（可选）：直连访问时的安全上下文，免 nginx
	if *tlsListen != "" {
		go func() {
			log.Fatal(startTLS(*tlsListen, mux))
		}()
	}
	go func() {
		log.Fatal(http.ListenAndServe(*listen, mux))
	}()

	supervise(sigCh, backendURL)
}

// supervise：以子进程启动 dsh web，崩溃自动重启，信号转发后退出（Go 运行时自动回收僵尸，无需 init）
func supervise(sigCh <-chan os.Signal, backendURL *url.URL) {
	// 纯代理模式（未传 -dsh-bin）：常驻等退出信号，Ctrl+C 可正常退出
	if *dshBin == "" {
		<-sigCh
		return
	}

	// 子进程接线与 -backend 同一来源：dsh web 必须监听在代理的上游地址上
	host := backendURL.Hostname()
	port := backendURL.Port()
	if port == "" {
		port = "80"
	}
	// --no-open：容器里没有可交接的浏览器；启动 URL 由网关从 stdout 捕获后注入登录跳转
	args := []string{*dshBin, "web", "--host", host, "--port", port, "--no-open"}
	// 配置目录 = $HOME/.dsh：容器内 HOME=/root=工作区，用 dsh 原生默认即可，无需 DSH_HOME 覆盖
	if err := os.MkdirAll(*workDir, 0o755); err != nil {
		log.Fatalf("创建工作目录失败: %v", err)
	}
	home, _ := os.UserHomeDir()
	log.Printf("工作区: %s，配置目录: %s/.dsh", *workDir, home)

	// dsh 配置目录用官方原生默认 $HOME/.dsh（容器内 HOME=/root=工作区，与 <work-dir>/.dsh 一致），
	// ssh/nvm/bashrc 全走 HOME=/root，无需覆盖环境变量
	for {
		log.Printf("启动 dsh web (%s:%s) ...", host, port)
		launchTokens.reset() // 旧进程令牌对新进程无效
		cmd := exec.Command("node", args...)
		cmd.Dir = *workDir // dsh 的 cwd：工作区根目录（ssh 走 HOME=/root/.ssh，不受 cwd 影响）
		cmd.Env = childEnv()
		// 日志走打码 writer：容器日志里不该出现启动令牌，但 launchTokenSink 必须
		// 拿到原样字节才能解析，两者因此分开接
		cmd.Stdout = io.MultiWriter(&tokenMaskWriter{w: os.Stdout}, launchTokens)
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			log.Fatalf("启动 dsh web 失败: %v", err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		select {
		case sig := <-sigCh:
			// 转发信号后等 dsh 退出，容器停止时优雅收尾
			log.Printf("收到 %s，转发给 dsh web", sig)
			cmd.Process.Signal(sig)
			<-done
			log.Printf("已停止")
			return
		case err := <-done:
			log.Printf("dsh web 意外退出(%v)，%s 后重启", err, restartDelay)
			select {
			case sig := <-sigCh:
				log.Printf("收到 %s，退出", sig)
				return
			case <-time.After(restartDelay):
			}
		}
	}
}

// childEnv 给 dsh 子进程准备环境：继承全部，只剔除「只属于网关」的凭据。
// 刻意用黑名单而不是白名单——compose 里给 dsh 配的 DEEPSEEK_API_KEY、代理、
// 时区、PATH/HOME 等必须原样透传，白名单会把它们一起清掉。
// 剔掉的三个变量只有网关自己用：AUTH_USER/AUTH_PASSWORD 是登录凭据（明文密码
// 不该进子进程），AUTH_TRUSTED_PROXIES 是网关的限速/取 IP 配置。
func childEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			out = append(out, kv)
			continue
		}
		switch kv[:i] {
		case "AUTH_USER", "AUTH_PASSWORD", "AUTH_TRUSTED_PROXIES":
			continue
		}
		out = append(out, kv)
	}
	return out
}

// tokenMaskWriter 把子进程 stdout 里的 dsh 启动令牌打码后再写容器日志
// （`?token=xxx` → `?token=***`）。按行缓冲：启动 URL 是整行输出，跨 Write
// 边界拼接会把令牌切断导致漏打码，所以攒到换行再输出。
type tokenMaskWriter struct {
	w   io.Writer
	buf []byte
}

var tokenParamRe = regexp.MustCompile(`(token=)[^\s&"'<>]+`)

func (m *tokenMaskWriter) Write(p []byte) (int, error) {
	m.buf = append(m.buf, p...)
	for {
		i := bytes.IndexByte(m.buf, '\n')
		if i < 0 {
			break
		}
		if _, err := m.w.Write(tokenParamRe.ReplaceAll(m.buf[:i+1], []byte("${1}***"))); err != nil {
			return len(p), err
		}
		m.buf = m.buf[i+1:]
	}
	if len(m.buf) > 64*1024 { // 无换行的超长输出：直接打码输出，避免无限攒内存
		if _, err := m.w.Write(tokenParamRe.ReplaceAll(m.buf, []byte("${1}***"))); err != nil {
			return len(p), err
		}
		m.buf = m.buf[:0]
	}
	return len(p), nil
}
