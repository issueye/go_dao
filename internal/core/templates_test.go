package core

import "testing"

func TestTemplatesAreValidSpecs(t *testing.T) {
	templates := Templates()
	if len(templates) < 6 {
		t.Fatalf("templates = %d", len(templates))
	}
	ids := map[string]bool{}
	for _, tmpl := range templates {
		if ids[tmpl.ID] {
			t.Fatalf("duplicate template id %s", tmpl.ID)
		}
		ids[tmpl.ID] = true
		spec, err := ParseSpec(tmpl.YAML)
		if err != nil {
			t.Fatalf("template %s: %v", tmpl.ID, err)
		}
		state := State{}
		NormalizeState(&state)
		if _, err := ApplySpec(&state, spec); err != nil {
			t.Fatalf("template %s apply: %v", tmpl.ID, err)
		}
		if len(state.Machines) == 0 {
			t.Fatalf("template %s creates no instance", tmpl.ID)
		}
	}
	if _, ok := FindTemplate("WEB-STACK"); !ok {
		t.Fatal("FindTemplate case-insensitive failed")
	}
}
