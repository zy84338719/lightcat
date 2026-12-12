package ontweb

import "testing"

func TestSniffFirmware(t *testing.T) {
	// 文件名带版本
	got := SniffFirmware([]byte("xxxx"), "V271-20_V5R023C10S326.bin")
	if got.Version != "V5R023C10S326" {
		t.Errorf("version = %q", got.Version)
	}
	if got.Model != "V271-20" {
		t.Errorf("model = %q", got.Model)
	}

	// 头里找
	data := append([]byte{0, 0, 0, 0}, []byte("... HUAWEI ONT V5R023C10S123 HN8145X6 ...")...)
	got = SniffFirmware(data, "fw.bin")
	if got.Version != "V5R023C10S123" {
		t.Errorf("head version = %q", got.Version)
	}
	if got.Model != "HN8145X6" {
		t.Errorf("head model = %q", got.Model)
	}
	if got.Family != "huawei" {
		t.Errorf("family = %q", got.Family)
	}

	// ELF 不算华为包
	elf := []byte{0x7f, 'E', 'L', 'F', 0, 0, 0, 0}
	if got := SniffFirmware(elf, "x"); got.Family != "linux-image" {
		t.Errorf("elf family = %q", got.Family)
	}

	// 空数据不编造
	empty := SniffFirmware(nil, "a.bin")
	if empty.Version != "" || empty.Model != "" {
		t.Errorf("empty should be blank: %+v", empty)
	}
}
