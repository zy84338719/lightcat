package redial

// 后台守护（对齐 luci-app-modem-redial 的双 fork / PID 文件语义）。
//
// 为什么要有：面板/CGI 调 CLI 时不能被 20 秒重拨拖住；--start 必须立刻返回
// 「STARTED」，真正的工作放到独立会话里跑。watchdog 同理要能 start/stop。
//
// Go 里用「自重启 + setsid」等价实现双 fork：父进程 spawn 子进程（Setsid +
// 继承日志 fd），打印 STARTED 后退出；子进程无控制终端，继续干活。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// 默认 PID 路径（可被 -pid-dir 覆盖）。
const (
	DefaultPIDDir           = "/var/run/lightcat"
	RedialPIDFile           = "redial.pid"
	WatchdogPIDFile         = "watchdog.pid"
	daemonEnvKey            = "LIGHTCAT_REDIAL_DAEMON"
	watchdogDaemonEnvKey    = "LIGHTCAT_WATCHDOG_DAEMON"
)

// PIDDir 返回 PID 目录（不存在则用临时目录，保证无 root 也能测）。
func PIDDir(override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	if os.Geteuid() == 0 {
		return DefaultPIDDir
	}
	return filepath.Join(os.TempDir(), "lightcat-run")
}

// WritePID 写 PID 文件。
func WritePID(path string, pid int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644)
}

// RemovePID 删 PID 文件（不存在不报错）。
func RemovePID(path string) {
	_ = os.Remove(path)
}

// ReadPID 读 PID 文件里的进程号。
func ReadPID(path string) (int, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// ProcessAlive 判断 pid 是否还活着（发信号 0）。
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil
}

// IsDaemonRunning 该守护是否在跑（PID 存在且进程活着）。
func IsDaemonRunning(pidFile string) (int, bool) {
	pid, ok := ReadPID(pidFile)
	if !ok {
		return 0, false
	}
	if !ProcessAlive(pid) {
		RemovePID(pidFile)
		return 0, false
	}
	return pid, true
}

// Daemonize 把当前命令重新以守护方式跑起来。
//
// parentArgs 是子进程要执行的参数（不含 argv[0]）。envKey 区分「我是子进程」，
// 防止无限重入。父进程向 stdout 打印 STARTED 后立刻退出（与参考实现一致）。
func Daemonize(envKey string, parentArgs []string, logFile string) error {
	if os.Getenv(envKey) == "1" {
		return nil // 已是子进程
	}

	var logF *os.File
	if logFile != "" {
		_ = os.MkdirAll(filepath.Dir(logFile), 0o755)
		f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			_, _ = fmt.Fprintf(f, "[%s] [*] 启动后台守护…\n", time.Now().Format("2006-01-02 15:04:05"))
			logF = f
		}
	}

	cmd := exec.Command(os.Args[0], parentArgs...)
	cmd.Env = append(os.Environ(), envKey+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if logF != nil {
		cmd.Stdout = logF
		cmd.Stderr = logF
	} else {
		devnull, _ := os.OpenFile(os.DevNull, os.O_RDWR, 0)
		if devnull != nil {
			cmd.Stdout = devnull
			cmd.Stderr = devnull
		}
	}
	if err := cmd.Start(); err != nil {
		if logF != nil {
			logF.Close()
		}
		return fmt.Errorf("启动守护失败: %w", err)
	}
	// 父进程立刻返回；子进程由 init 收养
	if logF != nil {
		logF.Close()
	}
	fmt.Println("STARTED")
	return nil
}

// StopDaemon 停一个守护（SIGTERM，超时再 SIGKILL）。
func StopDaemon(pidFile string) (string, error) {
	pid, running := IsDaemonRunning(pidFile)
	if !running {
		RemovePID(pidFile)
		return "守护未在运行", nil
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !ProcessAlive(pid) {
			RemovePID(pidFile)
			return fmt.Sprintf("已停止（pid %d）", pid), nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	RemovePID(pidFile)
	return fmt.Sprintf("已强制停止（pid %d）", pid), nil
}
