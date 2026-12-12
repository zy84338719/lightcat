package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/zy84338719/lightcat/internal/store"
)

func TestWanVLANInName(t *testing.T) {
	cases := []struct {
		name string
		vlan int
		want string
	}{
		{"1_INTERNET_R_VID_41", 41, "1_INTERNET_R_VID_41"},
		{"1_INTERNET_R_VID_41", 100, "1_INTERNET_R_VID_100"},
		{"1_INTERNET_R_VID_", 0, "1_INTERNET_R_VID_"},
		{"1_INTERNET_R_VID_", 7, "1_INTERNET_R_VID_7"},
		{"custom_name", 5, "custom_name"}, // 不符合格式就不动
	}
	for _, c := range cases {
		if got := wanVLANInName(c.name, c.vlan); got != c.want {
			t.Errorf("wanVLANInName(%q,%d)=%q want %q", c.name, c.vlan, got, c.want)
		}
	}
}

func TestWanFormAndSave(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wanedit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, _, err := st.UpsertDevice(&store.Device{
		OUI: "AABBCC", ProductClass: "V271", SerialNumber: "WAN1",
		DataModelRoot: "InternetGatewayDevice.",
	})
	if err != nil {
		t.Fatal(err)
	}
	prefix := "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANIPConnection.1."
	params := []store.Param{
		{Name: prefix + "Name", Value: "1_INTERNET_R_VID_41", Writable: true, ValueType: "string"},
		{Name: prefix + "Enable", Value: "1", Writable: true, ValueType: "boolean"},
		{Name: prefix + "X_HW_VLAN", Value: "41", Writable: true, ValueType: "unsignedInt"},
		{Name: prefix + "ConnectionType", Value: "IP_Routed", Writable: true, ValueType: "string"},
		{Name: prefix + "ConnectionStatus", Value: "Connected"},
		{Name: prefix + "NATEnabled", Value: "1", Writable: true, ValueType: "boolean"},
	}
	if err := st.UpsertParams(id, params, "test"); err != nil {
		t.Fatal(err)
	}

	links, ok := WanOverview(params)
	if !ok || len(links) != 1 {
		t.Fatalf("WanOverview = %+v ok=%v", links, ok)
	}
	form := WanForm(links[0], params)
	if len(form) < 3 {
		t.Fatalf("WanForm fields = %d", len(form))
	}
	byKey := map[string]WanFormField{}
	for _, f := range form {
		byKey[f.Key] = f
	}
	if nf, ok := byKey["name"]; !ok || nf.Value != "1_INTERNET_R_VID_41" {
		t.Errorf("name field = %+v", byKey["name"])
	}

	// 保存：只改 VLAN，应联动改连接名
	ctrl := &stubCtrl{}
	mux := http.NewServeMux()
	if _, err := Register(mux, st, ctrl, Options{}); err != nil {
		t.Fatal(err)
	}
	formVals := url.Values{
		"conn_0":          {"1"},
		"h_c0_vlan":       {"1"},
		"c0_vlan":         {"100"},
		"h_c0_name":       {"1"},
		"c0_name":         {"1_INTERNET_R_VID_41"},
		"h_c0_enable":     {"1"},
		"c0_enable":       {"1"},
		"h_c0_nat":        {"1"},
		"c0_nat":          {"1"},
		"h_c0_conn_type":  {"1"},
		"c0_conn_type":    {"IP_Routed"},
	}
	req := httptest.NewRequest(http.MethodPost, "/devices/"+strconv.FormatInt(id, 10)+"/wan",
		strings.NewReader(formVals.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", w.Code)
	}
	if len(ctrl.sets) == 0 {
		t.Fatal("should have queued params")
	}
	sawVLAN, sawName := false, false
	for _, p := range ctrl.sets {
		if strings.HasSuffix(p.Name, "X_HW_VLAN") && p.Value == "100" {
			sawVLAN = true
		}
		if strings.HasSuffix(p.Name, ".Name") && p.Value == "1_INTERNET_R_VID_100" {
			sawName = true
		}
	}
	if !sawVLAN {
		t.Errorf("missing VLAN write: %+v", ctrl.sets)
	}
	if !sawName {
		t.Errorf("missing auto-synced name write: %+v", ctrl.sets)
	}
}
