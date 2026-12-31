package app

import (
	"fmt"
	"strings"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

func (a *app) packagesBuildsTab(c *ui.Context) {
	t := c.Theme()
	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "Vesselfile 构建",
			"用一个类似 Dockerfile 的文本配方，在临时 Linux guest 中安装和复制文件，产出一个可反复使用的镜像。", nil)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, "v1：FROM、ARG、ENV、WORKDIR、RUN、COPY、USER、EXPOSE、CMD、ENTRYPOINT。").
					FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).Wrap()
				components.Text(c, "构建机无宿主挂载、无内部网络；外网默认关闭。CMD/ENTRYPOINT 会在用此镜像启动实例时自动执行。").
					FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
			})
			tplButton := a.secondaryButton(c, "构建桌面镜像模板", lucide.Hammer())
			if rec, stale := a.desktopTemplateRecord(); rec != nil && !stale {
				tplButton.Disabled(true)
			}
			if tplButton.Clicked() {
				a.buildDesktopTemplate()
			}
			newButton := a.primaryButton(c, "新建 Vesselfile", lucide.Plus())
			if newButton.Clicked() {
				a.openBuildDialog("")
			}
		})
	})

	if len(a.state.BuildRecipes) == 0 {
		emptyState(c, lucide.Hammer(), "还没有 Vesselfile 构建",
			"点「新建 Vesselfile」写一份 FROM/RUN/COPY 配方。成功构建的镜像可以像 OCI 镜像一样用来创建 Linux 实例。", nil)
		return
	}

	var action, actionID string
	for i := range a.state.BuildRecipes {
		recipe := &a.state.BuildRecipes[i]
		id := a.buildRecipeCard(c, recipe, &action, &actionID)
		_ = id
	}
	switch action {
	case "build":
		a.startBuild(actionID)
	case "edit":
		a.openBuildDialog(actionID)
	case "delete":
		a.deleteBuildRecipe(actionID)
	case "create":
		a.openCreateDialogFromBuild(actionID)
	case "log":
		if a.buildLogFor == actionID {
			a.buildLogFor = ""
		} else {
			a.buildLogFor = actionID
		}
		a.refresh()
	}
}

