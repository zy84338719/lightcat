package ontweb

import (
	"strings"
	"testing"
	"time"
)

func TestParseWanList(t *testing.T) {
	page := `
	<script>
	new WanPPP("InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.1.","ppp","IP_Bridged","AlwaysOn","Up","Connected","1","1","2_INTERNET_R_VID_3961","user","x","","","","114.254.34.62");
	new WanPPP("InternetGatewayDevice.WANDevice.1.WANConnectionDevice.2.WANPPPConnection.1.","ppp","IP_Bridged","Manual","Down","Disconnected","1","1","3_IPTV_R_VID_3962","user","x","","","","0.0.0.0");
	</script>`
	rows := parseWanList(page)
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}
	if rows[0].Name != "2_INTERNET_R_VID_3961" {
		t.Errorf("name = %q", rows[0].Name)
	}
	if rows[0].Trigger != TriggerAlwaysOn {
		t.Errorf("trigger = %q", rows[0].Trigger)
	}
	if rows[0].Status != StatusConnected {
		t.Errorf("status = %q", rows[0].Status)
	}
	if rows[0].IP != "114.254.34.62" {
		t.Errorf("ip = %q", rows[0].IP)
	}
	if rows[0].Domain == "" {
		t.Error("domain empty")
	}
	if rows[1].Trigger != TriggerManual {
		t.Errorf("row1 trigger = %q", rows[1].Trigger)
	}
}

func TestParseWanListHexEscape(t *testing.T) {
	// 名称里带 \xNN 转义（如 \x5f = _）
	page := `new WanPPP("dom","ppp","x","AlwaysOn","Up","Connected","1","1","2\x5fINTERNET\x5fR","u","x","","","","1.2.3.4");`
	rows := parseWanList(page)
	if len(rows) != 1 {
		t.Fatalf("want 1, got %d", len(rows))
	}
	if rows[0].Name != "2_INTERNET_R" {
		t.Errorf("name = %q", rows[0].Name)
	}
}

func TestFindWAN(t *testing.T) {
	list := []WanConn{
		{Name: "2_INTERNET_R_VID_3961", Domain: "d1"},
		{Name: "3_IPTV_R_VID_3962", Domain: "d2"},
	}
	got := FindWAN(list, "internet_r")
	if got == nil || got.Domain != "d1" {
		t.Fatalf("FindWAN = %+v", got)
	}
	if FindWAN(list, "nope") != nil {
		t.Error("expected nil")
	}
	// 空子串 = 第一条
	if got := FindWAN(list, ""); got == nil || got.Domain != "d1" {
		t.Errorf("empty substr = %+v", got)
	}
}

func TestSplitWanArgsQuotedComma(t *testing.T) {
	args := splitWanArgs(`"a,b","c","AlwaysOn"`)
	if len(args) != 3 {
		t.Fatalf("len = %d, args = %#v", len(args), args)
	}
	if args[0] != "a,b" {
		t.Errorf("args[0] = %q", args[0])
	}
}

func TestFormatStatus(t *testing.T) {
	if FormatWanStatus(StatusConnected) != "已连接" {
		t.Error("connected")
	}
	if FormatTrigger(TriggerAlwaysOn) != "自动拨号" {
		t.Error("alwayson")
	}
}

func TestRedialWANWithPause1(t *testing.T) {
	srv := newFakeModem(t)
	defer srv.Close()
	c, err := New(srv.URL, "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	res := c.RedialWAN(RedialOptions{
		WANName:      "INTERNET",
		PauseSeconds: 1,
		WaitAttempts: 5,
		WaitInterval: 5 * time.Millisecond,
		Log:          func(string) {},
	})
	if !res.Success {
		t.Fatalf("redial failed: %s", res.FailReason)
	}
	if res.OldIP != "114.254.34.62" {
		t.Errorf("old ip = %q", res.OldIP)
	}
	if res.NewIP != "114.254.37.208" {
		t.Errorf("new ip = %q", res.NewIP)
	}
	// 假光猫记录了 Manual + AlwaysOn
	if !sawTrigger(srv, "Manual") || !sawTrigger(srv, "AlwaysOn") {
		t.Errorf("triggers = %v", srv.triggers)
	}
}

func TestRedialWANMissingWAN(t *testing.T) {
	srv := newFakeModem(t)
	defer srv.Close()
	c, _ := New(srv.URL, "user", "pass")
	res := c.RedialWAN(RedialOptions{
		WANName:      "NO_SUCH_WAN",
		PauseSeconds: 1,
		WaitAttempts: 1,
		WaitInterval: time.Millisecond,
	})
	if res.Success {
		t.Fatal("expected failure")
	}
	if !strings.Contains(res.FailReason, "未找到") {
		t.Errorf("fail reason = %q", res.FailReason)
	}
}

func TestParseInt(t *testing.T) {
	if ParseInt("42", 3) != 42 {
		t.Error("42")
	}
	if ParseInt("", 3) != 3 {
		t.Error("default")
	}
	if ParseInt("abc", 3) != 3 {
		t.Error("bad")
	}
	if ParseInt("-1", 3) != 3 {
		t.Error("negative")
	}
}
