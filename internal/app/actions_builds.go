package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	components "vessel/internal/uikit"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

const defaultVesselfile = `FROM vessel-base
WORKDIR /app
RUN echo hello-from-vesselfile > /app/hello.txt
CMD ["cat", "/app/hello.txt"]
`

func (a *app) buildRecipeByID(id string) *core.BuildRecipe {
	for i := range a.state.BuildRecipes {
		if a.state.BuildRecipes[i].ID == id {
			return &a.state.BuildRecipes[i]
		}
	}
	return nil
}

func (a *app) buildRecordByID(id string) *core.BuildRecord {
	for i := range a.state.BuildRecords {
		if a.state.BuildRecords[i].ID == id {
			return &a.state.BuildRecords[i]
		}
	}
	return nil
}

func (a *app) latestBuildRecord(recipeID string) *core.BuildRecord {
	if r := a.buildRecipeByID(recipeID); r != nil && r.LastBuildID != "" {
		if rec := a.buildRecordByID(r.LastBuildID); rec != nil && rec.RecipeID == recipeID {
			return rec
		}
	}
	for i := len(a.state.BuildRecords) - 1; i >= 0; i-- {
		if a.state.BuildRecords[i].RecipeID == recipeID {
			return &a.state.BuildRecords[i]
		}
	}
	return nil
}

func (a *app) openBuildDialog(id string) {
	f := buildForm{MemoryMB: 512, Vesselfile: defaultVesselfile}
	a.buildEditing = ""
	if id != "" {
		if r := a.buildRecipeByID(id); r != nil {
			args := make([]string, 0, len(r.Args))
			keys := make([]string, 0, len(r.Args))
			for k := range r.Args {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				args = append(args, k+"="+r.Args[k])
			}
			f = buildForm{
				Name: r.Name, Vesselfile: r.Vesselfile, ContextDir: r.ContextDir,
				Args: strings.Join(args, "\n"), AllowNetwork: r.AllowNetwork, NoCache: r.NoCache,
				MemoryMB: r.MemoryMB,
			}
			a.buildEditing = id
		}
	}
	if f.MemoryMB <= 0 {
		f.MemoryMB = 512
	}
	a.buildForm = f
	a.buildOpen = true
	a.refresh()
}

func (a *app) closeBuildDialog() {
	a.buildOpen = false
	a.buildEditing = ""
	a.buildForm.Err = ""
	a.refresh()
}

func parseBuildArgs(text string) (map[string]string, error) {
	args := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("构建参数需要用 KEY=value 形式，例如 WHO=world")
		}
		args[key] = value
	}
	return args, nil
}

func (a *app) submitBuild(alsoBuild bool) {
	f := &a.buildForm
	f.Err = ""
	name := strings.TrimSpace(f.Name)
	if name == "" {
		f.Err = "请填写构建名称"
		return
	}
	if len(name) > 64 {
		f.Err = "构建名称不能超过 64 个字符"
		return
	}
	for i := range a.state.BuildRecipes {
		r := &a.state.BuildRecipes[i]
		if r.ID != a.buildEditing && strings.EqualFold(strings.TrimSpace(r.Name), name) {
			f.Err = "已有同名构建，请换一个名称"
			return
		}
	}
	if _, err := core.ParseVesselfile(f.Vesselfile); err != nil {
		f.Err = err.Error()
		return
	}
	args, err := parseBuildArgs(f.Args)
	if err != nil {
		f.Err = err.Error()
		return
	}
	if f.MemoryMB <= 0 {
		f.MemoryMB = 512
	}
	now := time.Now()
	var recipe *core.BuildRecipe
	if a.buildEditing != "" {
		recipe = a.buildRecipeByID(a.buildEditing)
		if recipe == nil {
			f.Err = "要编辑的构建已不存在"
			return
		}
	} else {
		recipe = &core.BuildRecipe{ID: core.NewID("build"), CreatedAt: now}
		a.state.BuildRecipes = append(a.state.BuildRecipes, *recipe)
		recipe = &a.state.BuildRecipes[len(a.state.BuildRecipes)-1]
	}
	recipe.Name = name
	recipe.Vesselfile = f.Vesselfile
	recipe.ContextDir = strings.TrimSpace(f.ContextDir)
	recipe.Args = args
	recipe.AllowNetwork = f.AllowNetwork
	recipe.NoCache = f.NoCache
	recipe.MemoryMB = f.MemoryMB
	recipe.UpdatedAt = now
	id := recipe.ID
	a.saveState()
	a.buildOpen = false
	a.buildEditing = ""
	if alsoBuild {
		a.startBuild(id)
	}
	a.refresh()
}