// buildRecipeCard draws one recipe and records a clicked action for the
// caller to run after the list is built. It returns the recipe ID for
// debugging-friendly call sites.
func (a *app) buildRecipeCard(c *ui.Context, r *core.BuildRecipe, action, actionID *string) string {
	t := c.Theme()
	busy := a.busy("vbuild:" + r.ID)
	record := a.latestBuildRecord(r.ID)
	plan, planErr := core.ParseVesselfile(r.Vesselfile)

	card := ui.Column(c).Key("build-card-"+r.ID).FillWidth().MinWidth(0).Gap(t.Space(2.5)).Padding(t.Space(3)).
		Radius(t.Radius*1.3).Background(t.Background).Border(1, t.Border)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(2.5)).Children(func() {
			a.iconTile(c, lucide.Hammer(), "accent", 38)
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(.8)).Children(func() {
				components.Text(c, r.Name).FontSize(paperPx(t, paperTextRow)).FontWeight(600).SingleLine()
				base := "?"
				steps := 0
				if planErr == nil {
					base, steps = plan.Base, len(plan.Instructions)
				}
				components.Text(c, fmt.Sprintf("FROM %s · %d 条指令 · 上下文 %s", base, steps,
					displayContext(r.ContextDir))).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
					TextColor(t.TextMuted).SingleLine()
				if record == nil {
					components.Text(c, "尚未构建").FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted)
				} else {
					status := "失败"
					detail := formatx.Timestamp(record.FinishedAt)
					if record.Status == "success" {
						status = "成功"
						detail += " · " + formatx.Bytes(record.ImageSize)
					}
					components.Text(c, "上次构建："+status+" · "+detail).
						FontSize(paperPx(t, paperTextMeta)).TextColor(t.TextMuted).SingleLine()
				}
			})
			if busy {
				components.Spinner(c, components.SpinnerRing).Size(16, 16).Label("正在构建 Vesselfile")
				components.Text(c, "构建中").FontSize(paperPx(t, paperTextLabel)).TextColor(t.Accent)
			} else {
				build := a.secondaryButton(c, "开始构建", lucide.Play())
				if build.Clicked() {
					*action, *actionID = "build", r.ID
				}
			}
			edit := iconButton(c, lucide.Pencil(), "编辑构建", false)
			edit.Disabled(busy)
			if edit.Clicked() {
				*action, *actionID = "edit", r.ID
			}
			del := iconButtonKeyed(c, "build:delete:"+r.ID, lucide.Trash(), "删除构建", false)
			del.Disabled(busy)
			if del.Clicked() {
				*action, *actionID = "delete", r.ID
			}
		})

		if busy {
			progress := a.buildProgress[r.ID]
			if progress != nil {
				components.Progress(c, -1).Label(progress.Message)
				if progress.Total > 0 {
					components.Text(c, fmt.Sprintf("步骤 %d/%d", progress.Step, progress.Total)).
						FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
				}
				if len(progress.Lines) > 0 {
					start := 0
					if len(progress.Lines) > 8 {
						start = len(progress.Lines) - 8
					}
					components.Text(c, strings.Join(progress.Lines[start:], "\n")).
						Font(paperMono).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Wrap()
				}
			}
		}

		if record != nil {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Wrap().Children(func() {
				if record.Status == "success" {
					create := a.secondaryButton(c, "用此构建创建实例", lucide.Container())
					create.Disabled(busy || record.ImageFile == "")
					if create.Clicked() {
						*action, *actionID = "create", record.ID
					}
				}
				logLabel := "查看日志"
				if a.buildLogFor == record.ID {
					logLabel = "收起日志"
				}
				logButton := paperButton(c, logLabel, nil, components.ButtonGhost).FontSize(paperPx(t, paperTextLabel))
				logButton.Padding(t.Space(1), t.Space(2))
				if logButton.Clicked() {
					*action, *actionID = "log", record.ID
				}
				if record.Status == "failed" && record.Error != "" {
					components.Text(c, record.Error).FontSize(paperPx(t, paperTextLabel)).TextColor(t.Danger).Grow(1).Wrap()
				}
			})
			if record.Status == "success" && record.ImageDigest != "" {
				components.Text(c, fmt.Sprintf("image.img · %s · %s", formatx.Bytes(record.ImageSize),
					shortenHash(record.ImageDigest, 19))).
					Font(paperMono).FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).SingleLine()
			}
			if a.buildLogFor == record.ID {
				logText := record.Log
				if len(logText) > 12000 {
					logText = "…（只显示末尾 12000 字节）\n" + logText[len(logText)-12000:]
				}
				if logText == "" {
					logText = "（没有日志）"
				}
				ui.Column(c).FillWidth().MinWidth(0).Padding(t.Space(2)).Radius(t.Radius).
					Background(t.Surface).Border(1, t.Border).Children(func() {
					components.Text(c, logText).Font(paperMono).FontSize(paperPx(t, paperTextLabel)).
						TextColor(t.TextMuted).Selectable().Wrap()
				})
			}
		}
		if planErr != nil {
			components.Text(c, "Vesselfile 解析错误："+planErr.Error()).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.Danger).Wrap()
		}
		if len(r.Args) > 0 {
			keys := make([]string, 0, len(r.Args))
			for k := range r.Args {
				keys = append(keys, k)
			}
			components.Text(c, fmt.Sprintf("构建参数：%d 个", len(keys))).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
		}
		if r.AllowNetwork {
			components.Text(c, "构建时外网：已允许").
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted)
		}
	})
	return r.ID
}

func displayContext(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "当前工作目录"
	}
	if len(s) > 60 {
		return "…" + s[len(s)-58:]
	}
	return s
}
