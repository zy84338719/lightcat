// `lightcat redial …`：重拨管家 CLI（对齐 luci-app-modem-redial 的命令行能力）。
//
// 面板里能做的事，无界面环境（群晖 / PVE / Docker / 路由器 SSH）也能做：
// 查状态、立刻重拨换 IP、测 UDP、测 Ntfy、看/清 QoS 日志、跑 QoS 监测守护。
//
// 用法：
//
//	lightcat redial --status
//	lightcat redial --start [--wan 2_INTERNET_R_VID_3961] [--delay 3]
//	lightcat redial --cron
//	lightcat redial --test-udp
//	lightcat redial --test-ntfy
//	lightcat redial --show-qos-log | --clear-qos-log | --show-live-qos-log
//	lightcat redial --watchdog
//
// 光猫账号密码：-url/-user/-pass，或环境变量 ONT_URL / ONT_USER / ONT_PASSWORD。
// 配置与面板共用 settings 表（-db 指定同一个库）。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zy84338719/lightcat/internal/redial"
	"github.com/zy84338719/lightcat/internal/store"
)

func runRedial(args []string) error {
	fs := flag.NewFlagSet("redial", flag.ExitOnError)
	var (
		dbPath = fs.String("db", "lightcat.db", "SQLite 文件（与主程序 / 面板共用）")
		base   = fs.String("url", os.Getenv("ONT_URL"), "光猫 Web 地址（默认 ONT_URL）")
		user   = fs.String("user", os.Getenv("ONT_USER"), "光猫账号（默认 ONT_USER）")
		pass   = fs.String("pass", os.Getenv("ONT_PASSWORD"), "光猫密码（默认 ONT_PASSWORD）")
		wan    = fs.String("wan", "", "目标 WAN 名称子串（默认取库里 redial_wan）")
		delay  = fs.Int("delay", 0, "断开等待秒数（默认取库里 redial_pause_sec）")

		doStatus   = fs.Bool("status", false, "查询光猫状态（JSON）")
		doStart    = fs.Bool("start", false, "立即执行一次重拨换 IP（默认后台守护，立刻返回 STARTED）")
		doCron     = fs.Bool("cron", false, "定时任务模式（严格遵循 enabled/cron_enabled）")
		doTestUDP  = fs.Bool("test-udp", false, "测试当前网络 UDP 连通性并输出 JSON")
		doTestNtfy = fs.Bool("test-ntfy", false, "发送测试 Ntfy 消息并输出 JSON")
		doShowQoS  = fs.Bool("show-qos-log", false, "输出 QoS 触发历史日志")
		doClearQoS = fs.Bool("clear-qos-log", false, "清空 QoS 触发历史日志")
		doLiveQoS  = fs.Bool("show-live-qos-log", false, "输出最近一轮 UDP 实时看板")
		doWatchdog = fs.Bool("watchdog", false, "运行 UDP 连通性监测守护（前台，Ctrl-C 退出）")
		doStartWD  = fs.Bool("start-watchdog", false, "后台启动 UDP 监测守护（打印 STARTED）")
		doStopWD   = fs.Bool("stop-watchdog", false, "停止 UDP 监测守护")
		doCheckUpd = fs.Bool("check-update", false, "检查 GitHub Releases 最新版")
		doUpdate   = fs.Bool("update", false, "一键升级到最新版（备份旧二进制，可回滚）")
		fg         = fs.Bool("fg", false, "前台运行（--start 不后台化，便于调试）")
		pidDir     = fs.String("pid-dir", "", "PID 目录（默认 /var/run/lightcat 或临时目录）")
		logFile    = fs.String("log", "", "守护日志文件（--start / --start-watchdog）")
		service    = fs.String("service", "acs", "升级后要重启的服务名（systemd 或 /etc/init.d/ 同名脚本；空 = 不重启）")
		tag        = fs.String("tag", "", "升级到指定版本（如 v1.7.0；空 = 最新）")
		uciPath    = fs.String("uci", "", "OpenWrt UCI 配置文件（默认 /etc/config/lightcat_redial，存在则以它为准）")
	)
	if err := fs.Parse(args); err != nil {
		return err
	}

	needStore := *doStart || *doCron || *doStatus || *doTestNtfy ||
		*doShowQoS || *doClearQoS || *doLiveQoS || *doWatchdog ||
		*doStartWD || *doStopWD
	if !needStore && !*doTestUDP && !*doCheckUpd && !*doUpdate {
		fs.Usage()
		return fmt.Errorf("请指定一个动作：--status / --start / --cron / --test-udp / --test-ntfy / --show-qos-log / --clear-qos-log / --show-live-qos-log / --watchdog / --start-watchdog / --stop-watchdog / --check-update / --update")
	}

	pidRoot := redial.PIDDir(*pidDir)
	redialPID := filepath.Join(pidRoot, redial.RedialPIDFile)
	watchPID := filepath.Join(pidRoot, redial.WatchdogPIDFile)

	// 检查更新 / 一键升级（不需要库）
	if *doCheckUpd {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		t, u, n, h, e := redial.CheckUpdate(lightcatVersion())
		out := map[string]any{"current": lightcatVersion(), "latest": t, "has_update": h, "release_url": u}
		if e != nil {
			out["error"] = e.Error()
		}
		if n != "" && h {
			out["notes"] = truncate(n, 500)
		}
		return enc.Encode(out)
	}
	if *doUpdate {
		enc := json.NewEncoder(os.Stdout)
		err := redial.Upgrade(lightcatVersion(), redial.UpgradeOptions{
			Tag:         *tag,
			ServiceName: *service,
			OnStatus: func(st redial.UpgradeStatus) {
				fmt.Fprintf(os.Stderr, "[%s] %s\n", st.Stage, st.Message)
			},
		})
		if err != nil {
			_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
			return err
		}
		return enc.Encode(map[string]any{"ok": true, "message": "升级完成"})
	}

	if *doStopWD {
		msg, err := redial.StopDaemon(watchPID)
		fmt.Println(msg)
		return err
	}
	if *doStartWD {
		if pid, ok := redial.IsDaemonRunning(watchPID); ok {
			fmt.Printf("守护已在运行（pid %d）\n", pid)
			return nil
		}
		// 子进程参数：必须带上 --pid-dir / --log，否则 PID 会落到默认目录
		childArgs := []string{"redial", "--watchdog", "--fg",
			"--db", *dbPath, "--pid-dir", pidRoot}
		if *base != "" {
			childArgs = append(childArgs, "--url", *base, "--user", *user, "--pass", *pass)
		}
		if err := redial.Daemonize("LIGHTCAT_WATCHDOG_DAEMON", childArgs, *logFile); err != nil {
			return err
		}
		// 给子进程一点时间写 PID
		for i := 0; i < 20; i++ {
			if pid, ok := redial.IsDaemonRunning(watchPID); ok {
				fmt.Printf("守护已启动（pid %d）\n", pid)
				return nil
			}
			time.Sleep(50 * time.Millisecond)
		}
		return fmt.Errorf("守护已拉起但未在 %s 写下 PID（可看日志 %s）", watchPID, *logFile)
	}

	var st *store.Store
	var err error
	if needStore {
		st, err = store.Open(*dbPath)
		if err != nil {
			return err
		}
		defer st.Close()
	}

	creds := redial.DeviceCreds{URL: *base, User: *user, Pass: *pass}
	// OpenWrt：UCI 里有光猫地址/账号就当回退（显式参数优先）
	uciCfg, hasUCI := redial.LoadConfigFromUCI(resolveUCIPath(*uciPath))
	if hasUCI {
		if creds.URL == "" {
			creds.URL = uciCfg.RouterURL
		}
		if creds.User == "" {
			creds.User = uciCfg.Username
		}
		if creds.Pass == "" {
			creds.Pass = uciCfg.Password
		}
	}
	if creds.URL == "" {
		creds.URL = "http://192.168.1.1"
	}
	mgr := redial.New(redial.Options{Store: st, Creds: creds, UCIPath: resolveUCIPath(*uciPath)})

	// loadCfg 按优先级取配置：UCI（OpenWrt）> settings 表 > 默认值。
	// 一次性动作（--status / --test-udp / --start）与守护循环共用同一口径。
	loadCfg := func() redial.Config {
		cfg, _, _ := redial.LoadConfigWith(st, resolveUCIPath(*uciPath))
		return cfg
	}

	// 一次性探测 UDP 不依赖库
	if *doTestUDP {
		cfg := loadCfg()
		round := redial.ProbeAll(cfg.QoSTargets, redial.DefaultUdpTimeout, false)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"any_ok":     round.AnyOK,
			"all_failed": round.AllFailed,
			"working":    round.Working,
			"results":    round.Results,
			"text":       redial.FormatQoS(round),
		})
	}

	if *doShowQoS {
		fmt.Print(redial.FormatQoSLog(mgr.QoSLog()))
		return nil
	}
	if *doClearQoS {
		mgr.ClearQoSLog()
		fmt.Println("QoS 日志已清空")
		return nil
	}
	if *doLiveQoS {
		round, _ := mgr.Logs().QoS()
		fmt.Print(redial.FormatQoS(round))
		return nil
	}
	if *doTestNtfy {
		if err := mgr.TestNtfy(); err != nil {
			enc := json.NewEncoder(os.Stdout)
			_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		return enc.Encode(map[string]any{"ok": true, "message": "测试通知已发送"})
	}
	if *doStatus {
		stt := mgr.QueryStatus(true)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(stt)
	}

	// 触发重拨的公共路径
	trigger := func(source redial.TriggerSource) error {
		cfg := loadCfg()
		targetWan := *wan
		if targetWan == "" {
			targetWan = cfg.WANName
		}
		pause := *delay
		if pause <= 0 {
			pause = cfg.PauseSec
		}
		devID := int64(0)
		if cfg.PrimaryDevice != "" {
			fmt.Sscanf(cfg.PrimaryDevice, "%d", &devID)
		}
		// 配置了启用开关才允许 cron 模式跑（与参考实现 --cron 口径一致）
		if source == redial.TriggerCron && !cfg.Enabled {
			return fmt.Errorf("插件未启用（redial_enabled=0），--cron 跳过")
		}
		if source == redial.TriggerCron && !cfg.CronEnabled {
			return fmt.Errorf("定时重拨未启用（redial_cron_enabled=0），--cron 跳过")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		res, err := mgr.Run(ctx, redial.Request{
			DeviceID: devID,
			WANName:  targetWan,
			PauseSec: pause,
			Source:   source,
		})
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"success":     res.Success,
			"old_ip":      res.OldIP,
			"new_ip":      res.NewIP,
			"wan":         res.WANName,
			"elapsed_sec": int(res.Elapsed.Seconds()),
			"fail_reason": res.FailReason,
			"recovered":   res.Recovered,
		})
	}

	if *doStart {
		if !*fg {
			// 后台守护：立刻返回 STARTED，真正重拨在子进程里跑
			if pid, ok := redial.IsDaemonRunning(redialPID); ok {
				fmt.Printf("重拨任务已在运行（pid %d）\n", pid)
				return nil
			}
			childArgs := []string{"redial", "--start", "--fg",
				"--db", *dbPath, "--pid-dir", pidRoot}
			if *base != "" {
				childArgs = append(childArgs, "--url", *base, "--user", *user, "--pass", *pass)
			}
			if *wan != "" {
				childArgs = append(childArgs, "--wan", *wan)
			}
			if *delay > 0 {
				childArgs = append(childArgs, "--delay", strconv.Itoa(*delay))
			}
			return redial.Daemonize("LIGHTCAT_REDIAL_DAEMON", childArgs, *logFile)
		}
		// 子进程 / --fg：写 PID、跑完清 PID
		_ = redial.WritePID(redialPID, os.Getpid())
		defer redial.RemovePID(redialPID)
		return trigger(redial.TriggerManual)
	}
	if *doCron {
		return trigger(redial.TriggerCron)
	}
	if *doWatchdog {
		if *fg || os.Getenv("LIGHTCAT_WATCHDOG_DAEMON") == "1" {
			_ = redial.WritePID(watchPID, os.Getpid())
			defer redial.RemovePID(watchPID)
			fmt.Println("[*] [UDP Watchdog] 启动 UDP QoS 连通性监测守护…")
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			mgr.Start(ctx)
			<-ctx.Done()
			fmt.Println("[*] [UDP Watchdog] 已退出")
			return nil
		}
		// 默认后台化
		return redial.Daemonize("LIGHTCAT_WATCHDOG_DAEMON",
			[]string{"redial", "--watchdog", "--fg", "--db", *dbPath, "--pid-dir", pidRoot}, *logFile)
	}
	return nil
}

// resolveUCIPath 决定 UCI 配置文件路径：显式 --uci 优先，否则用 OpenWrt 默认路径。
// 文件不存在不算错 —— LoadConfigFromUCI 会回退到 settings 表（完整 LightCat 场景）。
func resolveUCIPath(p string) string {
	if strings.TrimSpace(p) != "" {
		return strings.TrimSpace(p)
	}
	return redial.UCIPath
}

// lightcatVersion 返回运行时版本（与面板 /buildVersion 同一口径）。
func lightcatVersion() string {
	// web.Version 是发版时改的唯一版本号；这里避免 cmd → web 循环，
	// 用 go:embed 不划算，直接读构建变量或回落常量。
	if v := strings.TrimSpace(buildVersion); v != "" {
		return v
	}
	return "1.9.1"
}

// buildVersion 可由 -ldflags "-X main.buildVersion=vX.Y.Z" 注入。
var buildVersion string

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
