package core

import (
	"strings"
	"testing"
)

const specFixture = `
networks:
  - name: backend
    egress:
      - effect: allow
        host: example.com
        ports: [443]
instances:
  - name: web
    image: alpine:3.22
    memoryMB: 768
    network: backend
    aliases: [web]
    env:
      MODE: demo
    ports:
      - guestPort: 80
        hostPort: 8080
    start: true
  - name: db
    network: backend
`

func TestSpecApplyAndExportRoundTrip(t *testing.T) {
	spec, err := ParseSpec(specFixture)
	if err != nil {
		t.Fatal(err)
	}
	state := State{}
	NormalizeState(&state)
	result, err := ApplySpec(&state, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.CreatedNetworks) != 1 || len(result.CreatedInstances) != 2 || len(result.StartInstances) != 1 {
		t.Fatalf("result = %+v", result)
	}
	web := findMachine(&state, "web")
	if web == nil || web.ImageRef != "alpine:3.22" || web.MemoryMB != 768 || web.IPAddress == "" {
		t.Fatalf("web = %+v", web)
	}
	if len(web.Ports) != 1 || web.Ports[0].HostPort != 8080 || web.Ports[0].Proto != "tcp" {
		t.Fatalf("ports = %+v", web.Ports)
	}
	// Re-applying updates in place and keeps the ID/IP.
	id, ip := web.ID, web.IPAddress
	result, err = ApplySpec(&state, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.UpdatedInstances) != 2 || len(state.Machines) != 2 {
		t.Fatalf("reapply = %+v machines=%d", result, len(state.Machines))
	}
	web = findMachine(&state, "web")
	if web.ID != id || web.IPAddress != ip {
		t.Fatalf("identity changed: %s/%s -> %s/%s", id, ip, web.ID, web.IPAddress)
	}
	// Export and re-import into a fresh state.
	text, err := ExportSpec(&state)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "name: web") || !strings.Contains(text, "MODE: demo") {
		t.Fatalf("export:\n%s", text)
	}
	spec2, err := ParseSpec(text)
	if err != nil {
		t.Fatal(err)
	}
	fresh := State{}
	NormalizeState(&fresh)
	if _, err := ApplySpec(&fresh, spec2); err != nil {
		t.Fatal(err)
	}
	if findMachine(&fresh, "db") == nil || findMachine(&fresh, "web").ImageRef != "alpine:3.22" {
		t.Fatalf("fresh = %+v", fresh.Machines)
	}
	// Strict parsing and dangling network references are errors.
	if _, err := ParseSpec("instances:\n  - name: x\n    bogus: 1\n"); err == nil {
		t.Fatal("unknown field should fail")
	}
	bad, _ := ParseSpec("instances:\n  - name: x\n    network: nope\n")
	if _, err := ApplySpec(&fresh, bad); err == nil {
		t.Fatal("dangling network should fail")
	}
}

func findMachine(state *State, name string) *MachineSpec {
	for i := range state.Machines {
		if state.Machines[i].Name == name {
			return &state.Machines[i]
		}
	}
	return nil
}
