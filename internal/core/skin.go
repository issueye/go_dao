package core

// builtinSkins are the persisted identifiers of the built-in skins. The
// desktop's skin gallery (theme_skins.go) is the presentation side of the
// same list; keeping the ids here lets a workspace written by another build
// fall back to paper without importing any UI code.
var builtinSkins = map[string]bool{
	"paper": true, "broadsheet": true, "phosphor": true, "neon": true,
	"blueprint": true, "sakura": true, "shanshui": true, "celadon": true,
	"dunhuang": true, "dusk": true, "aurora": true, "obsidian": true,
	"riso": true, "mrrobot": true, "machine": true, "samaritan": true,
	"christmas": true,
}

// KnownSkin reports whether id names a built-in skin.
func KnownSkin(id string) bool { return builtinSkins[id] }
