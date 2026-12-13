package redial

import (
	"os"
	"path/filepath"
	"testing"
)

const sampleUCI = `# LightCat 重拨管家（OpenWrt CLI）配置
config lightcat_redial 'config'
	option enabled '1'
	option router_url 'http://192.168.1.1'
	option username 'admin'
	option password 'secret'
	option wan_name '2_INTERNET_R_VID_3961'
	option pause_seconds '5'
	option cron_enabled '1'
	option cron_time '30 4 * * 1-5'
	option udp_watchdog_enabled '1'
	option udp_check_interval '90'
	option udp_fail_threshold '3'
	option udp_cooldown '240'
	option udp_targets '1.1.1.1:53, stun.example.com:3478'
	option ntfy_enabled '1'
	option ntfy_server 'https://ntfy.example.com'
	option ntfy_topic 'home-ont'
	option ntfy_token 'tk-abc'
	option ntfy_on_manual '0'
	option ntfy_on_fail '1'
`

func TestLoadConfigFromUCI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lightcat_redial")
	if err := os.WriteFile(path, []byte(sampleUCI), 0o644); err != nil {
		t.Fatal(err)
	}
	u, ok := LoadConfigFromUCI(path)
	if !ok {
		t.Fatal("应当解析成功")
	}

	// 光猫连接三件套
	if u.RouterURL != "http://192.168.1.1" {
		t.Errorf("RouterURL = %q", u.RouterURL)
	}
	if u.Username != "admin" || u.Password != "secret" {
		t.Errorf("账号密码错：%q / %q", u.Username, u.Password)
	}

	c := u.Config
	if !c.Enabled {
		t.Error("enabled 应为 true")
	}
	if c.WANName != "2_INTERNET_R_VID_3961" {
		t.Errorf("WANName = %q", c.WANName)
	}
	if c.PauseSec != 5 {
		t.Errorf("PauseSec = %d", c.PauseSec)
	}
	if !c.CronEnabled || c.CronSpec != "30 4 * * 1-5" {
		t.Errorf("cron：enabled=%v spec=%q", c.CronEnabled, c.CronSpec)
	}
	if !c.QoSEnabled || c.QoSInterval != 90 || c.QoSThreshold != 3 || c.QoSCooldown != 240 {
		t.Errorf("QoS 参数错：%+v", c)
	}
	if len(c.QoSTargets) != 2 || c.QoSTargets[0] != "1.1.1.1:53" || c.QoSTargets[1] != "stun.example.com:3478" {
		t.Errorf("QoSTargets = %#v", c.QoSTargets)
	}
	if !c.NtfyEnabled || c.NtfyServer != "https://ntfy.example.com" || c.NtfyTopic != "home-ont" || c.NtfyToken != "tk-abc" {
		t.Errorf("Ntfy 参数错：%+v", c)
	}
	// 显式关掉的项要关；没写的项走默认（全开）
	if c.NtfyOnManual {
		t.Error("ntfy_on_manual '0' 应为 false")
	}
	if !c.NtfyOnCron || !c.NtfyOnQoS {
		t.Error("没写的 NtfyOn* 应默认 true")
	}
	if !c.NtfyOnFail {
		t.Error("ntfy_on_fail '1' 应为 true")
	}
}

func TestLoadConfigFromUCIMissing(t *testing.T) {
	if _, ok := LoadConfigFromUCI(filepath.Join(t.TempDir(), "nope")); ok {
		t.Error("文件不存在应回退")
	}
	// 有文件但没有 lightcat_redial 段也回退
	path := filepath.Join(t.TempDir(), "lightcat_redial")
	if err := os.WriteFile(path, []byte("config system 'system'\n\toption hostname 'OpenWrt'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadConfigFromUCI(path); ok {
		t.Error("非 lightcat_redial 段应回退")
	}
}

func TestLoadConfigFromUCIDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lightcat_redial")
	// 只写一项，其余走默认 —— 与 LoadConfig 的缺省口径一致
	if err := os.WriteFile(path, []byte("config lightcat_redial 'config'\n\toption enabled '1'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u, ok := LoadConfigFromUCI(path)
	if !ok {
		t.Fatal("应当解析成功")
	}
	c := u.Config
	if c.CronSpec != DefaultCronSpec {
		t.Errorf("CronSpec 默认 = %q", c.CronSpec)
	}
	if c.PauseSec != DefaultPauseSec || c.QoSInterval != DefaultQoSInterval ||
		c.QoSThreshold != DefaultQoSThreshold || c.QoSCooldown != DefaultQoSCooldown {
		t.Errorf("默认值错：%+v", c)
	}
	if c.NtfyServer != DefaultNtfyServer {
		t.Errorf("NtfyServer 默认 = %q", c.NtfyServer)
	}
	if len(c.QoSTargets) != len(DefaultQoSTargets) {
		t.Errorf("QoSTargets 应默认 %d 条，得到 %d", len(DefaultQoSTargets), len(c.QoSTargets))
	}
}

// UCI 里 enabled '0' 是「明确关掉」而不是「没配」——不能被默认值或 settings 盖掉。
func TestLoadConfigFromUCIZeroIsExplicit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lightcat_redial")
	if err := os.WriteFile(path, []byte("config lightcat_redial 'config'\n\toption enabled '0'\n\toption ntfy_on_fail '0'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u, ok := LoadConfigFromUCI(path)
	if !ok {
		t.Fatal("应当解析成功")
	}
	if u.Config.Enabled {
		t.Error("enabled '0' 必须是 false")
	}
	if u.Config.NtfyOnFail {
		t.Error("ntfy_on_fail '0' 必须是 false")
	}
}

func TestSplitUCIFields(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{`option wan_name '2_INTERNET_R_VID_3961'`, []string{"option", "wan_name", "2_INTERNET_R_VID_3961"}},
		{`option cron_time "30 4 * * 1-5"`, []string{"option", "cron_time", "30 4 * * 1-5"}},
		{`config lightcat_redial 'config'`, []string{"config", "lightcat_redial", "config"}},
		{`  option  ntfy_server  'https://ntfy.sh'  `, []string{"option", "ntfy_server", "https://ntfy.sh"}},
	}
	for _, c := range cases {
		got := splitUCIFields(c.line)
		if len(got) != len(c.want) {
			t.Errorf("splitUCIFields(%q) = %#v", c.line, got)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("splitUCIFields(%q)[%d] = %q, want %q", c.line, i, got[i], c.want[i])
			}
		}
	}
}
