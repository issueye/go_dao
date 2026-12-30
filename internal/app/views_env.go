package app

import (
	"fmt"

	components "vessel/internal/uikit"
	ui "vessel/internal/uikit"
	lucide "vessel/internal/uikit/icons"

	"vessel/internal/core"
)

func (a *app) machineEnvTab(c *ui.Context, m *core.MachineSpec, st core.RuntimeStatus) {
	t := c.Theme()
	if a.envMachine != m.ID {
		a.envMachine = m.ID
		a.envDraft = core.FormatEnvLines(m.Env)
		a.envErr = ""
	}

	if a.dirty[m.ID] && st.Running {
		notice(c, "warning", "环境变量已修改，重启实例后生效。", "", func() {
			restart := a.secondaryButtonKeyed(c, "machine:restart:env:"+m.ID, "立即重启", lucide.RotateCw())
			restart.Disabled(a.machineBusy(m.ID))
			if restart.Clicked() {
				a.restartMachine(m.ID)
			}
		})
	}

	p := panel(c)
	p.Children(func() {
		sectionHeading(c, "环境变量",
			"KEY=value 每行一个，空行和 # 注释会被忽略。同名实例变量会覆盖镜像自带的 ENV；修改在实例下一次启动时生效。", nil)
		ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			bullet(c, "传给实例的 ENTRYPOINT/CMD、Exec 命令，以及「连接终端」里打开的 /bin/sh。")
			bullet(c, "不支持在这里设置包含换行的值；终端自己的 TERM / COLORTERM / LANG 由 Vessel 设置。")
			bullet(c, "不需要变量时清空文本保存即可；镜像的 ENV 不受影响。")
		})
		area := ui.TextArea(c, &a.envDraft)
		area.Label("实例环境变量").Font(paperMono).FontSize(paperPx(t, paperTextMeta)).
			FillWidth().Height(180).Placeholder("例如：\nAPP_ENV=production\nPORT=8080")
		if a.envErr != "" {
			notice(c, "danger", "无法保存环境变量", a.envErr, nil)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Wrap().Children(func() {
			components.Text(c, fmt.Sprintf("当前已保存 %d 个实例变量", len(m.Env))).
				FontSize(paperPx(t, paperTextLabel)).TextColor(t.TextMuted).Grow(1).MinWidth(0).Wrap()
			reset := paperButtonKeyed(c, "machine:env-draft-reset:"+m.ID, "恢复草稿", nil, components.ButtonGhost).FontSize(paperPx(t, paperTextLabel))
			if reset.Clicked() {
				a.envDraft = core.FormatEnvLines(m.Env)
				a.envErr = ""
				a.refresh()
			}
			save := a.primaryButton(c, "保存环境变量", lucide.Save())
			save.Disabled(a.machineBusy(m.ID))
			if save.Clicked() {
				a.saveMachineEnv(m.ID)
			}
		})
	})
}

func (a *app) saveMachineEnv(id string) {
	m := a.machine(id)
	if m == nil {
		return
	}
	env, err := core.ParseEnvLines(a.envDraft)
	if err != nil {
		a.envErr = err.Error()
		a.refresh()
		return
	}
	changed := len(env) != len(m.Env)
	if !changed {
		for i := range env {
			if env[i] != m.Env[i] {
				changed = true
				break
			}
		}
	}
	a.envErr = ""
	if !changed {
		a.toast(components.ToastInfo, "环境变量未更改", "")
		a.refresh()
		return
	}
	m.Env = env
	running := a.engine.Running(id)
	if running {
		a.dirty[id] = true
	}
	a.saveState()
	a.record("machine", "info", "更新 "+m.Name+" 的环境变量", fmt.Sprintf("%d 个变量", len(env)))
	if running {
		a.toast(components.ToastInfo, "环境变量已保存", "重启实例后生效。")
	} else {
		a.toast(components.ToastSuccess, "环境变量已保存", "将在实例下次启动时生效。")
	}
	a.refresh()
}
