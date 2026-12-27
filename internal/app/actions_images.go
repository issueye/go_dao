package app

import (
	"fmt"
	"strings"

	"github.com/oneo-me/onevra/source/components"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// imageUsedBy lists who references a cached image: instances by
// ImageRef and build recipes by their FROM base.
func (a *app) imageUsedBy(info core.ImageInfo) []string {
	refs := map[string]bool{}
	for _, ref := range info.References {
		refs[ref] = true
	}
	var used []string
	for _, m := range a.state.Machines {
		if m.ImageRef != "" && refs[m.ImageRef] {
			used = append(used, "实例 "+m.Name)
		}
	}
	for _, r := range a.state.BuildRecipes {
		if plan, err := core.ParseVesselfile(r.Vesselfile); err == nil && refs[plan.Base] {
			used = append(used, "构建配方 "+r.Name)
		}
	}
	return used
}

// usedImageRefs is every reference prune must keep.
func (a *app) usedImageRefs() []string {
	var refs []string
	for _, m := range a.state.Machines {
		if m.ImageRef != "" {
			refs = append(refs, m.ImageRef)
		}
	}
	for _, r := range a.state.BuildRecipes {
		if plan, err := core.ParseVesselfile(r.Vesselfile); err == nil && plan.Base != core.VesselfileBase {
			refs = append(refs, plan.Base)
		}
	}
	return refs
}

func (a *app) pruneImages() {
	if a.busy("images-prune") {
		return
	}
	keep := a.usedImageRefs()
	a.job("images-prune", func() (any, error) {
		removed, freed, err := a.engine.PruneImages(keep)
		return pruneResult{removed: removed, freed: freed}, err
	}, func(v any, err error) {
		if err != nil {
			a.toast(components.ToastError, "清理镜像失败", formatx.ShortErr(err, 180))
			return
		}
		res, _ := v.(pruneResult)
		if len(res.removed) == 0 {
			a.toast(components.ToastInfo, "没有可清理的镜像", "缓存中的镜像都被实例或构建配方引用。")
			return
		}
		names := make([]string, len(res.removed))
		for i, img := range res.removed {
			names[i] = img.DisplayName()
		}
		a.record("image", "info", fmt.Sprintf("清理 %d 个未使用镜像", len(res.removed)),
			strings.Join(names, "、")+" · 释放 "+formatx.Bytes(res.freed))
		a.toast(components.ToastSuccess, "镜像清理完成",
			fmt.Sprintf("移除 %d 个，释放 %s", len(res.removed), formatx.Bytes(res.freed)))
		a.imagesLoaded = false
		a.reloadImages()
	})
}

type pruneResult struct {
	removed []core.ImageInfo
	freed   int64
}

func (a *app) tagImage(info core.ImageInfo) {
	ref := strings.TrimSpace(a.tagDraft)
	if ref == "" {
		a.toast(components.ToastWarning, "请填写新引用", "例如 my-alpine:latest")
		return
	}
	if _, err := a.engine.TagImage(info.ID, ref); err != nil {
		a.toast(components.ToastError, "打标签失败", formatx.ShortErr(err, 180))
		return
	}
	a.tagFor = ""
	a.tagDraft = ""
	a.record("image", "info", "镜像打标签 "+ref, info.DisplayName())
	a.toast(components.ToastSuccess, "标签已添加", ref)
	a.imagesLoaded = false
	a.reloadImages()
}
