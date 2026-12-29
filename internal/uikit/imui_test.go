package uikit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 复刻旧视图模式：逐帧构建 + Clicked() 轮询。
func TestImmediateModeClick(t *testing.T) {
	ctx := NewContext(LightTheme())
	count := 0
	view := ctx.View(func(c *Context) {
		tm := c.Theme()
		Column(c).Fill().Gap(tm.Space(3)).Padding(tm.Space(4)).Children(func() {
			Text(c, "概览").FontSize(20).FontWeight(600).TextColor(tm.Text)
			Row(c).FillWidth().AlignItems(Center).Gap(tm.Space(2)).Children(func() {
				btn := button(c, "新建 Linux", ButtonPrimary)
				if btn.Clicked() {
					count++
					c.Invalidate()
				}
				Text(c, "运行中").TextColor(tm.TextMuted)
			})
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	if !tt.HasText("概览") || !tt.HasText("新建 Linux") {
		t.Fatalf("missing texts: %q", tt.Texts())
	}
	if err := tt.Click("新建 Linux"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if count != 1 {
		t.Fatalf("count=%d want 1", count)
	}
}

func TestDialogsAndInputs(t *testing.T) {
	ctx := NewContext(LightTheme())
	open := false
	name := "x"
	sel := 0
	checked := true
	view := ctx.View(func(c *Context) {
		Column(c).Children(func() {
			TextBox(c, &name, TextBoxOptions{})
			Tabs(c, &sel, TabsUnderline, "甲", "乙")
			Checkbox(c, &checked, "启用")
			Dialog(c, &open, DialogOptions{}, func(panel Element) {
				panel.Children(func() { Text(c, "对话框") })
			})
			_ = c.Shortcut(Ctrl, KeyK)
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	tt.Frame()
}

func TestDialogLayout(t *testing.T) {
	ctx := NewContext(LightTheme())
	open := true
	view := ctx.View(func(c *Context) {
		Column(c).Fill().Children(func() { Text(c, "背景") })
		Dialog(c, &open, DialogOptions{Label: "新建"}, func(panel Element) {
			panel.Width(620).Padding(24).Gap(13)
			Text(c, "新建 Linux").FontSize(20)
			for i := 0; i < 8; i++ {
				name := "x"
				TextBox(c, &name, TextBoxOptions{}).Label("字段")
			}
			btn := button(c, "创建并启动", ButtonPrimary)
			_ = btn
		})
	})
	tt := ui.NewTester(view, 1140, 820)
	defer tt.Close()
	tt.Frame()
	r, ok := tt.Find("创建并启动")
	t.Logf("find=%v rect=%+v texts=%q", ok, r, tt.Texts())
	if err := tt.Click("创建并启动"); err != nil {
		t.Fatal(err)
	}
}

// 回归：点击处理在构建中途改状态、且不调用 Invalidate（旧 refresh 只重绘）时，
// 单次点击后界面必须已是新状态，不能要再点一次。
func TestSingleClickUpdatesUI(t *testing.T) {
	ctx := NewContext(LightTheme())
	running := false
	view := ctx.View(func(c *Context) {
		Column(c).Fill().Children(func() {
			label := "启动"
			if running {
				label = "停止"
			}
			btn := button(c, label, ButtonPrimary)
			if btn.Clicked() {
				running = !running // 不 Invalidate，复刻旧 refresh 只重绘
			}
			state := "已停止"
			if running {
				state = "运行中"
			}
			Text(c, state)
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("启动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !running {
		t.Fatal("single click did not run handler")
	}
	if !tt.HasText("停止") || !tt.HasText("运行中") {
		t.Fatalf("UI stale after single click: %q", tt.Texts())
	}
}
