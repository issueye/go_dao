package app

import "testing"

func TestFilterPaletteCommands(t *testing.T) {
	cmds := []paletteCommand{
		{title: "打开概览", keywords: "overview"},
		{title: "启动实例 web", keywords: "start qidong web"},
		{title: "停止实例 web", keywords: "stop tingzhi web"},
		{title: "连接终端 db", keywords: "terminal zhongduan db"},
	}
	if got := filterPaletteCommands(cmds, ""); len(got) != 4 {
		t.Fatalf("empty query = %d", len(got))
	}
	if got := filterPaletteCommands(cmds, "web"); len(got) != 2 || got[0].title != "启动实例 web" {
		t.Fatalf("web = %+v", got)
	}
	if got := filterPaletteCommands(cmds, "qidong"); len(got) != 1 {
		t.Fatalf("pinyin = %+v", got)
	}
	if got := filterPaletteCommands(cmds, "终端"); len(got) != 1 || got[0].title != "连接终端 db" {
		t.Fatalf("chinese = %+v", got)
	}
	if got := filterPaletteCommands(cmds, "zzz"); len(got) != 0 {
		t.Fatalf("no match = %+v", got)
	}
	// Subsequence: q d matches qidong keywords.
	if got := filterPaletteCommands(cmds, "qd"); len(got) == 0 {
		t.Fatal("subsequence should match")
	}
}
