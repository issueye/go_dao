// Command vessel starts the Vessel desktop application.
//
// The application itself lives in internal/app so the repository root stays
// a thin entrypoint and the runtime core remains independent of the UI.
package main

import "vessel/internal/app"

func main() {
	app.Run()
}
