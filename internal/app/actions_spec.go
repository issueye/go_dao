package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// applySpecText parses and upserts a vessel.yaml document, persists
// the workspace, refreshes network egress and starts instances marked
// start: true. Runs on the UI thread.
func (a *app) applySpecText(text string) (core.SpecApplyResult, error) {
	spec, err := core.ParseSpec(text)
	if err != nil {
		return core.SpecApplyResult{}, err
	}
	result, err := core.ApplySpec(&a.state, spec)
	if err != nil {
		return result, err
	}
	for _, n := range a.state.Networks {
		_ = a.engine.ConfigureNetworkEgress(n.ID, n.Egress)
	}
	a.saveState()
	summary := fmt.Sprintf("网络 +%d/~%d，实例 +%d/~%d",
		len(result.CreatedNetworks), len(result.UpdatedNetworks),
		len(result.CreatedInstances), len(result.UpdatedInstances))
	a.record("system", "info", "应用声明式规格 vessel.yaml", summary)
	for _, id := range result.StartInstances {
		if !a.engine.Running(id) {
			a.startMachine(id)
		}
	}
	a.refresh()
	return result, nil
}

func (a *app) applySpecFromUI() {
	if _, err := a.applySpecText(a.specDraft); err != nil {
		a.specErr = err.Error()
		a.toast(components.ToastError, "应用规格失败", formatx.ShortErr(err, 180))
		a.refresh()
		return
	}
	a.specErr = ""
	a.toast(components.ToastSuccess, "规格已应用", "网络与实例已按 vessel.yaml 同步。")
	a.refresh()
}

func (a *app) exportSpecToDraft() {
	text, err := core.ExportSpec(&a.state)
	if err != nil {
		a.specErr = err.Error()
		a.refresh()
		return
	}
	a.specDraft = text
	a.specErr = ""
	a.refresh()
}

func (a *app) saveSpecFile() {
	if strings.TrimSpace(a.specDraft) == "" {
		a.exportSpecToDraft()
	}
	dir := a.engine.Options().ArtifactsDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.specErr = err.Error()
		a.refresh()
		return
	}
	path := filepath.Join(dir, "vessel.yaml")
	if err := os.WriteFile(path, []byte(a.specDraft), 0o644); err != nil {
		a.specErr = err.Error()
		a.refresh()
		return
	}
	a.record("system", "info", "导出声明式规格", path)
	a.toast(components.ToastSuccess, "已保存 vessel.yaml", path)
	a.refresh()
}
