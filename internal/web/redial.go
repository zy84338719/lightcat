// 重拨管家（Redial）面板：手动触发、日志流、QoS 看板、Ntfy/定时配置。
//
// 对齐 luci-app-modem-redial 的全量 UI 语义：
//   - 顶部状态卡片（公网 IP / 连接状态 / 拨号模式 / WAN）+ 刷新状态；
//   - 设备页「立即重拨换 IP」+ 实时日志（成功自动收起，失败留日志）；
//   - 设置页四块：光猫配置 / 定时重拨 / 监测重拨 / 消息推送；
//   - QoS 实时看板、持久化触发日志、立即探测一轮、清空日志；
//   - 发送测试通知、检查更新。
//
// 与 LuCI 版的差异：配置进 settings 表（不是 UCI），日志不落 Flash，
// 多设备下手动重拨按设备、定时与 QoS 绑定「主重拨设备」。
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zy84338719/lightcat/internal/redial"
)

// handleRedial 触发一次手动重拨（POST /devices/{id}/redial）。
//
// Web 适配通道接入的设备**恰恰应该支持**这条操作：重拨走的是光猫 Web
// 界面写通道，不需要 TR-069。所以按钮在 WebOnly 设备上是亮的。
func (s *Server) handleRedial(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		s.redirectMsg(w, r, "/", "重拨功能未启用（未配置光猫地址）")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	d, err := s.store.GetDevice(id)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	cfg := redial.LoadConfig(s.store)
	wan := strings.TrimSpace(r.FormValue("wan"))
	if wan == "" {
		wan = cfg.WANName
	}
	pause := cfg.PauseSec
	if v := strings.TrimSpace(r.FormValue("pause")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pause = n
		}
	}

	go func() {
		ctx := context.Background()
		_, err := s.redial.Run(ctx, redial.Request{
			DeviceID: id,
			Serial:   d.SerialNumber,
			Model:    d.ProductClass,
			WANName:  wan,
			PauseSec: pause,
			Source:   redial.TriggerManual,
		})
		if err != nil {
			s.log.Warn("redial 手动触发失败", "device", id, "err", err)
		}
	}()
	s.redirectMsg(w, r, "/devices/"+strconv.FormatInt(id, 10)+"#redial", "重拨已开始，日志在下方「重拨日志」实时刷新")
}

// handleRedialLog 返回该设备的重拨日志（GET，JSON）。
func (s *Server) handleRedialLog(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.redial == nil {
		writeJSON(w, map[string]any{"lines": []string{}, "running": false, "enabled": false})
		return
	}
	lines := s.redial.Logs().Lines(id)
	// 成功收起：最后出现「重新拨号成功」且不在跑
	done := !s.redial.IsRunning(id)
	ok := false
	for _, ln := range lines {
		if strings.Contains(ln, "重新拨号成功") {
			ok = true
		}
	}
	writeJSON(w, map[string]any{
		"lines":    lines,
		"running":  s.redial.IsRunning(id),
		"cooldown": s.redial.CooldownRemaining(),
		"enabled":  true,
		"done":     done && len(lines) > 0,
		"success":  ok,
	})
}

// handleRedialClear 清空该设备日志（POST）。
func (s *Server) handleRedialClear(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.redial != nil {
		s.redial.Logs().Reset(id)
	}
	s.redirectMsg(w, r, "/devices/"+id+"#redial", "日志已清空")
}

// handleDeviceStatus 查光猫 WAN 状态卡片（GET /devices/{id}/redial/status?force=1）。
func (s *Server) handleDeviceStatus(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		writeJSON(w, map[string]any{"enabled": false, "status": "未启用"})
		return
	}
	force := r.URL.Query().Get("force") == "1"
	st := s.redial.QueryStatus(force)
	writeJSON(w, st)
}

// handleRefreshStatus 强制刷新状态（POST /devices/{id}/redial/status）。
func (s *Server) handleRefreshStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.redial == nil {
		s.redirectMsg(w, r, "/devices/"+id, "重拨功能未启用")
		return
	}
	st := s.redial.QueryStatus(true)
	s.redirectMsg(w, r, "/devices/"+id+"#redial",
		fmt.Sprintf("状态已刷新：%s / %s / %s", st.IP, st.Status, st.Trigger))
}

// handleTestNtfy 发送测试通知（POST /settings/ntfy/test）。
func (s *Server) handleTestNtfy(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		writeJSON(w, map[string]any{"ok": false, "error": "重拨功能未启用"})
		return
	}
	if err := s.redial.TestNtfy(); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "message": "测试通知已发送"})
}

// handleQoSBoard 返回 QoS 看板（GET /api/qos）。
func (s *Server) handleQoSBoard(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		writeJSON(w, map[string]any{"enabled": false, "text": "未启用"})
		return
	}
	round, at := s.redial.Logs().QoS()
	writeJSON(w, map[string]any{
		"enabled":    true,
		"at":         at.Format(time.RFC3339),
		"text":       redial.FormatQoS(round),
		"all_failed": round.AllFailed,
		"any_ok":     round.AnyOK,
		"working":    round.Working,
		"results":    round.Results,
		"cooldown":   s.redial.CooldownRemaining(),
	})
}

