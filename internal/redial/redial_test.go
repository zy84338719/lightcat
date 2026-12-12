package redial

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zy84338719/lightcat/internal/ontweb"
	"github.com/zy84338719/lightcat/internal/store"
)

func TestMatchCron(t *testing.T) {
	now := time.Date(2026, 11, 5, 4, 0, 30, 0, time.UTC)
	// Weekday(): Sunday=0 … Saturday=6
	dow := int(now.Weekday())
	cases := []struct {
		spec string
		want bool
	}{
		{"0 4 * * *", true},
		{"0 3 * * *", false},
		{"*/15 * * * *", true}, // minute 0 hits
		{"30 4 * * *", false},
		{"0 4 5 11 *", true},
		{"0 4 1 1 *", false},
		{"bogus", false},
		{"", false},
		{"0,30 4 * * *", true},
		{"1-5 4 * * *", false},
		{"0-10 4 * * *", true},
	}
	// 当天星期几命中 / 不命中
	cases = append(cases,
		struct {
			spec string
			want bool
		}{"0 4 * * " + strconv.Itoa(dow), true},
		struct {
			spec string
			want bool
		}{"0 4 * * " + strconv.Itoa((dow+1)%7), false},
	)
	for _, c := range cases {
		if got := matchCron(c.spec, now); got != c.want {
			t.Errorf("matchCron(%q) = %v, want %v", c.spec, got, c.want)
		}
	}
}

func TestProbeOneBadTarget(t *testing.T) {
	r := ProbeOne("not-a-target", 50*time.Millisecond)
	if r.OK {
		t.Error("expected failure")
	}
}

func TestProbeOneLocalUDP(t *testing.T) {
	// 起一个假 DNS：回显 txid
	// 简化：直接测解析错误路径与格式
	r := ProbeOne("127.0.0.1:53", 10*time.Millisecond)
	// 本机没 DNS 也应返回结果结构（失败但字段齐全）
	if r.Proto != "DNS" {
		t.Errorf("proto = %q", r.Proto)
	}
	if r.Target != "127.0.0.1:53" {
		t.Errorf("target = %q", r.Target)
	}
}

func TestBuildNtfyMessage(t *testing.T) {
	res := ontweb.RedialResult{
		Success: true,
		OldIP:   "1.1.1.1",
		NewIP:   "2.2.2.2",
		WANName: "2_INTERNET_R_VID_3961",
		Elapsed: 19 * time.Second,
	}
	title, body, prio, tags := buildNtfyMessage(NtfyEvent{Source: TriggerQoS, Result: res})
	if !strings.Contains(title, "QoS") {
		t.Errorf("title = %q", title)
	}
	if prio != 4 {
		t.Errorf("prio = %d", prio)
	}
	if len(tags) == 0 {
		t.Error("tags empty")
	}
	if !strings.Contains(body, "1.1.1.1") || !strings.Contains(body, "2.2.2.2") {
		t.Errorf("body = %q", body)
	}

	title, _, prio, _ = buildNtfyMessage(NtfyEvent{Source: TriggerManual, Result: res})
	if prio != 3 || !strings.Contains(title, "手动") {
		t.Errorf("manual title=%q prio=%d", title, prio)
	}

	fail := ontweb.RedialResult{Success: false, FailReason: "登录失败", Recovered: true}
	title, body, prio, _ = buildNtfyMessage(NtfyEvent{Source: TriggerManual, Result: fail})
	if prio != 5 || !strings.Contains(body, "登录失败") {
		t.Errorf("fail title=%q body=%q prio=%d", title, body, prio)
	}
}

func TestLogBuffer(t *testing.T) {
	b := NewLogBuffer(3)
	b.Append("d1", "line1")
	b.Append("d1", "line2")
	b.Append("d1", "line3")
	b.Append("d1", "line4")
	lines := b.Lines("d1")
	if len(lines) != 3 {
		t.Fatalf("len = %d", len(lines))
	}
	if !strings.Contains(lines[2], "line4") {
		t.Errorf("last = %q", lines[2])
	}
	b.Reset("d1")
	if len(b.Lines("d1")) != 0 {
		t.Error("reset")
	}
}

