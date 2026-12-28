package uikit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestIconsParseAndCache 逐个调用全部 vendoring 图标：
// MustParseSVG 解析失败会 panic；同时校验懒加载缓存返回同一指针、
// 不同图标指针互不相同。
func TestIconsParseAndCache(t *testing.T) {
	icons := []struct {
		name string
		fn   func() *ui.SVG
	}{
		{"Activity", IconActivity},
		{"ArrowLeft", IconArrowLeft},
		{"ArrowUp", IconArrowUp},
		{"Camera", IconCamera},
		{"Check", IconCheck},
		{"ChevronDown", IconChevronDown},
		{"ChevronRight", IconChevronRight},
		{"ChevronUp", IconChevronUp},
		{"CircleAlert", IconCircleAlert},
		{"CircleCheck", IconCircleCheck},
		{"CirclePlay", IconCirclePlay},
		{"CircleStop", IconCircleStop},
		{"CloudDownload", IconCloudDownload},
		{"Container", IconContainer},
		{"Copy", IconCopy},
		{"Cpu", IconCpu},
		{"Download", IconDownload},
		{"Eraser", IconEraser},
		{"ExternalLink", IconExternalLink},
		{"File", IconFile},
		{"FileArchive", IconFileArchive},
		{"FileDown", IconFileDown},
		{"Folder", IconFolder},
		{"FolderOpen", IconFolderOpen},
		{"FolderTree", IconFolderTree},
		{"Globe", IconGlobe},
		{"Hammer", IconHammer},
		{"HardDrive", IconHardDrive},
		{"HardDriveDownload", IconHardDriveDownload},
		{"Images", IconImages},
		{"Import", IconImport},
		{"Info", IconInfo},
		{"LayoutDashboard", IconLayoutDashboard},
		{"Link", IconLink},
		{"Lock", IconLock},
		{"MemoryStick", IconMemoryStick},
		{"Network", IconNetwork},
		{"Package", IconPackage},
		{"Palette", IconPalette},
		{"Pencil", IconPencil},
		{"Play", IconPlay},
		{"Plug", IconPlug},
		{"Plus", IconPlus},
		{"PowerOff", IconPowerOff},
		{"RefreshCw", IconRefreshCw},
		{"Rocket", IconRocket},
		{"RotateCcw", IconRotateCcw},
		{"RotateCw", IconRotateCw},
		{"Save", IconSave},
		{"Search", IconSearch},
		{"Server", IconServer},
		{"Settings", IconSettings},
		{"Settings2", IconSettings2},
		{"ShieldCheck", IconShieldCheck},
		{"Ship", IconShip},
		{"Square", IconSquare},
		{"SquareTerminal", IconSquareTerminal},
		{"SwatchBook", IconSwatchBook},
		{"Tag", IconTag},
		{"Trash", IconTrash},
		{"Unplug", IconUnplug},
		{"Upload", IconUpload},
		{"X", IconX},
	}
	if len(icons) != 63 {
		t.Fatalf("图标数 = %d, want 63", len(icons))
	}
	seen := make(map[*ui.SVG]string, len(icons))
	for _, ic := range icons {
		svg := ic.fn()
		if svg == nil {
			t.Errorf("Icon%s 返回 nil", ic.name)
			continue
		}
		if again := ic.fn(); again != svg {
			t.Errorf("Icon%s 两次调用指针不同，缓存未生效", ic.name)
		}
		if prev, dup := seen[svg]; dup {
			t.Errorf("Icon%s 与 Icon%s 共享同一指针", ic.name, prev)
		}
		seen[svg] = ic.name
	}
}