// handleQoSTest 立即探测一轮（POST /api/qos/test）。
func (s *Server) handleQoSTest(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		http.Error(w, "重拨功能未启用", http.StatusNotFound)
		return
	}
	round := s.redial.TestQoS()
	writeJSON(w, map[string]any{
		"text":       redial.FormatQoS(round),
		"results":    round.Results,
		"any_ok":     round.AnyOK,
		"all_failed": round.AllFailed,
	})
}

// handleQoSLog 持久化 QoS 触发历史（GET /api/qos/log）。
func (s *Server) handleQoSLog(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		writeJSON(w, map[string]any{"enabled": false, "text": "未启用"})
		return
	}
	ev := s.redial.QoSLog()
	writeJSON(w, map[string]any{
		"enabled": true,
		"text":    redial.FormatQoSLog(ev),
		"events":  ev,
	})
}

// handleQoSLogClear 清空持久化 QoS 日志（POST /api/qos/log/clear）。
func (s *Server) handleQoSLogClear(w http.ResponseWriter, r *http.Request) {
	if s.redial == nil {
		http.Error(w, "重拨功能未启用", http.StatusNotFound)
		return
	}
	s.redial.ClearQoSLog()
	writeJSON(w, map[string]any{"ok": true})
}

// handleCheckUpdate 检查 GitHub Releases 最新版（GET /api/update/check）。
func (s *Server) handleCheckUpdate(w http.ResponseWriter, r *http.Request) {
	res := checkLightcatUpdate(Version)
	writeJSON(w, res)
}

// handleUpgrade 一键升级（POST /api/update）。需要能执行 update.sh 或
// 直接换二进制 + 重启服务 —— 跑在本机 systemd 部署上才有意义。
func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	err := redial.Upgrade(Version, redial.UpgradeOptions{
		ServiceName: "acs",
		OnStatus: func(s2 redial.UpgradeStatus) {
			s.log.Info("upgrade", "stage", s2.Stage, "msg", s2.Message)
		},
	})
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "message": "升级完成，请刷新页面确认版本"})
}

// updateCheckResult 是检查更新结果。
type updateCheckResult struct {
	Current     string `json:"current"`
	Latest      string `json:"latest,omitempty"`
	HasUpdate   bool   `json:"has_update"`
	ReleaseURL  string `json:"release_url,omitempty"`
	Message     string `json:"message"`
	CheckedAt   string `json:"checked_at"`
}

// checkLightcatUpdate 查 GitHub 最新 release（失败如实报错，不装作有/无更新）。
func checkLightcatUpdate(current string) updateCheckResult {
	out := updateCheckResult{
		Current:   current,
		CheckedAt: time.Now().Format(time.RFC3339),
	}
	latest, url := fetchLatestRelease("zy84338719/lightcat")
	if latest == "" {
		out.Message = "检查更新失败（网络不可达或 GitHub 限流）；也可自行到 Releases 页核对"
		return out
	}
	out.Latest = latest
	out.ReleaseURL = url
	out.HasUpdate = versionLess(current, latest)
	if out.HasUpdate {
		out.Message = "发现新版本 " + latest
	} else {
		out.Message = "当前已是最新版本"
	}
	return out
}

// fetchLatestRelease 抓 GitHub latest release 的 tag（空 = 失败）。
func fetchLatestRelease(repo string) (tag, htmlURL string) {
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LightCat-Redial")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()
	var body struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", ""
	}
	return strings.TrimPrefix(strings.TrimSpace(body.TagName), "v"), body.HTMLURL
}

