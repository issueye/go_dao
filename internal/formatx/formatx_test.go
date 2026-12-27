package formatx

import (
	"errors"
	"testing"
	"time"
)

func TestFormatx(t *testing.T) {
	if Bytes(512) != "512 B" || Bytes(2048) != "2.0 KB" || Bytes(3<<20) != "3.0 MB" {
		t.Fatal("Bytes wrong")
	}
	if Uptime(90*time.Second) != "1 分钟" || Boot(250*time.Millisecond) != "250 ms" {
		t.Fatal("duration wrong")
	}
	if ShortErr(errors.New("abcdef"), 3) != "abc…" || OneLine(" a  b ", 10) != "a b" {
		t.Fatal("text wrong")
	}
	if JITLabel("no") != "解释执行" || JITLabel("") != "自动加速" {
		t.Fatal("jit wrong")
	}
}