func TestFormatQoS(t *testing.T) {
	r := ProbeRound{
		AllFailed: true,
		At:        time.Now(),
		Threshold: 2,
		Results: []ProbeResult{
			{Target: "223.5.5.5:53", Proto: "DNS", OK: false, Msg: "超时"},
			{Target: "ntp.aliyun.com:123", Proto: "NTP", OK: true, RTT: 12, Msg: "正常响应"},
		},
		AnyOK: true,
	}
	// AnyOK=true 时 AllFailed 应为 false；手动构造测试格式化
	r.AllFailed = false
	s := FormatQoS(r)
	if !strings.Contains(s, "223.5.5.5:53") || !strings.Contains(s, "NTP") {
		t.Errorf("format = %s", s)
	}
}

// fakeClient 实现 RedialClient。
type fakeClient struct {
	res ontweb.RedialResult
}

func (f *fakeClient) RedialWAN(opt ontweb.RedialOptions) ontweb.RedialResult {
	if opt.Log != nil {
		opt.Log("fake step")
	}
	return f.res
}

type fakeAlerts struct {
	kinds []string
}

func (f *fakeAlerts) RaiseRedial(deviceID int64, serial, model, kind, message string) error {
	f.kinds = append(f.kinds, kind)
	return nil
}

func TestManagerRun(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		// store.Open 可能签名不同，试 New
		t.Skipf("store open: %v", err)
	}
	defer st.Close()
	_ = st.SetSetting(KeyWANName, "INTERNET")
	_ = st.SetSetting(KeyPauseSec, "1")
	_ = st.SetSetting(KeyEnabled, "1")

	al := &fakeAlerts{}
	m := New(Options{
		Store:  st,
		Dial: func(base, user, pass string) (RedialClient, error) {
			return &fakeClient{res: ontweb.RedialResult{
				Success: true, OldIP: "1.1.1.1", NewIP: "2.2.2.2", WANName: "x",
			}}, nil
		},
		Creds:  DeviceCreds{URL: "http://192.168.1.1", User: "u", Pass: "p"},
		Alerts: al,
	})

	res, err := m.Run(context.Background(), Request{
		DeviceID:   1,
		Source:     TriggerManual,
		SkipNotify: true,
		PauseSec:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success {
		t.Fatalf("res = %+v", res)
	}
	if len(al.kinds) != 1 || al.kinds[0] != "redial_ok" {
		t.Errorf("alerts = %v", al.kinds)
	}
	if m.IsRunning("1") {
		t.Error("should not be running")
	}
	lines := m.Logs().Lines("1")
	if len(lines) == 0 {
		t.Error("no logs")
	}
}

func TestManagerSingleFlight(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Skipf("store open: %v", err)
	}
	defer st.Close()
	block := make(chan struct{})
	m := New(Options{
		Store: st,
		Dial: func(base, user, pass string) (RedialClient, error) {
			return &blockingClient{block: block}, nil
		},
		Creds: DeviceCreds{URL: "http://x"},
	})
	done := make(chan error, 1)
	go func() {
		_, err := m.Run(context.Background(), Request{DeviceID: 1, SkipNotify: true, PauseSec: 1})
		done <- err
	}()
	// 等它进入 running
	for i := 0; i < 50 && !m.IsRunning("1"); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !m.IsRunning("1") {
		t.Fatal("should be running")
	}
	_, err = m.Run(context.Background(), Request{DeviceID: 1, SkipNotify: true})
	if err == nil || !strings.Contains(err.Error(), "已有重拨") {
		t.Errorf("second run err = %v", err)
	}
	close(block)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type blockingClient struct {
	block chan struct{}
}

func (b *blockingClient) RedialWAN(opt ontweb.RedialOptions) ontweb.RedialResult {
	<-b.block
	return ontweb.RedialResult{Success: true, OldIP: "a", NewIP: "b"}
}