// versionLess 比较 "1.6.0" 形态的版本号（粗比较，够用）。
func versionLess(a, b string) bool {
	parse := func(s string) []int {
		s = strings.TrimPrefix(s, "v")
		parts := strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '-' })
		out := make([]int, 0, 4)
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				break
			}
			out = append(out, n)
		}
		return out
	}
	av, bv := parse(a), parse(b)
	for i := 0; i < 4; i++ {
		x, y := 0, 0
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// redialSettingsKeys 是设置页「重拨」块要读写的 settings 键。
var redialSettingsKeys = []string{
	redial.KeyEnabled,
	redial.KeyWANName,
	redial.KeyPauseSec,
	redial.KeyPrimaryDevice,
	redial.KeyCronEnabled,
	redial.KeyCronSpec,
	redial.KeyQoSEnabled,
	redial.KeyQoSInterval,
	redial.KeyQoSThreshold,
	redial.KeyQoSCooldown,
	redial.KeyQoSTargets,
	redial.KeyNtfyEnabled,
	redial.KeyNtfyServer,
	redial.KeyNtfyTopic,
	redial.KeyNtfyToken,
	redial.KeyNtfyOnManual,
	redial.KeyNtfyOnCron,
	redial.KeyNtfyOnQoS,
	redial.KeyNtfyOnFail,
}

// saveRedialSettings 从表单里挑出重拨相关键写库。checkbox 未勾选 = "0"。
func (s *Server) saveRedialSettings(r *http.Request) {
	boolKeys := map[string]bool{
		redial.KeyEnabled:      true,
		redial.KeyCronEnabled:  true,
		redial.KeyQoSEnabled:   true,
		redial.KeyNtfyEnabled:  true,
		redial.KeyNtfyOnManual: true,
		redial.KeyNtfyOnCron:   true,
		redial.KeyNtfyOnQoS:    true,
		redial.KeyNtfyOnFail:   true,
	}
	for _, k := range redialSettingsKeys {
		var v string
		if boolKeys[k] {
			if r.FormValue(k) == "1" || r.FormValue(k) == "on" {
				v = "1"
			} else {
				v = "0"
			}
		} else {
			v = strings.TrimSpace(r.FormValue(k))
		}
		if k == redial.KeyNtfyToken && v == "" {
			continue
		}
		_ = s.store.SetSetting(k, v)
	}
	// 让后台循环的配置缓存立刻失效，下个 tick 就按新值跑
	if s.redial != nil {
		s.redial.InvalidateConfig()
	}
}

// redialView 是设置页/设备页要用的重拨状态。
type redialView struct {
	Enabled       bool
	WANName       string
	PauseSec      int
	PrimaryDevice string
	CronEnabled   bool
	CronSpec      string
	QoSEnabled    bool
	QoSInterval   int
	QoSThreshold  int
	QoSCooldown   int
	QoSTargets    string
	NtfyEnabled   bool
	NtfyServer    string
	NtfyTopic     string
	NtfyTokenSet  bool
	NtfyOnManual  bool
	NtfyOnCron    bool
	NtfyOnQoS     bool
	NtfyOnFail    bool
	Running       bool
	Cooldown      int
	QoSText       string
	QoSLogText    string
	Status        *redial.Status
	// Available 表示 Manager 已注入（服务起来了就能重拨）。
	Available bool
	// Devices 供「主重拨设备」下拉。
	Devices []deviceOption
}

type deviceOption struct {
	ID   int64
	Name string
}

func (s *Server) buildRedialView(deviceID string) redialView {
	cfg := redial.LoadConfig(s.store)
	v := redialView{
		Enabled:       cfg.Enabled,
		WANName:       cfg.WANName,
		PauseSec:      cfg.PauseSec,
		PrimaryDevice: cfg.PrimaryDevice,
		CronEnabled:   cfg.CronEnabled,
		CronSpec:      cfg.CronSpec,
		QoSEnabled:    cfg.QoSEnabled,
		QoSInterval:   cfg.QoSInterval,
		QoSThreshold:  cfg.QoSThreshold,
		QoSCooldown:   cfg.QoSCooldown,
		QoSTargets:    strings.Join(cfg.QoSTargets, ", "),
		NtfyEnabled:   cfg.NtfyEnabled,
		NtfyServer:    cfg.NtfyServer,
		NtfyTopic:     cfg.NtfyTopic,
		NtfyTokenSet:  cfg.NtfyToken != "",
		NtfyOnManual:  cfg.NtfyOnManual,
		NtfyOnCron:    cfg.NtfyOnCron,
		NtfyOnQoS:     cfg.NtfyOnQoS,
		NtfyOnFail:    cfg.NtfyOnFail,
	}
	if rows, err := s.store.ListDevices(); err == nil {
		for _, d := range rows {
			v.Devices = append(v.Devices, deviceOption{ID: d.ID, Name: d.DisplayName()})
		}
	}
	if s.redial != nil {
		v.Available = true
		v.Running = s.redial.IsRunning(deviceID)
		v.Cooldown = s.redial.CooldownRemaining()
		// 状态卡片只在设备页取（设置页只做配置，不登录光猫，避免每次打开设置都挤会话）
		if deviceID != "" {
			st := s.redial.QueryStatus(false)
			v.Status = &st
		}
		if round, _ := s.redial.Logs().QoS(); len(round.Results) > 0 {
			v.QoSText = redial.FormatQoS(round)
		}
		if ev := s.redial.QoSLog(); len(ev) > 0 {
			v.QoSLogText = redial.FormatQoSLog(ev)
		}
	}
	return v
}

// redirectMsg 带提示跳转。
func (s *Server) redirectMsg(w http.ResponseWriter, r *http.Request, to, msg string) {
	sep := "?"
	if strings.Contains(to, "?") {
		sep = "&"
	}
	http.Redirect(w, r, to+sep+"msg="+url.QueryEscape(msg), http.StatusSeeOther)
}
