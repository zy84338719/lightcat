package redial

import (
	"strings"
	"testing"
	"time"

	"github.com/zy84338719/lightcat/internal/ontweb"
	"github.com/zy84338719/lightcat/internal/store"
)

type fakeStatusClient struct {
	res ontweb.WANQueryResult
	err error
}

func (f *fakeStatusClient) QueryWAN(nameSubstr string) (ontweb.WANQueryResult, error) {
	if f.err != nil {
		return ontweb.WANQueryResult{}, f.err
	}
	return f.res, nil
}

func (f *fakeStatusClient) CloseSession() error { return nil }

func TestQueryStatusDisabled(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Skip(err)
	}
	defer st.Close()
	m := New(Options{Store: st})
	s := m.QueryStatus(true)
	if s.Enabled || s.Status != "未启用" {
		t.Errorf("status = %+v", s)
	}
}

func TestQueryStatusCached(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Skip(err)
	}
	defer st.Close()
	_ = st.SetSetting(KeyEnabled, "1")
	_ = st.SetSetting(KeyWANName, "INTERNET")
	calls := 0
	m := New(Options{
		Store: st,
		Creds: DeviceCreds{URL: "http://x", User: "u", Pass: "p"},
	})
	m.dialWAN = func(base, user, pass string) (StatusClient, error) {
		calls++
		return &fakeStatusClient{res: ontweb.WANQueryResult{
			Domain: "d1", Name: "2_INTERNET_R_VID_3961",
			Status: "Connected", Trigger: "AlwaysOn", IP: "1.2.3.4",
		}}, nil
	}
	s1 := m.QueryStatus(false)
	if s1.IP != "1.2.3.4" || s1.Status != "已连接" || s1.Trigger != "自动拨号" {
		t.Fatalf("s1 = %+v", s1)
	}
	s2 := m.QueryStatus(false) // 应命中 5s 缓存
	if calls != 1 {
		t.Errorf("cache miss: calls = %d", calls)
	}
	if s2.IP != "1.2.3.4" {
		t.Errorf("s2 = %+v", s2)
	}
	s3 := m.QueryStatus(true) // force
	if calls != 2 {
		t.Errorf("force should refetch: calls = %d", calls)
	}
	_ = s3
}

func TestQoSLogPersist(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Skip(err)
	}
	defer st.Close()
	m := New(Options{Store: st})
	m.AppendQoSLog("trigger", "连续 2 次全不通")
	m.AppendQoSLog("success", "1.1.1.1 → 2.2.2.2")
	ev := m.QoSLog()
	if len(ev) != 2 {
		t.Fatalf("len = %d", len(ev))
	}
	if ev[0].Kind != "trigger" || !strings.Contains(ev[1].Message, "2.2.2.2") {
		t.Errorf("ev = %+v", ev)
	}
	text := FormatQoSLog(ev)
	if !strings.Contains(text, "trigger") || !strings.Contains(text, "success") {
		t.Errorf("text = %s", text)
	}
	// 重新打开应能从库里恢复
	m2 := New(Options{Store: st})
	if len(m2.QoSLog()) != 2 {
		t.Errorf("reload = %+v", m2.QoSLog())
	}
	m.ClearQoSLog()
	if len(m.QoSLog()) != 0 {
		t.Error("clear")
	}
}

func TestMatchCronMore(t *testing.T) {
	now := time.Date(2026, 1, 1, 4, 0, 0, 0, time.UTC)
	if !matchCron("0 */2 * * *", now) { // hour 4 hits */2
		t.Error("*/2 hour")
	}
	if matchCron("0 */3 * * *", now) { // hour 4 does not hit */3 (0,3,6…)
		t.Error("*/3 hour should miss")
	}
	if !matchCron("0 0-10 * * *", now) {
		t.Error("range")
	}
}

func TestFormatQoSLogEmpty(t *testing.T) {
	s := FormatQoSLog(nil)
	if !strings.Contains(s, "暂无") {
		t.Errorf("empty = %q", s)
	}
}

func TestLoadConfigCached(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Skip(err)
	}
	defer st.Close()
	_ = st.SetSetting(KeyWANName, "A")
	m := New(Options{Store: st, Dial: func(base, user, pass string) (RedialClient, error) {
		return &fakeClient{}, nil
	}})
	m.cfgTTL = 50 * time.Millisecond
	c1 := m.LoadConfigCached()
	if c1.WANName != "A" {
		t.Fatalf("c1 = %+v", c1)
	}
	// 改库后缓存未失效，仍读旧值
	_ = st.SetSetting(KeyWANName, "B")
	if m.LoadConfigCached().WANName != "A" {
		t.Error("cache should hold")
	}
	m.InvalidateConfig()
	if m.LoadConfigCached().WANName != "B" {
		t.Error("invalidate should reload")
	}
	// TTL 过期后自动重读
	_ = st.SetSetting(KeyWANName, "C")
	time.Sleep(60 * time.Millisecond)
	if m.LoadConfigCached().WANName != "C" {
		t.Error("ttl expiry should reload")
	}
}
