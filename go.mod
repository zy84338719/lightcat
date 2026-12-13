module github.com/zy84338719/lightcat

go 1.27

toolchain go1.27.4

require (
	github.com/cloudwego/hertz v0.10.6
	github.com/google/uuid v1.6.0
	github.com/oekit/concurrency v0.51.0
	github.com/oekit/core v0.23.1
	github.com/oekit/hertz v0.19.3
	github.com/oekit/middleware v0.31.0
	github.com/oekit/pkg v0.82.0
	github.com/oekit/tracing v0.7.0
	modernc.org/sqlite v1.59.0
)

require (
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/bytedance/gopkg v0.1.4 // indirect
	github.com/bytedance/sonic v1.15.4 // indirect
	github.com/bytedance/sonic/loader v0.5.2 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cloudwego/base64x v0.1.7 // indirect
	github.com/cloudwego/gopkg v0.2.1 // indirect
	github.com/cloudwego/netpoll v0.7.5 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/hertz-contrib/requestid v1.1.0 // indirect
	github.com/klauspost/cpuid/v2 v2.4.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/ncruces/go-strftime v1.0.0 // indirect
	github.com/oekit/authx v0.19.1 // indirect
	github.com/oekit/bootstrap v0.9.1 // indirect
	github.com/oekit/core/transport/hertzbridge v0.1.2 // indirect
	github.com/oekit/logx v0.15.1 // indirect
	github.com/oekit/metrics v0.4.4 // indirect
	github.com/oekit/registry v0.11.5 // indirect
	github.com/prometheus/client_golang v1.25.0 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.72.0 // indirect
	github.com/prometheus/procfs v0.22.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/tidwall/gjson v1.18.0 // indirect
	github.com/tidwall/match v1.1.1 // indirect
	github.com/tidwall/pretty v1.2.0 // indirect
	github.com/twitchyliquid64/golang-asm v0.15.1 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	golang.org/x/arch v0.14.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.52.1-0.20261106145633-d407941a339a // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	modernc.org/libc v1.75.7 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

// hertz-contrib/requestid v1.1.0 每请求写包级变量 headerXRequestID（并发 DATA RACE），
// 上游停更未修。本地补丁：写入挪到构造期，行为不变。上游出修复版即可撤掉。
replace github.com/hertz-contrib/requestid => ./third_party/requestid
