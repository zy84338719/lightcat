package ontweb

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// fakeModem 是重拨测试用的假光猫：复现 V271-20 的登录/WAN/切换/logout 握手。
type fakeModem struct {
	*httptest.Server
	mu       sync.Mutex
	loggedIn bool
	triggers []string
	// redialCount 控制切 AlwaysOn 后 WAN 状态：第 N 次查列表返回新 IP
	wanQueries int
}

func sawTrigger(m *fakeModem, want string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.triggers {
		if t == want {
			return true
		}
	}
	return false
}

func newFakeModem(t *testing.T) *fakeModem {
	t.Helper()
	fm := &fakeModem{}
	mux := http.NewServeMux()

	mux.HandleFunc("/asp/GetRandCount.asp", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("\ufeff" + "abc123def456"))
	})
	mux.HandleFunc("/login.cgi", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.FormValue("UserName") != "user" {
			http.Error(w, "bad", 401)
			return
		}
		fm.mu.Lock()
		fm.loggedIn = true
		fm.mu.Unlock()
		w.Header().Set("Set-Cookie", "CookieHttp=1; path=/")
		w.Write([]byte(`<html>top.location.replace("index.asp");</html>`))
	})
	mux.HandleFunc("/html/ssmp/common/GetRandToken.asp", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("deadbeefcafebabe"))
	})
	mux.HandleFunc("/logout.cgi", func(w http.ResponseWriter, r *http.Request) {
		fm.mu.Lock()
		fm.loggedIn = false
		fm.mu.Unlock()
		w.WriteHeader(200)
	})
	mux.HandleFunc("/html/bbsp/wan/wan.asp", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<input id="hwonttoken" value="aabbccdd11223344">`))
	})
	mux.HandleFunc("/html/bbsp/common/getwanlist.asp", func(w http.ResponseWriter, r *http.Request) {
		fm.mu.Lock()
		fm.wanQueries++
		q := fm.wanQueries
		fm.mu.Unlock()
		ip := "114.254.34.62"
		status := "Connected"
		trigger := "AlwaysOn"
		// 切过 Manual 后第一次查：Disconnected/Manual
		if sawTrigger(fm, "Manual") && !sawTrigger(fm, "AlwaysOn") {
			ip = "0.0.0.0"
			status = "Disconnected"
			trigger = "Manual"
		}
		// 切回 AlwaysOn 后：Connecting → Connected+新IP
		if sawTrigger(fm, "Manual") && sawTrigger(fm, "AlwaysOn") {
			trigger = "AlwaysOn"
			if q%2 == 0 {
				ip = "114.254.37.208"
				status = "Connected"
			} else {
				ip = "0.0.0.0"
				status = "Connecting"
			}
		}
		fmt.Fprintf(w, `new WanPPP("InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.1.","ppp","IP_Bridged","%s","Up","%s","1","1","2_INTERNET_R_VID_3961","user","x","","","","%s");`,
			trigger, status, ip)
	})
	mux.HandleFunc("/complex.cgi", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		v := r.FormValue("y.ConnectionTrigger")
		fm.mu.Lock()
		fm.triggers = append(fm.triggers, v)
		fm.mu.Unlock()
		w.WriteHeader(200)
		w.Write([]byte("ok"))
	})

	fm.Server = httptest.NewServer(mux)
	return fm
}
