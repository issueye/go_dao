package app

import (
	"context"
	"log"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"
	"vessel/internal/formatx"
)

// checkForUpdate queries the latest GitHub release in the background.
// manual=true reports the outcome either way; the startup check stays
// silent unless a newer version exists. Nothing is downloaded.
func (a *app) checkForUpdate(manual bool) {
	if a.updateChecking {
		return
	}
	a.updateChecking = true
	go func() {
		info, err := core.CheckLatestRelease(context.Background())
		a.postUI(func() {
			a.updateChecking = false
			if err != nil {
				a.updateErr = err.Error()
				log.Printf("update check: %v", err)
				if manual {
					a.toast(components.ToastError, "检查更新失败", formatx.ShortErr(err, 180))
				}
				a.refresh()
				return
			}
			a.updateErr = ""
			a.updateLatest = info.Version
			a.updateURL = info.URL
			if core.UpdateAvailable(core.AppVersion, info.Version) {
				a.toast(components.ToastInfo, "有新版本 v"+info.Version,
					"当前 v"+core.AppVersion+"，可在设置页打开下载页面。")
				a.record("system", "info", "发现新版本 v"+info.Version, info.URL)
			} else if manual {
				a.toast(components.ToastSuccess, "已是最新版本", "当前 v"+core.AppVersion)
			}
			a.refresh()
		})
	}()
}
