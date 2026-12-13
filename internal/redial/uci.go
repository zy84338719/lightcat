package redial

// UCI 配置源：OpenWrt 上 LuCI 改的是 /etc/config/lightcat_redial（UCI），
// 而 LoadConfig 读的是 SQLite settings 表（完整 LightCat 面板那条链）。
// 两套配置源必须打通：CLI 在 OpenWrt 上跑时用 UCI 里的值覆盖 settings，
// 否则 LuCI 上改完配置根本不生效。
//
// 优先级（LoadConfigWith 的约定）：
//
//	显式 CLI 参数 > UCI（文件存在且解析成功）> settings 表 > 默认值
//
// UCI 文件**整体**作为配置源（不逐字段与 settings 叠加）——
// enabled '0' 是「明确关掉」而不是「没配」，逐字段叠加会分不清这两者。
// UCI 里没写的项走默认值，与 LoadConfig 的缺省口径一致。

import (
	"bufio"
	"os"
	"strconv"
	"strings"

	"github.com/zy84338719/lightcat/internal/store"
)

// UCIPath 是 OpenWrt 上的默认配置文件路径。
const UCIPath = "/etc/config/lightcat_redial"

// UCIConfig 是 /etc/config/lightcat_redial 解析结果。
//
// 除 redial 配置外还带光猫连接三件套（router_url / username / password）——
// OpenWrt 单机场景没有「设备表」的概念，光猫地址由 UCI 直接给，
// 对应 CLI 的 --url / --user / --pass。
type UCIConfig struct {
	Config

	// RouterURL / Username / Password 是光猫 Web 后台的连接信息
	//（映射到 CLI 的 --url / --user / --pass / 环境变量 ONT_*）。
	RouterURL string
	Username  string
	Password  string
}

// LoadConfigFromUCI 解析 OpenWrt UCI 配置文件。
//
// 返回 ok=false 表示文件不存在或没有 lightcat_redial 段 —— 调用方回退 settings 表。
// 解析到的值缺项走默认值（与 LoadConfig 同口径）。
func LoadConfigFromUCI(path string) (UCIConfig, bool) {
	f, err := os.Open(path)
	if err != nil {
		return UCIConfig{}, false
	}
	defer f.Close()

	// UCI 的 option 值：全文件平铺读取即可 —— 本文件约定只有一个
	// config lightcat_redial 'config' 段，重名 option 取最后一个（UCI 语义）。
	opts := map[string]string{}
	inSection := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := splitUCIFields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "config":
			// config lightcat_redial ['config']
			inSection = len(fields) >= 2 && fields[1] == "lightcat_redial"
		case "option":
			if inSection && len(fields) >= 3 {
				opts[fields[1]] = fields[2]
			}
		}
	}
	if len(opts) == 0 {
		return UCIConfig{}, false
	}

	get := func(k string) string { return strings.TrimSpace(opts[k]) }
	getBool := func(k string, def bool) bool {
		v := get(k)
		if v == "" {
			return def
		}
		return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "on")
	}
	getInt := func(k string, def int) int {
		v := get(k)
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return def
		}
		return n
	}

	cfg := UCIConfig{
		RouterURL: get("router_url"),
		Username:  get("username"),
		Password:  get("password"),
		Config: Config{
			Enabled:      getBool("enabled", false),
			WANName:      get("wan_name"),
			PauseSec:     getInt("pause_seconds", DefaultPauseSec),
			CronEnabled:  getBool("cron_enabled", false),
			CronSpec:     get("cron_time"),
			QoSEnabled:   getBool("udp_watchdog_enabled", false),
			QoSInterval:  getInt("udp_check_interval", DefaultQoSInterval),
			QoSThreshold: getInt("udp_fail_threshold", DefaultQoSThreshold),
			QoSCooldown:  getInt("udp_cooldown", DefaultQoSCooldown),
			NtfyEnabled:  getBool("ntfy_enabled", false),
			NtfyServer:   get("ntfy_server"),
			NtfyTopic:    get("ntfy_topic"),
			NtfyToken:    get("ntfy_token"),
			// NtfyOn* 在 UCI 里没有独立开关时默认全开（与 LoadConfig 的默认一致）
			NtfyOnManual: getBool("ntfy_on_manual", true),
			NtfyOnCron:   getBool("ntfy_on_cron", true),
			NtfyOnQoS:    getBool("ntfy_on_qos", true),
			NtfyOnFail:   getBool("ntfy_on_fail", true),
		},
	}
	// UCI 里的 UDP 目标可写 udp_targets（逗号分隔）；没写用默认目标表
	if t := get("udp_targets"); t != "" {
		for _, s := range strings.FieldsFunc(t, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t'
		}) {
			if s = strings.TrimSpace(s); s != "" {
				cfg.QoSTargets = append(cfg.QoSTargets, s)
			}
		}
	} else {
		cfg.QoSTargets = append(cfg.QoSTargets, DefaultQoSTargets...)
	}
	// 与 LoadConfig 同口径的收尾归一
	if cfg.CronSpec == "" {
		cfg.CronSpec = DefaultCronSpec
	}
	if cfg.QoSInterval < 5 {
		cfg.QoSInterval = DefaultQoSInterval
	}
	if cfg.QoSThreshold < 1 {
		cfg.QoSThreshold = DefaultQoSThreshold
	}
	if cfg.QoSCooldown < 10 {
		cfg.QoSCooldown = DefaultQoSCooldown
	}
	if cfg.PauseSec < 1 {
		cfg.PauseSec = DefaultPauseSec
	}
	if cfg.NtfyServer == "" {
		cfg.NtfyServer = DefaultNtfyServer
	}
	return cfg, true
}

// LoadConfigWith 按优先级合并配置：UCI 存在则整体用 UCI，否则回退 settings 表。
// 返回的 UCIConfig 额外带光猫连接三件套（UCI 有才填）。
func LoadConfigWith(st *store.Store, uciPath string) (Config, UCIConfig, bool) {
	if uciPath == "" {
		uciPath = UCIPath
	}
	if u, ok := LoadConfigFromUCI(uciPath); ok {
		return u.Config, u, true
	}
	return LoadConfig(st), UCIConfig{}, false
}

// splitUCIFields 把一行 UCI 拆成字段：空白分隔，单/双引号包住的值含空格。
// 够用即可 —— UCI 的完整词法（转义、续行）在配置文件场景里用不到。
func splitUCIFields(line string) []string {
	var out []string
	var cur strings.Builder
	var quote rune // 0 = 未在引号里
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