func (a *app) startBuild(id string) {
	if a.busy("vbuild:" + id) {
		return
	}
	recipe := a.buildRecipeByID(id)
	if recipe == nil {
		return
	}
	// Work on a copy: the worker goroutine never touches app state.
	recipeCopy := *recipe
	args := map[string]string{}
	for k, v := range recipe.Args {
		args[k] = v
	}
	recordID := core.NewID("buildres")
	dir := filepath.Join(filepath.Dir(a.store.Path), "builds", recordID)
	imageFile := filepath.Join(dir, "image.img")
	started := time.Now()
	a.buildProgress[id] = &buildProgressState{Message: "准备构建…"}
	a.buildLogFor = ""
	timeout := 30 * time.Minute
	if recipeCopy.Name == core.DesktopTemplateRecipeName {
		// ~231MB download plus rootfs export under emulation.
		timeout = 60 * time.Minute
	}
	a.job("vbuild:"+id, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return a.engine.BuildVesselfile(ctx, recipeCopy.Vesselfile, core.VesselfileBuildOptions{
			ContextDir: recipeCopy.ContextDir, Args: args,
			AllowNetwork: recipeCopy.AllowNetwork, NoCache: recipeCopy.NoCache, MemoryMB: recipeCopy.MemoryMB,
			ImageFile: imageFile,
			Progress: func(ev core.VesselfileProgress) {
				a.postUI(func() {
					if p := a.buildProgress[id]; p != nil {
						p.Step, p.Total, p.Message = ev.Step, ev.Total, ev.Message
						if ev.Message != "" {
							p.Lines = append(p.Lines, ev.Message)
							if len(p.Lines) > 200 {
								p.Lines = p.Lines[len(p.Lines)-200:]
							}
						}
						a.refresh()
					}
				})
			},
		})
	}, func(v any, err error) {
		res, _ := v.(core.VesselfileBuildResult)
		now := time.Now()
		record := core.BuildRecord{
			ID: recordID, RecipeID: id, CreatedAt: started, FinishedAt: now,
			Log: res.Log, Config: res.Config,
		}
		if err != nil {
			record.Status = "failed"
			record.Error = formatx.ShortErr(err, 600)
			a.record("build", "error", "构建 "+recipeCopy.Name+" 失败", err.Error())
			a.toast(components.ToastError, "构建失败", formatx.ShortErr(err, 180))
		} else {
			record.Status = "success"
			record.ImageFile = res.ImageFile
			record.ImageDigest = res.ImageDigest
			record.ImageSize = res.ImageSize
			a.record("build", "success", "已构建 "+recipeCopy.Name, res.ImageDigest)
			a.toast(components.ToastSuccess, "构建完成", recipeCopy.Name+" · "+formatx.Bytes(res.ImageSize))
		}
		a.buildLogFor = recordID
		a.state.BuildRecords = append(a.state.BuildRecords, record)
		if r := a.buildRecipeByID(id); r != nil {
			r.LastBuildID = recordID
			r.UpdatedAt = now
		}
		delete(a.buildProgress, id)
		a.saveState()
		a.refresh()
	})
}

func (a *app) openCreateDialogFromBuild(recordID string) {
	record := a.buildRecordByID(recordID)
	if record == nil || record.Status != "success" || record.ImageFile == "" {
		a.toast(components.ToastError, "构建结果不可用", "请先完成一次成功构建。")
		return
	}
	a.openCreateDialog()
	a.createForm.BuildID = recordID
	a.createForm.ImageRef = ""
	a.refresh()
}

func (a *app) deleteBuildRecipe(id string) {
	if a.busy("vbuild:" + id) {
		return
	}
	r := a.buildRecipeByID(id)
	if r == nil {
		return
	}
	records := map[string]bool{}
	for i := range a.state.BuildRecords {
		b := &a.state.BuildRecords[i]
		if b.RecipeID == id && b.Status == "success" && b.ImageFile != "" {
			for mi := range a.state.Machines {
				if a.state.Machines[mi].ImageFile == b.ImageFile {
					a.toast(components.ToastError, "仍有实例在使用构建结果", "请先删除或替换引用它的实例。")
					return
				}
			}
			records[b.ID] = true
		}
	}
	for id := range records {
		_ = os.RemoveAll(filepath.Join(filepath.Dir(a.store.Path), "builds", id))
	}
	outRecords := a.state.BuildRecords[:0]
	for _, b := range a.state.BuildRecords {
		if b.RecipeID != id {
			outRecords = append(outRecords, b)
		}
	}
	a.state.BuildRecords = outRecords
	outRecipes := a.state.BuildRecipes[:0]
	for _, rr := range a.state.BuildRecipes {
		if rr.ID != id {
			outRecipes = append(outRecipes, rr)
		}
	}
	a.state.BuildRecipes = outRecipes
	if a.buildLogFor != "" {
		if a.buildRecordByID(a.buildLogFor) == nil {
			a.buildLogFor = ""
		}
	}
	a.saveState()
	a.toast(components.ToastInfo, "构建已删除", r.Name)
	a.refresh()
}
