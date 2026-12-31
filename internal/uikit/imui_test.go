package uikit

import (
	"testing"
	"time"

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

// 回归 P0-0b：显式 Key 的危险按钮在点击记录与消费重建之间树形变化
// （前面插入元素）时，点击仍只投递给原按钮，不串话到别的按钮。无 Key
// 时 seq 构建序键会错位到前一个按钮。真实场景中点击经 UI 线程异步
// 投递，ticker/状态变化可在重建前改变树形；这里直接 fireClicked 后
// 插入元素再重建来复刻。
func TestKeyedClickSurvivesShapeChange(t *testing.T) {
	ctx := NewContext(LightTheme())
	insertExtra := false
	counts := map[string]int{}
	view := ctx.View(func(c *Context) {
		Column(c).Fill().Children(func() {
			if insertExtra {
				extra := button(c, "插入项", ButtonSecondary).Key("extra")
				if extra.Clicked() {
					counts["extra"]++
				}
			}
			a := button(c, "删除 A", ButtonSecondary).Key("machine:delete:a")
			if a.Clicked() {
				counts["a"]++
			}
			b := button(c, "删除 B", ButtonSecondary).Key("machine:delete:b")
			if b.Clicked() {
				counts["b"]++
			}
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	tt.Frame()
	// 点击 B 已记录、尚未被重建消费时，B 之前插入了一个元素。
	insertExtra = true
	ctx.fireClicked("machine:delete:b")
	tt.Frame()
	tt.Frame()
	if counts["b"] != 1 || counts["a"] != 0 || counts["extra"] != 0 {
		t.Fatalf("counts=%v want only b=1", counts)
	}
}

// AlertDialog 的确认/取消按钮带显式 Key，确认删除类动作不按构建序投递。
func TestAlertDialogConfirmKeyed(t *testing.T) {
	ctx := NewContext(LightTheme())
	open := true
	result := DialogNone
	view := ctx.View(func(c *Context) {
		Column(c).Fill().Children(func() {
			// 确认框之前先放一个普通按钮，模拟结构变化的干扰项。
			other := button(c, "其他", ButtonSecondary)
			_ = other
			r := AlertDialog(c, &open, AlertDialogOptions{
				DialogOptions: DialogOptions{Label: "删除实例"},
				Title:         "删除 web？",
				Message:       "不可撤销。",
				ConfirmLabel:  "确认删除",
				CancelLabel:   "取消",
				Key:           "machine:delete-confirm:m1",
			})
			if r != DialogNone {
				result = r
			}
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if result != DialogConfirmed || open {
		t.Fatalf("result=%v open=%v want confirmed/closed", result, open)
	}
}

// Checkbox 点击切换不得被重建时的信号同步还原（新建对话框
// 「启用桌面」等勾选点不动的回归）。
func TestCheckboxToggle(t *testing.T) {
	ctx := NewContext(LightTheme())
	checked := false
	view := ctx.View(func(c *Context) {
		Column(c).Children(func() {
			Checkbox(c, &checked, "启用桌面")
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("启用桌面"); err != nil {
		t.Fatal(err)
	}
	ctx.Invalidate()
	tt.Frame()
	if !checked {
		t.Fatal("checked=false after click, want true")
	}
	if err := tt.Click("启用桌面"); err != nil {
		t.Fatal(err)
	}
	ctx.Invalidate()
	tt.Frame()
	if checked {
		t.Fatal("checked=true after second click, want false")
	}
}

// 对话框控件不得溢出原生 panel：旧 Dialog 丢弃 panel、自建
// Column 设 Width(620)，内层宽于 panel 的 MaxWidth 导致溢出。
func TestDialogControlsDoNotOverflow(t *testing.T) {
	ctx := NewContext(LightTheme())
	open := true
	name := "linux-02"
	sel := 0
	view := ctx.View(func(c *Context) {
		Dialog(c, &open, DialogOptions{Label: "新建 Linux"}, func(panel Element) {
			panel.Width(620).Padding(24).Gap(13)
			Column(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
				Text(c, "实例名称")
				TextBox(c, &name, TextBoxOptions{}).Label("实例名称")
			})
			Row(c).FillWidth().Gap(12).Children(func() {
				Column(c).Grow(1).MinWidth(0).Children(func() {
					s := Select(c, &sel)
					s.Trigger.Label("内存").FillWidth()
					s.Trigger.Children(func() { Text(c, "512 MB") })
					s.Popup(func(pop Element) {
						s.Item(0).Children(func() { Text(c, "512 MB") })
						s.Item(1).Children(func() { Text(c, "1024 MB") })
					})
				})
				Column(c).Grow(1).MinWidth(0).Children(func() {
					TextBox(c, &name, TextBoxOptions{}).Label("别名")
				})
			})
		})
	})
	tt := ui.NewTester(view, 1140, 820)
	defer tt.Close()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	// panel 620 居中：260..880，padding 24 后内容右界 856。
	for _, label := range []string{"实例名称", "内存", "别名"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%s not found", label)
		}
		if r.X < 284-1 || r.X+r.W > 856+1 {
			t.Fatalf("%s rect %+v overflows dialog content 284..856", label, r)
		}
	}
}

// 真下拉：点击触发器打开选项，点选后值回写且 Changed 触发。
func TestSelectDropdown(t *testing.T) {
	ctx := NewContext(LightTheme())
	sel := 0
	changed := 0
	labels := []string{"512 MB", "1024 MB", "2048 MB"}
	view := ctx.View(func(c *Context) {
		Column(c).Padding(24).Gap(8).Children(func() {
			s := Select(c, &sel)
			s.Trigger.Label("内存").FillWidth()
			s.Trigger.Children(func() { Text(c, labels[sel]).SingleLine() })
			s.Popup(func(pop Element) {
				for i, l := range labels {
					lbl := l
					s.Item(i).Children(func() { Text(c, lbl).SingleLine() })
				}
			})
			if s.Trigger.Changed() {
				changed++
			}
		})
	})
	tt := ui.NewTester(view, 800, 600)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("512 MB"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("2048 MB") {
		t.Fatalf("options not open: %q", tt.Texts())
	}
	if err := tt.Click("2048 MB"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ctx.Invalidate()
	tt.Frame()
	if sel != 2 {
		t.Fatalf("sel=%d want 2", sel)
	}
	if changed == 0 {
		t.Fatal("Changed never fired")
	}
}
