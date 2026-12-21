package app

// The editorial faces Bowel's "paper" theme is set in. They ship inside the
// binary so headless previews, a `go run ./cmd/vessel` checkout and a packaged Vessel
// all draw the same typography. Both families are under the SIL Open Font
// License 1.1; their licenses travel beside them in internal/app/resources/fonts.

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/fonts/RaiseSans.ttf
var raiseSansTTF []byte

//go:embed resources/fonts/IBMPlexMono-Regular.ttf
var plexMonoRegularTTF []byte

//go:embed resources/fonts/IBMPlexMono-Medium.ttf
var plexMonoMediumTTF []byte

//go:embed resources/fonts/IBMPlexMono-SemiBold.ttf
var plexMonoSemiBoldTTF []byte

//go:embed resources/fonts/IBMPlexMono-Bold.ttf
var plexMonoBoldTTF []byte

//go:embed resources/fonts/Jost-500-Medium.ttf
var jostMediumTTF []byte

//go:embed resources/fonts/Jost-600-Semi.ttf
var jostSemiTTF []byte

//go:embed resources/fonts/Jost-700-Bold.ttf
var jostBoldTTF []byte

var bundledFaces = []struct {
	family string
	data   []byte
}{
	{"Raise Sans", raiseSansTTF},
	{"IBM Plex Mono", plexMonoRegularTTF},
	{"IBM Plex Mono", plexMonoMediumTTF},
	{"IBM Plex Mono", plexMonoSemiBoldTTF},
	{"IBM Plex Mono", plexMonoBoldTTF},
	{"Jost", jostMediumTTF},
	{"Jost", jostSemiTTF},
	{"Jost", jostBoldTTF},
}

func init() {
	for _, face := range bundledFaces {
		if err := ui.RegisterFont(face.data, face.family); err != nil {
			log.Printf("Vessel: register %s: %v", face.family, err)
		}
	}
}
