package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zy84338719/lightcat/internal/ontweb"
	"github.com/zy84338719/lightcat/internal/redial"
	"github.com/zy84338719/lightcat/internal/store"
)

type stubRedialClient struct {
	res ontweb.RedialResult
}

func (c *stubRedialClient) RedialWAN(opt ontweb.RedialOptions) ontweb.RedialResult {
	if opt.Log != nil {
		opt.Log("[+] stub redial step")
	}
	return c.res
}

func newTestMux(t *testing.T, st *store.Store, mgr *redial.Manager) (*http.ServeMux, error) {
	t.Helper()
	mux := http.NewServeMux()
	_, err := Register(mux, st, &stubCtrl{}, Options{Redial: mgr})
	return mux, err
}

func TestHandleRedialAndLog(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "lightcat.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	id, _, err := st.UpsertDevice(&store.Device{
		OUI: "AABBCC", ProductClass: "V271-20", SerialNumber: "DEMO0123",
		UserAgent: "lightcat-ontweb",
	})
	if err != nil {
		t.Fatal(err)
	}

	_ = st.SetSetting(redial.KeyEnabled, "1")
	_ = st.SetSetting(redial.KeyWANName, "INTERNET")
	_ = st.SetSetting(redial.KeyPauseSec, "1")

	mgr := redial.New(redial.Options{
		Store: st,
		Dial: func(base, user, pass string) (redial.RedialClient, error) {
			return &stubRedialClient{res: ontweb.RedialResult{
				Success: true, OldIP: "1.1.1.1", NewIP: "2.2.2.2", WANName: "2_INTERNET_R_VID_3961",
			}}, nil
		},
		Creds: redial.DeviceCreds{URL: "http://192.168.1.1", User: "u", Pass: "p"},
	})

	mux, err := newTestMux(t, st, mgr)
	if err != nil {
		t.Fatal(err)
	}

	// 触发重拨
	form := url.Values{"wan": {"INTERNET"}, "pause": {"1"}}
	req := httptest.NewRequest(http.MethodPost, "/devices/"+strconv.FormatInt(id, 10)+"/redial",
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("redial status = %d", w.Code)
	}

	// 等后台写完日志（异步 goroutine，先有行再结束）
	devKey := strconv.FormatInt(id, 10)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(mgr.Logs().Lines(devKey)) > 0 && !mgr.IsRunning(devKey) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 日志端点
	req = httptest.NewRequest(http.MethodGet, "/devices/"+strconv.FormatInt(id, 10)+"/redial/log", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("log status = %d body=%s", w.Code, w.Body.String())
	}
	var payload struct {
		Lines   []string `json:"lines"`
		Running bool     `json:"running"`
		Enabled bool     `json:"enabled"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Enabled {
		t.Error("enabled should be true")
	}
	if payload.Running {
		t.Error("should have finished")
	}
	if len(payload.Lines) == 0 {
		t.Error("expected log lines")
	}

	// QoS 看板
	req = httptest.NewRequest(http.MethodGet, "/api/qos", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("qos status = %d", w.Code)
	}
}

func TestSaveRedialSettingsOnly(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "lightcat.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mux, err := newTestMux(t, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"redial_only":           {"1"},
		"redial_enabled":        {"1"},
		"redial_wan":            {"2_INTERNET"},
		"redial_pause_sec":      {"5"},
		"redial_cron_enabled":   {"1"},
		"redial_cron_spec":      {"0 4 * * *"},
		"redial_qos_enabled":    {"1"},
		"redial_ntfy_enabled":   {"1"},
		"redial_ntfy_server":    {"https://ntfy.sh"},
		"redial_ntfy_topic":     {"mytopic"},
		"redial_ntfy_on_manual": {"1"},
	}
	req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", w.Code)
	}
	cfg := redial.LoadConfig(st)
	if !cfg.Enabled || cfg.WANName != "2_INTERNET" || cfg.PauseSec != 5 {
		t.Errorf("cfg = %+v", cfg)
	}
	if !cfg.CronEnabled || cfg.CronSpec != "0 4 * * *" {
		t.Errorf("cron = %v %q", cfg.CronEnabled, cfg.CronSpec)
	}
	if !cfg.QoSEnabled || !cfg.NtfyEnabled || cfg.NtfyTopic != "mytopic" {
		t.Errorf("qos/ntfy = %+v", cfg)
	}
	if !cfg.NtfyOnManual {
		t.Error("NtfyOnManual")
	}
	// 未勾选的 checkbox 应为 false
	if cfg.NtfyOnFail {
		t.Error("NtfyOnFail should be false when unchecked")
	}
}

func TestVersionLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.5.4", "1.6.0", true},
		{"1.6.0", "1.5.4", false},
		{"1.6.0", "1.6.0", false},
		{"1.6.0", "2.0.0", true},
		{"v1.6.0", "1.6.1", true},
		{"1.6", "1.6.0", false},
	}
	for _, c := range cases {
		if got := versionLess(c.a, c.b); got != c.want {
			t.Errorf("versionLess(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestHandleQoSLogAndNtfy(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "lightcat.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := redial.New(redial.Options{Store: st})
	mgr.AppendQoSLog("trigger", "test event")
	mux, err := newTestMux(t, st, mgr)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/qos/log", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "test event") {
		t.Fatalf("qos log: %d %s", w.Code, w.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/qos/log/clear", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("clear: %d", w.Code)
	}
	// ntfy 未启用时测试按钮应报错
	req = httptest.NewRequest(http.MethodPost, "/settings/ntfy/test", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("ntfy test: %d %s", w.Code, w.Body.String())
	}
	// update check 至少能回 JSON
	req = httptest.NewRequest(http.MethodGet, "/api/update/check", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("update: %d", w.Code)
	}
}
