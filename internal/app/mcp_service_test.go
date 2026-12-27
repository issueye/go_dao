package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

type vesselMCPTestClient struct {
	t        *testing.T
	endpoint string
	http     *http.Client
	nextID   int
}

type vesselMCPToolOutcome struct {
	Data    map[string]any
	Text    string
	IsError bool
}

func startVesselMCPForTest(t *testing.T, a *app) *vesselMCPTestClient {
	t.Helper()
	if err := a.startMCPService(0); err != nil {
		t.Fatalf("start MCP service: %v", err)
	}
	t.Cleanup(a.stopMCPService)
	status := a.mcpStatus()
	if !status.Running || status.Endpoint == "" || status.Port <= 0 {
		t.Fatalf("MCP service not running after start: %+v", status)
	}
	return &vesselMCPTestClient{
		t: t, endpoint: status.Endpoint,
		http: &http.Client{Timeout: 10 * time.Minute},
	}
}

type vesselMCPRPCEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *vesselMCPTestClient) post(body []byte) (*http.Response, []byte) {
	c.t.Helper()
	req, err := http.NewRequest(http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("POST MCP endpoint: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp, raw
}

func (c *vesselMCPTestClient) rpc(method string, params any) vesselMCPRPCEnvelope {
	c.t.Helper()
	c.nextID++
	req := map[string]any{"jsonrpc": "2.0", "id": c.nextID, "method": method}
	if params != nil {
		req["params"] = params
	}
	rawReq, err := json.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	resp, body := c.post(rawReq)
	if resp.StatusCode != http.StatusOK {
		c.t.Fatalf("%s HTTP status=%d body=%s", method, resp.StatusCode, body)
	}
	var env vesselMCPRPCEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		c.t.Fatalf("decode %s response %q: %v", method, body, err)
	}
	if env.JSONRPC != "2.0" || env.Error != nil {
		c.t.Fatalf("%s RPC error: %+v body=%s", method, env.Error, body)
	}
	return env
}

func (c *vesselMCPTestClient) notify(method string, params any) {
	c.t.Helper()
	req := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		req["params"] = params
	}
	rawReq, err := json.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	resp, body := c.post(rawReq)
	if resp.StatusCode != http.StatusAccepted || len(body) != 0 {
		c.t.Fatalf("notification %s status=%d body=%q", method, resp.StatusCode, body)
	}
}

func (c *vesselMCPTestClient) tool(name string, args any) vesselMCPToolOutcome {
	c.t.Helper()
	env := c.rpc("tools/call", map[string]any{"name": name, "arguments": args})
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent map[string]any `json:"structuredContent"`
		IsError           bool           `json:"isError"`
	}
	if err := json.Unmarshal(env.Result, &result); err != nil {
		c.t.Fatalf("%s decode result: %v: %s", name, err, env.Result)
	}
	if len(result.Content) != 1 || result.Content[0].Type != "text" {
		c.t.Fatalf("%s unexpected content: %+v", name, result.Content)
	}
	if result.IsError {
		if result.StructuredContent != nil {
			c.t.Fatalf("%s tool error unexpectedly had structuredContent", name)
		}
		return vesselMCPToolOutcome{Text: result.Content[0].Text, IsError: true}
	}
	if result.StructuredContent == nil {
		c.t.Fatalf("%s success result missing structuredContent: %s", name, env.Result)
	}
	return vesselMCPToolOutcome{Data: result.StructuredContent, Text: result.Content[0].Text}
}

func mcpObject(t *testing.T, value any, label string) map[string]any {
	t.Helper()
	obj, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s is %T, want JSON object: %#v", label, value, value)
	}
	return obj
}

func mcpArray(t *testing.T, value any, label string) []any {
	t.Helper()
	arr, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is %T, want JSON array: %#v", label, value, value)
	}
	return arr
}

func mcpString(t *testing.T, obj map[string]any, key string) string {
	t.Helper()
	v, ok := obj[key].(string)
	if !ok {
		t.Fatalf("%s is %T, want string in %#v", key, obj[key], obj)
	}
	return v
}

func mcpNumber(t *testing.T, obj map[string]any, key string) float64 {
	t.Helper()
	v, ok := obj[key].(float64)
	if !ok {
		t.Fatalf("%s is %T, want number in %#v", key, obj[key], obj)
	}
	return v
}

func TestMCPServiceProtocolAndWorkspaceTools(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	client := startVesselMCPForTest(t, a)

	init := client.rpc("initialize", map[string]any{
		"protocolVersion": mcp.LatestProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "vessel-test", "version": "1"},
	})
	var initialized struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(init.Result, &initialized); err != nil {
		t.Fatal(err)
	}
	if initialized.ProtocolVersion != mcp.LatestProtocolVersion || initialized.ServerInfo.Name != "vessel" ||
		initialized.ServerInfo.Version != core.AppVersion {
		t.Fatalf("initialize = %+v", initialized)
	}
	if _, ok := initialized.Capabilities["tools"]; !ok {
		t.Fatal("initialize did not advertise tools")
	}
	client.notify("notifications/initialized", nil)

	list := client.rpc("tools/list", map[string]any{})
	var listed struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(list.Result, &listed); err != nil {
		t.Fatal(err)
	}
	expectedTools := []string{
		"vessel_get_overview", "vessel_list_instances", "vessel_get_instance", "vessel_list_networks",
		"vessel_list_images", "vessel_list_artifacts", "vessel_get_activity",
		"vessel_create_instance", "vessel_start_instance", "vessel_stop_instance",
		"vessel_restart_instance", "vessel_delete_instance", "vessel_exec",
		"vessel_create_network", "vessel_delete_network", "vessel_add_egress_rule",
		"vessel_remove_egress_rule", "vessel_add_port_mapping", "vessel_remove_port_mapping",
		"vessel_add_mount", "vessel_remove_mount", "vessel_set_registry",
		"vessel_pull_image", "vessel_remove_image", "vessel_snapshot_instance",
		"vessel_pack_runtime", "vessel_export_image", "vessel_build_image",
		"vessel_clone_instance", "vessel_restore_snapshot", "vessel_import_image",
		"vessel_list_files", "vessel_read_file", "vessel_tag_image", "vessel_prune_images", "vessel_apply_spec", "vessel_export_spec", "vessel_list_templates", "vessel_apply_template",
	}
	if len(listed.Tools) != len(expectedTools) {
		t.Fatalf("tools/list returned %d tools, want %d", len(listed.Tools), len(expectedTools))
	}
	gotTools := map[string]bool{}
	for _, tool := range listed.Tools {
		gotTools[tool.Name] = true
		if tool.Description == "" || tool.InputSchema["type"] != "object" {
			t.Fatalf("tool %s has incomplete metadata: %+v", tool.Name, tool)
		}
		if tool.InputSchema["additionalProperties"] != false {
			t.Fatalf("tool %s schema should reject unknown arguments", tool.Name)
		}
	}
	for _, name := range expectedTools {
		if !gotTools[name] {
			t.Fatalf("tools/list missing %s", name)
		}
	}
	resources := client.rpc("resources/list", map[string]any{})
	if !strings.Contains(string(resources.Result), `"uri":"vessel://guide"`) {
		t.Fatalf("resources/list = %s", resources.Result)
	}
	guide := client.rpc("resources/read", map[string]any{"uri": "vessel://guide"})
	var guideResult struct {
		Contents []struct {
			Text     string `json:"text"`
			MIMEType string `json:"mimeType"`
		} `json:"contents"`
	}
	if err := json.Unmarshal(guide.Result, &guideResult); err != nil {
		t.Fatal(err)
	}
	if len(guideResult.Contents) != 1 || guideResult.Contents[0].MIMEType != "text/markdown" ||
		!strings.Contains(guideResult.Contents[0].Text, "vessel_build_image") {
		t.Fatalf("resources/read guide = %+v", guideResult)
	}

	overview := client.tool("vessel_get_overview", map[string]any{})
	if overview.IsError || overview.Data["app"] != "Vessel" || overview.Data["version"] != core.AppVersion {
		t.Fatalf("overview = %+v", overview)
	}
	mcpInfo := mcpObject(t, overview.Data["mcp"], "overview.mcp")
	if mcpInfo["running"] != true || mcpInfo["endpoint"] != client.endpoint {
		t.Fatalf("overview MCP status = %+v, endpoint=%s", mcpInfo, client.endpoint)
	}
	if !strings.Contains(overview.Text, "Vessel") || !strings.Contains(overview.Text, `"endpoint"`) {
		t.Fatalf("overview text should be readable JSON: %s", overview.Text)
	}

	// Network CRUD and automatic /24 allocation.
	createdNet := client.tool("vessel_create_network", map[string]any{"name": "lab-net", "description": "MCP 测试网络"})
	if createdNet.IsError {
		t.Fatalf("create network: %s", createdNet.Text)
	}
	netView := mcpObject(t, createdNet.Data["network"], "created network")
	netID := mcpString(t, netView, "id")
	if mcpString(t, netView, "name") != "lab-net" || mcpString(t, netView, "subnet") != "172.30.1.0/24" {
		t.Fatalf("created network view = %+v", netView)
	}
	if len(mcpArray(t, netView["egress"], "network egress")) != 0 || len(mcpArray(t, netView["members"], "network members")) != 0 {
		t.Fatalf("new network should have no rules/members: %+v", netView)
	}
	persisted, err := a.store.Load()
	if err != nil || persisted.FindNetwork(netID) == nil {
		t.Fatalf("created network was not persisted: %v state=%+v", err, persisted.Networks)
	}

	// Network-wide firewall rule; removal is checked later.
	netRule := client.tool("vessel_add_egress_rule", map[string]any{
		"network": "lab-net", "effect": "allow", "host": "example.com", "ports": []int{80, 443},
	})
	if netRule.IsError {
		t.Fatalf("add network egress: %s", netRule.Text)
	}
	if netRule.Data["restart_required"] != false || mcpNumber(t, netRule.Data, "affected_running_instances") != 0 {
		t.Fatalf("network rule flags = %+v", netRule.Data)
	}
	netRuleObj := mcpObject(t, netRule.Data["rule"], "network rule")
	netRuleID := mcpString(t, netRuleObj, "id")
	if netRuleObj["effect"] != "allow" || netRuleObj["host"] != "example.com" || len(mcpArray(t, netRuleObj["ports"], "net rule ports")) != 2 {
		t.Fatalf("network rule = %+v", netRuleObj)
	}

	// A stopped instance saves configuration without booting a VM.
	created := client.tool("vessel_create_instance", map[string]any{
		"name": "cfg-node", "network": "lab-net", "aliases": []string{"web", "api"}, "memory_mb": 512, "start": false,
	})
	if created.IsError {
		t.Fatalf("create stopped instance: %s", created.Text)
	}
	if created.Data["started"] != false {
		t.Fatalf("created stopped instance flags = %+v", created.Data)
	}
	inst := mcpObject(t, created.Data["instance"], "created instance")
	instID := mcpString(t, inst, "id")
	ip := net.ParseIP(mcpString(t, inst, "ip_address"))
	if ip == nil || !strings.HasPrefix(mcpString(t, inst, "ip_address"), "172.30.1.") {
		t.Fatalf("new instance IP = %q", inst["ip_address"])
	}
	if inst["running"] != false || inst["memory_mb"] != float64(512) || inst["image"] != "go-linux 基础系统" ||
		inst["jit"] != "auto" || inst["network_name"] != "lab-net" || len(mcpArray(t, inst["aliases"], "aliases")) != 2 {
		t.Fatalf("created instance view = %+v", inst)
	}

	// Non-empty networks cannot be deleted; default is protected.
	if out := client.tool("vessel_delete_network", map[string]any{"network": "lab-net"}); !out.IsError || !strings.Contains(out.Text, "成员") {
		t.Fatalf("delete network with member should fail clearly, got %+v", out)
	}
	if out := client.tool("vessel_delete_network", map[string]any{"network": "default"}); !out.IsError || !strings.Contains(out.Text, "default") {
		t.Fatalf("delete default network should fail, got %+v", out)
	}

	// Instance rule layers on top of the network rule in effective_egress.
	instRule := client.tool("vessel_add_egress_rule", map[string]any{
		"instance": "cfg-node", "effect": "allow", "host": "10.20.0.0/16", "allow_private": true,
	})
	if instRule.IsError {
		t.Fatalf("add instance egress: %s", instRule.Text)
	}
	instRuleObj := mcpObject(t, instRule.Data["rule"], "instance rule")
	instRuleID := mcpString(t, instRuleObj, "id")
	if instRuleObj["allow_private"] != true || len(mcpArray(t, instRuleObj["ports"], "instance rule ports")) != 0 || instRule.Data["restart_required"] != false {
		t.Fatalf("instance rule = %+v", instRule.Data)
	}
	got := client.tool("vessel_get_instance", map[string]any{"instance": "CFG-NODE"})
	if got.IsError {
		t.Fatalf("get instance by case-insensitive name: %s", got.Text)
	}
	gotInst := mcpObject(t, got.Data["instance"], "got instance")
	if len(mcpArray(t, gotInst["egress"], "instance egress")) != 1 || len(mcpArray(t, gotInst["effective_egress"], "effective egress")) != 2 {
		t.Fatalf("instance egress layering wrong: %+v", gotInst)
	}
	if out := client.tool("vessel_add_egress_rule", map[string]any{"effect": "allow", "host": "*"}); !out.IsError {
		t.Fatal("egress rule without scope unexpectedly succeeded")
	}
	if out := client.tool("vessel_add_egress_rule", map[string]any{"instance": "cfg-node", "network": "lab-net", "effect": "allow", "host": "*"}); !out.IsError {
		t.Fatal("egress rule with both scopes unexpectedly succeeded")
	}
	removedInstRule := client.tool("vessel_remove_egress_rule", map[string]any{"instance": instID, "rule_id": instRuleID})
	if removedInstRule.IsError {
		t.Fatalf("remove instance egress: %s", removedInstRule.Text)
	}
	afterRemove := mcpObject(t, removedInstRule.Data["instance"], "instance after egress removal")
	if len(mcpArray(t, afterRemove["egress"], "instance egress after removal")) != 0 {
		t.Fatalf("instance rule still present: %+v", afterRemove["egress"])
	}
	if out := client.tool("vessel_remove_egress_rule", map[string]any{"instance": instID, "rule_id": instRuleID}); !out.IsError {
		t.Fatal("removing missing rule should return isError")
	}

	// Stopped port mapping: stored only, no live endpoint.
	portAdded := client.tool("vessel_add_port_mapping", map[string]any{"instance": "cfg-node", "guest_port": 8080})
	if portAdded.IsError {
		t.Fatalf("add stopped port: %s", portAdded.Text)
	}
	if portAdded.Data["published_now"] != false {
		t.Fatalf("stopped port published_now = %+v", portAdded.Data)
	}
	port := mcpObject(t, portAdded.Data["port"], "port mapping")
	portID := mcpString(t, port, "id")
	if port["host_ip"] != "127.0.0.1" || port["host_port"] != float64(0) || port["proto"] != "tcp" || port["guest_port"] != float64(8080) {
		t.Fatalf("port mapping = %+v", port)
	}
	if _, live := port["live_endpoint"]; live {
		t.Fatalf("stopped mapping should not have live_endpoint: %+v", port)
	}
	if out := client.tool("vessel_add_port_mapping", map[string]any{"instance": "cfg-node", "guest_port": 70000}); !out.IsError {
		t.Fatal("invalid guest port should return isError")
	}
	if out := client.tool("vessel_remove_port_mapping", map[string]any{"instance": instID, "port_id": "port-missing"}); !out.IsError {
		t.Fatal("removing missing port should return isError")
	}
	portRemoved := client.tool("vessel_remove_port_mapping", map[string]any{"instance": instID, "port_id": portID})
	if portRemoved.IsError {
		t.Fatalf("remove port: %s", portRemoved.Text)
	}
	if len(mcpArray(t, mcpObject(t, portRemoved.Data["instance"], "after port removal")["ports"], "ports")) != 0 {
		t.Fatal("removed port still present")
	}

	// Folder mappings default to read-only and validate host directory.
	hostDir := t.TempDir()
	marker := filepath.Join(hostDir, "mount-check.txt")
	if err := os.WriteFile(marker, []byte("mounted"), 0o600); err != nil {
		t.Fatal(err)
	}
	mountAdded := client.tool("vessel_add_mount", map[string]any{"instance": "cfg-node", "host_path": hostDir, "guest_path": "/work"})
	if mountAdded.IsError {
		t.Fatalf("add mount: %s", mountAdded.Text)
	}
	mount := mcpObject(t, mountAdded.Data["mount"], "mount")
	mountID := mcpString(t, mount, "id")
	if mount["read_only"] != true || mount["guest_path"] != "/work" || mount["host_path"] != filepath.Clean(hostDir) || mountAdded.Data["restart_required"] != false {
		t.Fatalf("mount = %+v flags=%+v", mount, mountAdded.Data)
	}
	if out := client.tool("vessel_add_mount", map[string]any{"instance": "cfg-node", "host_path": hostDir, "guest_path": "/work", "read_only": false}); !out.IsError || !strings.Contains(out.Text, "已被另一个映射使用") {
		t.Fatalf("duplicate guest mount should fail, got %+v", out)
	}
	if out := client.tool("vessel_add_mount", map[string]any{"instance": "cfg-node", "host_path": filepath.Join(hostDir, "missing"), "guest_path": "/missing"}); !out.IsError {
		t.Fatal("missing host directory should be rejected")
	}
	mountRemoved := client.tool("vessel_remove_mount", map[string]any{"instance": instID, "mount_id": mountID})
	if mountRemoved.IsError {
		t.Fatalf("remove mount: %s", mountRemoved.Text)
	}
	if len(mcpArray(t, mcpObject(t, mountRemoved.Data["instance"], "after mount removal")["mounts"], "mounts")) != 0 {
		t.Fatal("removed mount still present")
	}

	// Registry setting validation/normalization/persistence and reset.
	if out := client.tool("vessel_set_registry", map[string]any{"address": "ftp://invalid.example"}); !out.IsError || !strings.Contains(out.Text, "OCI") {
		t.Fatalf("invalid registry should fail, got %+v", out)
	}
	if a.state.Registry != "" || a.engine.Registry() != "" {
		t.Fatalf("invalid registry changed state=%q engine=%q", a.state.Registry, a.engine.Registry())
	}
	reg := client.tool("vessel_set_registry", map[string]any{"address": "mirror.example.com/hub/"})
	if reg.IsError || reg.Data["registry"] != "https://mirror.example.com/hub" || reg.Data["official"] != false {
		t.Fatalf("set registry = %+v", reg)
	}
	if a.state.Registry != "https://mirror.example.com/hub" || a.engine.Registry() != a.state.Registry {
		t.Fatalf("registry not applied/persisted: state=%q engine=%q", a.state.Registry, a.engine.Registry())
	}
	persisted, err = a.store.Load()
	if err != nil || persisted.Registry != "https://mirror.example.com/hub" {
		t.Fatalf("registry on disk err=%v value=%q", err, persisted.Registry)
	}
	reg = client.tool("vessel_set_registry", map[string]any{"address": ""})
	if reg.IsError || reg.Data["registry"] != "" || reg.Data["official"] != true || a.state.Registry != "" {
		t.Fatalf("reset registry = %+v state=%q", reg, a.state.Registry)
	}

	// Remove network-wide rule, then delete emptied network and instance.
	removedNetRule := client.tool("vessel_remove_egress_rule", map[string]any{"network": "lab-net", "rule_id": netRuleID})
	if removedNetRule.IsError {
		t.Fatalf("remove network rule: %s", removedNetRule.Text)
	}
	afterNet := mcpObject(t, removedNetRule.Data["network"], "network after removal")
	if len(mcpArray(t, afterNet["egress"], "network egress after removal")) != 0 {
		t.Fatalf("network rule still present: %+v", afterNet["egress"])
	}
	if out := client.tool("vessel_remove_mount", map[string]any{"instance": "cfg-node", "mount_id": "mount-nope"}); !out.IsError {
		t.Fatal("removing missing mount should return isError")
	}
	got = client.tool("vessel_get_instance", map[string]any{"instance": "cfg-node"})
	if got.IsError || mcpObject(t, got.Data["instance"], "cfg-node")["running"] != false {
		t.Fatalf("instance while only configured = %+v", got)
	}
	deletedInst := client.tool("vessel_delete_instance", map[string]any{"instance": "cfg-node"})
	if deletedInst.IsError || deletedInst.Data["deleted"] != true || deletedInst.Data["id"] != instID {
		t.Fatalf("delete instance = %+v", deletedInst)
	}
	if out := client.tool("vessel_get_instance", map[string]any{"instance": instID}); !out.IsError || !strings.Contains(out.Text, "找不到实例") {
		t.Fatalf("deleted instance still found: %+v", out)
	}
	deletedNet := client.tool("vessel_delete_network", map[string]any{"network": "lab-net"})
	if deletedNet.IsError || deletedNet.Data["deleted"] != true || deletedNet.Data["id"] != netID {
		t.Fatalf("delete emptied network = %+v", deletedNet)
	}

	// Remaining read tools and error paths.
	activity := client.tool("vessel_get_activity", map[string]any{"limit": 3})
	if activity.IsError || len(mcpArray(t, activity.Data["activity"], "activity")) != 3 || mcpNumber(t, activity.Data, "returned") != 3 {
		t.Fatalf("get activity = %+v", activity)
	}
	if out := client.tool("vessel_get_activity", map[string]any{"limit": 101}); !out.IsError {
		t.Fatal("activity limit >100 should return isError")
	}
	if out := client.tool("vessel_exec", map[string]any{"instance": "nope", "command": "true"}); !out.IsError || !strings.Contains(out.Text, "找不到实例") {
		t.Fatalf("exec missing instance = %+v", out)
	}
	for _, name := range []string{"vessel_list_instances", "vessel_list_networks", "vessel_list_images", "vessel_list_artifacts"} {
		if out := client.tool(name, map[string]any{}); out.IsError {
			t.Fatalf("%s failed: %s", name, out.Text)
		}
	}
	if out := client.tool("vessel_create_instance", map[string]any{"name": "bad name"}); !out.IsError || !strings.Contains(out.Text, "实例名称") {
		t.Fatalf("invalid name = %+v", out)
	}
	if out := client.tool("vessel_create_instance", map[string]any{"name": "bad", "image": "bad image"}); !out.IsError {
		t.Fatal("invalid image reference accepted")
	}
	if out := client.tool("vessel_exec", map[string]any{"unknown": true}); !out.IsError || !strings.Contains(out.Text, "unknown field") {
		t.Fatalf("unknown argument should become recoverable tool error: %+v", out)
	}
	// Missing cache entries fail cleanly and release their job reservations.
	if out := client.tool("vessel_pull_image", map[string]any{"image": ""}); !out.IsError {
		t.Fatalf("empty image reference accepted: %+v", out)
	}
	if out := client.tool("vessel_remove_image", map[string]any{"image": "missing:tag"}); !out.IsError || a.busy("images-pull") || a.anyBusy("image-export:") {
		t.Fatalf("remove missing cached image = %+v jobs=%v", out, a.jobs)
	}
	if out := client.tool("vessel_export_image", map[string]any{"image": "missing:tag"}); !out.IsError || a.anyBusy("image-export:") {
		t.Fatalf("export missing cached image = %+v jobs=%v", out, a.jobs)
	}
	if len(a.state.Artifacts) != 0 {
		t.Fatalf("failed export left an artifact: %+v", a.state.Artifacts)
	}
	if out := client.tool("vessel_pack_runtime", map[string]any{"instance": "missing"}); !out.IsError {
		t.Fatalf("pack missing instance accepted: %+v", out)
	}
}

func TestMCPServiceLiveInstanceExecMountSnapshotAndPack(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	client := startVesselMCPForTest(t, a)

	created := client.tool("vessel_create_instance", map[string]any{"name": "mcp-live", "memory_mb": 256})
	if created.IsError {
		t.Fatalf("create live instance: %s", created.Text)
	}
	inst := mcpObject(t, created.Data["instance"], "live instance")
	instID := mcpString(t, inst, "id")
	if created.Data["started"] != true || inst["running"] != true || mcpString(t, inst, "ip_address") != "172.30.0.1" {
		t.Fatalf("live instance create result = %+v", created.Data)
	}
	t.Cleanup(func() { _ = a.engine.Stop(instID) })
	firstBoot := inst["runtime"].(map[string]any)
	if _, ok := firstBoot["booted_at"]; !ok {
		t.Fatalf("running instance has no booted_at: %+v", firstBoot)
	}

	// Non-zero command exits are normal structured results, not tool errors.
	out := client.tool("vessel_exec", map[string]any{
		"instance": "mcp-live", "command": "printf 'mcp-ok'; printf 'warn' >&2; exit 7",
	})
	if out.IsError || out.Data["exit_code"] != float64(7) || out.Data["stdout"] != "mcp-ok" || out.Data["stderr"] != "warn" || out.Data["truncated"] != false {
		t.Fatalf("exec result = %+v", out)
	}
	out = client.tool("vessel_exec", map[string]any{"instance": instID, "command": "uname -m", "timeout_seconds": 20})
	if out.IsError || mcpNumber(t, out.Data, "exit_code") != 0 || !strings.Contains(mcpString(t, out.Data, "stdout"), "aarch64") {
		t.Fatalf("uname exec result = %+v", out)
	}
	if out := client.tool("vessel_exec", map[string]any{"instance": instID, "command": ""}); !out.IsError {
		t.Fatal("empty command should return isError")
	}
	if out := client.tool("vessel_exec", map[string]any{"instance": instID, "command": "true", "timeout_seconds": 601}); !out.IsError {
		t.Fatal("timeout above 600 should return isError")
	}

	// Live port publishing returns the actual bound endpoint.
	portOut := client.tool("vessel_add_port_mapping", map[string]any{"instance": instID, "guest_port": 8080})
	if portOut.IsError {
		t.Fatalf("live add port: %s", portOut.Text)
	}
	port := mcpObject(t, portOut.Data["port"], "live port")
	liveEndpoint := mcpString(t, port, "live_endpoint")
	host, portText, err := net.SplitHostPort(liveEndpoint)
	if err != nil || host != "127.0.0.1" || portText == "0" || portOut.Data["published_now"] != true {
		t.Fatalf("live port mapping = %+v err=%v", portOut.Data, err)
	}
	afterPort := mcpObject(t, portOut.Data["instance"], "instance after live port")
	runtime := mcpObject(t, afterPort["runtime"], "runtime")
	if len(mcpArray(t, runtime["published"], "runtime.published")) != 1 {
		t.Fatalf("runtime.published = %+v", runtime["published"])
	}
	// A running instance accepts live configuration changes but flags them pending.
	portID := mcpString(t, port, "id")
	removedLivePort := client.tool("vessel_remove_port_mapping", map[string]any{"instance": instID, "port_id": portID})
	if removedLivePort.IsError || removedLivePort.Data["was_running"] != true {
		t.Fatalf("remove live port = %+v", removedLivePort)
	}
	if len(mcpArray(t, mcpObject(t, mcpObject(t, removedLivePort.Data["instance"], "after live port")["runtime"], "runtime")["published"], "published")) != 0 {
		t.Fatal("live socket was not removed")
	}
	egress := client.tool("vessel_add_egress_rule", map[string]any{
		"instance": instID, "effect": "allow", "host": "example.com", "ports": []int{443},
	})
	if egress.IsError || egress.Data["restart_required"] != true {
		t.Fatalf("running egress add = %+v", egress)
	}
	hostDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostDir, "mounted.txt"), []byte("from-host-mount\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mountOut := client.tool("vessel_add_mount", map[string]any{
		"instance": instID, "host_path": hostDir, "guest_path": "/work",
	})
	if mountOut.IsError || mountOut.Data["restart_required"] != true {
		t.Fatalf("running mount add = %+v", mountOut)
	}
	// Before restart the newly mapped folder is not visible in the running guest.
	preRestart := client.tool("vessel_exec", map[string]any{"instance": instID, "command": "cat /work/mounted.txt 2>/dev/null || true"})
	if preRestart.IsError || strings.Contains(mcpString(t, preRestart.Data, "stdout"), "from-host-mount") {
		t.Fatalf("mount was unexpectedly visible before restart: %+v", preRestart)
	}

	// Snapshot and runtime pack produce real files and artifact records.
	snapOut := client.tool("vessel_snapshot_instance", map[string]any{"instance": "mcp-live"})
	if snapOut.IsError {
		t.Fatalf("snapshot: %s", snapOut.Text)
	}
	snapArt := mcpObject(t, snapOut.Data["artifact"], "snapshot artifact")
	if snapArt["kind"] != core.KindSnapshot || snapArt["exists"] != true || mcpNumber(t, snapArt, "size_bytes") <= 0 ||
		!strings.HasSuffix(mcpString(t, snapArt, "path"), ".snap") {
		t.Fatalf("snapshot artifact = %+v", snapArt)
	}
	packOut := client.tool("vessel_pack_runtime", map[string]any{"instance": instID})
	if packOut.IsError {
		t.Fatalf("pack runtime: %s", packOut.Text)
	}
	packArt := mcpObject(t, packOut.Data["artifact"], "runtime pack artifact")
	if packArt["kind"] != core.KindRuntime || packArt["exists"] != true || mcpNumber(t, packArt, "size_bytes") <= 0 ||
		!strings.HasSuffix(mcpString(t, packArt, "path"), ".vesselpack") {
		t.Fatalf("runtime pack artifact = %+v", packArt)
	}
	arts := client.tool("vessel_list_artifacts", map[string]any{})
	if arts.IsError || mcpNumber(t, arts.Data, "total") < 2 {
		t.Fatalf("list artifacts = %+v", arts)
	}
	imgs := client.tool("vessel_list_images", map[string]any{})
	if imgs.IsError || len(mcpArray(t, imgs.Data["images"], "images")) != 0 {
		t.Fatalf("fresh workspace images = %+v", imgs)
	}

	// Restart applies pending firewall/mount configuration and clears the flag.
	restarted := client.tool("vessel_restart_instance", map[string]any{"instance": instID})
	if restarted.IsError {
		t.Fatalf("restart: %s", restarted.Text)
	}
	restartedInst := mcpObject(t, restarted.Data["instance"], "restarted instance")
	if restarted.Data["restarted"] != true || restartedInst["running"] != true || restartedInst["restart_required"] != false {
		t.Fatalf("restart result = %+v", restarted.Data)
	}
	if len(mcpArray(t, restartedInst["ports"], "restarted ports")) != 0 || len(mcpArray(t, restartedInst["mounts"], "restarted mounts")) != 1 {
		t.Fatalf("restart config view = %+v", restartedInst)
	}
	mounted := client.tool("vessel_exec", map[string]any{"instance": instID, "command": "cat /work/mounted.txt"})
	if mounted.IsError || mounted.Data["stdout"] != "from-host-mount\n" || mounted.Data["exit_code"] != float64(0) {
		t.Fatalf("mounted file after restart = %+v", mounted)
	}
	if out := client.tool("vessel_exec", map[string]any{"instance": instID, "command": "echo should-fail > /work/mounted.txt"}); out.IsError || out.Data["exit_code"] == float64(0) {
		t.Fatalf("default read-only mount accepted a write: %+v", out)
	}
	if raw, err := os.ReadFile(filepath.Join(hostDir, "mounted.txt")); err != nil || string(raw) != "from-host-mount\n" {
		t.Fatalf("read-only host file changed: %q err=%v", raw, err)
	}

	// Stop is idempotent, and exec reports stopped instances as tool errors.
	stopped := client.tool("vessel_stop_instance", map[string]any{"instance": "mcp-live"})
	if stopped.IsError || stopped.Data["already_stopped"] != false {
		t.Fatalf("stop = %+v", stopped)
	}
	stoppedInst := mcpObject(t, stopped.Data["instance"], "stopped instance")
	if stoppedInst["running"] != false || mcpString(t, stoppedInst, "ip_address") != "172.30.0.1" {
		t.Fatalf("stopped instance view = %+v", stoppedInst)
	}
	stoppedAgain := client.tool("vessel_stop_instance", map[string]any{"instance": "mcp-live"})
	if stoppedAgain.IsError || stoppedAgain.Data["already_stopped"] != true {
		t.Fatalf("second stop = %+v", stoppedAgain)
	}
	if out := client.tool("vessel_exec", map[string]any{"instance": "mcp-live", "command": "echo nope"}); !out.IsError || !strings.Contains(out.Text, "未运行") {
		t.Fatalf("exec on stopped instance = %+v", out)
	}
	if out := client.tool("vessel_snapshot_instance", map[string]any{"instance": "mcp-live"}); !out.IsError || !strings.Contains(out.Text, "未运行") {
		t.Fatalf("snapshot on stopped instance = %+v", out)
	}

	// Start is idempotent as well; a running instance can be deleted directly.
	started := client.tool("vessel_start_instance", map[string]any{"instance": "mcp-live"})
	if started.IsError || started.Data["started"] != true || started.Data["already_running"] != false {
		t.Fatalf("start again = %+v", started)
	}
	startedAgain := client.tool("vessel_start_instance", map[string]any{"instance": "mcp-live"})
	if startedAgain.IsError || startedAgain.Data["already_running"] != true {
		t.Fatalf("idempotent start = %+v", startedAgain)
	}
	deleted := client.tool("vessel_delete_instance", map[string]any{"instance": instID})
	if deleted.IsError || deleted.Data["deleted"] != true || a.engine.Running(instID) {
		t.Fatalf("delete live instance = %+v running=%v", deleted, a.engine.Running(instID))
	}
	if _, err := os.Stat(mcpString(t, snapArt, "path")); err != nil {
		t.Fatalf("deleting instance removed snapshot artifact: %v", err)
	}
	listed := client.tool("vessel_list_instances", map[string]any{})
	if listed.IsError || len(mcpArray(t, listed.Data["instances"], "instances")) != 0 {
		t.Fatalf("instances after delete = %+v", listed)
	}
}

func TestMCPBuildImagePersistsAndCreateInstanceFromBuild(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	client := startVesselMCPForTest(t, a)

	// A failing RUN records diagnostics as a recoverable tool error.
	failed := client.tool("vessel_build_image", map[string]any{
		"name": "mcp-recipe", "vesselfile": "FROM vessel-base\nRUN echo broken >&2; exit 9\n",
	})
	if !failed.IsError || !strings.Contains(failed.Text, "构建 mcp-recipe 失败") || !strings.Contains(failed.Text, "构建记录 buildres-") {
		t.Fatalf("failed build outcome = %+v", failed)
	}
	if len(a.state.BuildRecipes) != 1 || len(a.state.BuildRecords) != 1 {
		t.Fatalf("failed build recipe/record counts = %d/%d", len(a.state.BuildRecipes), len(a.state.BuildRecords))
	}
	recipeID := a.state.BuildRecipes[0].ID
	failedRecord := a.state.BuildRecords[0]
	if failedRecord.Status != "failed" || failedRecord.Error == "" || !strings.Contains(failedRecord.Log, "RUN") {
		t.Fatalf("failed build record = %+v", failedRecord)
	}

	// Reusing the same recipe name updates that recipe and creates a new record.
	const vesselfile = "FROM vessel-base\nRUN echo mcp-built > /built.txt\nCMD [\"cat\", \"/built.txt\"]\n"
	built := client.tool("vessel_build_image", map[string]any{"name": "mcp-recipe", "vesselfile": vesselfile, "memory_mb": 512})
	if built.IsError {
		t.Fatalf("build image: %s", built.Text)
	}
	if built.Data["status"] != "success" || built.Data["recipe_id"] != recipeID || mcpString(t, built.Data, "recipe_name") != "mcp-recipe" {
		t.Fatalf("build metadata = %+v", built.Data)
	}
	buildID := mcpString(t, built.Data, "build_id")
	imageFile := mcpString(t, built.Data, "image_file")
	if !strings.HasPrefix(buildID, "buildres-") || built.Data["image_digest"] == "" || mcpNumber(t, built.Data, "image_size_bytes") <= 0 ||
		mcpNumber(t, built.Data, "steps") != 2 || built.Data["base"] != "vessel-base" {
		t.Fatalf("build result = %+v", built.Data)
	}
	if info, err := os.Stat(imageFile); err != nil || info.Size() != int64(mcpNumber(t, built.Data, "image_size_bytes")) {
		t.Fatalf("built image file missing/mismatched: %v %+v", err, info)
	}
	if len(a.state.BuildRecipes) != 1 || len(a.state.BuildRecords) != 2 || a.state.BuildRecipes[0].LastBuildID != buildID ||
		a.state.BuildRecords[1].Status != "success" {
		t.Fatalf("build persistence wrong: recipes=%+v records=%+v", a.state.BuildRecipes, a.state.BuildRecords)
	}
	persisted, err := a.store.Load()
	if err != nil || len(persisted.BuildRecords) != 2 || persisted.BuildRecords[1].ImageDigest == "" {
		t.Fatalf("build not persisted: %v records=%+v", err, persisted.BuildRecords)
	}
	if _, exists := built.Data["log"]; !exists {
		t.Fatalf("successful build omitted log: %+v", built.Data)
	}

	// The returned build_id can be launched directly; the image CMD runs and
	// leaves the instance usable for exec.
	created := client.tool("vessel_create_instance", map[string]any{"name": "built-node", "build_id": buildID})
	if created.IsError {
		t.Fatalf("create from build: %s", created.Text)
	}
	inst := mcpObject(t, created.Data["instance"], "build instance")
	instID := mcpString(t, inst, "id")
	t.Cleanup(func() { _ = a.engine.Stop(instID) })
	if inst["running"] != true || inst["image_ref"] != "" || inst["image_file"] != imageFile || !strings.Contains(mcpString(t, inst, "image_label"), "mcp-recipe") {
		t.Fatalf("instance from build = %+v", inst)
	}
	read := client.tool("vessel_exec", map[string]any{"instance": instID, "command": "cat /built.txt"})
	if read.IsError || read.Data["stdout"] != "mcp-built\n" || read.Data["exit_code"] != float64(0) {
		t.Fatalf("exec in built instance = %+v", read)
	}
	detail := client.tool("vessel_get_instance", map[string]any{"instance": instID})
	if detail.IsError {
		t.Fatalf("get built instance: %s", detail.Text)
	}
	detailInst := mcpObject(t, detail.Data["instance"], "built instance detail")
	startup, ok := detailInst["runtime"].(map[string]any)["startup"].(map[string]any)
	if !ok {
		t.Fatalf("built instance missing runtime.startup: %+v", detailInst["runtime"])
	}
	if cmd := mcpArray(t, startup["command"], "startup.command"); len(cmd) != 2 || cmd[0] != "cat" || startup["running"] != false || startup["exit_code"] != float64(0) {
		t.Fatalf("startup workload = %+v", startup)
	}
}

func TestMCPServiceCancellationInterruptsExec(t *testing.T) {
	a := newTestApp(t, core.DefaultState())
	client := startVesselMCPForTest(t, a)
	created := client.tool("vessel_create_instance", map[string]any{"name": "mcp-cancel", "memory_mb": 256})
	if created.IsError {
		t.Fatalf("create: %s", created.Text)
	}
	instID := mcpString(t, mcpObject(t, created.Data["instance"], "instance"), "id")
	t.Cleanup(func() { _ = a.engine.Stop(instID) })

	body := []byte(`{"jsonrpc":"2.0","id":9001,"method":"tools/call","params":{"name":"vessel_exec","arguments":{"instance":"mcp-cancel","command":"sleep 30","timeout_seconds":60}}}`)
	type rawReply struct {
		env vesselMCPRPCEnvelope
		err error
	}
	done := make(chan rawReply, 1)
	go func() {
		req, err := http.NewRequest(http.MethodPost, client.endpoint, bytes.NewReader(body))
		if err != nil {
			done <- rawReply{err: err}
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		httpReply, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
		if err != nil {
			done <- rawReply{err: err}
			return
		}
		defer httpReply.Body.Close()
		raw, err := io.ReadAll(httpReply.Body)
		if err != nil {
			done <- rawReply{err: err}
			return
		}
		var env vesselMCPRPCEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			done <- rawReply{err: fmt.Errorf("decode %s: %w", raw, err)}
			return
		}
		done <- rawReply{env: env}
	}()
	// Give the HTTP request time to enter the tool and start the guest sleep.
	time.Sleep(300 * time.Millisecond)
	client.notify("notifications/cancelled", map[string]any{"requestId": 9001, "reason": "test cancellation"})
	select {
	case reply := <-done:
		if reply.err != nil {
			t.Fatalf("cancelled call transport error: %v", reply.err)
		}
		if reply.env.Error == nil || reply.env.Error.Code != -32800 || string(reply.env.ID) != "9001" {
			t.Fatalf("cancelled call reply = %+v", reply.env)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("tools/call was not interrupted by notifications/cancelled")
	}
	// The instance stays healthy after its command was cancelled.
	alive := client.tool("vessel_exec", map[string]any{"instance": instID, "command": "printf still-alive"})
	if alive.IsError || alive.Data["stdout"] != "still-alive" || alive.Data["exit_code"] != float64(0) {
		t.Fatalf("exec after cancellation = %+v", alive)
	}
}

func freeLoopbackTestPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestMCPSettingsUIApplyDisableAndReportErrors(t *testing.T) {
	port := freeLoopbackTestPort(t)
	st := core.DefaultState()
	st.MCP = core.MCPSettings{Enabled: true, Port: port}
	a := newTestApp(t, st)
	a.startConfiguredMCPService()
	t.Cleanup(a.stopMCPService)
	if status := a.mcpStatus(); !status.Running || status.Port != port {
		t.Fatalf("configured MCP service did not start: %+v", status)
	}

	tt := ui.NewTester(testView(a), 1140, 900)
	a.openPage(pageSettings)
	settle(tt)
	for _, want := range []string{"MCP 服务", "启用本地 MCP 服务", "保存 MCP 设置", "运行中", "Streamable HTTP 端点：" + a.mcpStatus().Endpoint} {
		if !tt.HasText(want) {
			t.Fatalf("settings page missing %q; texts include %v", want, tt.Texts())
		}
	}

	// Disable through the same save routine used by the button.
	a.mcpEnabledDraft = false
	tt.Frame()
	if err := tt.Click("保存 MCP 设置"); err != nil {
		t.Fatalf("click save MCP settings: %v", err)
	}
	settle(tt)
	if a.mcpSaveErr != "" || a.state.MCP.Enabled || a.mcpStatus().Running {
		t.Fatalf("disable failed: state=%+v status=%+v saveErr=%q", a.state.MCP, a.mcpStatus(), a.mcpSaveErr)
	}
	disk, err := a.store.Load()
	if err != nil || disk.MCP.Enabled || disk.MCP.Port != port {
		t.Fatalf("disabled setting not persisted: %v %+v", err, disk.MCP)
	}
	if !tt.HasText("已停用") {
		t.Fatal("settings did not show disabled state")
	}

	// Invalid port is rejected without changing persisted configuration.
	a.mcpEnabledDraft = true
	a.mcpPortDraft = "70000"
	tt.Frame()
	if err := tt.Click("保存 MCP 设置"); err != nil {
		t.Fatalf("click save invalid MCP port: %v", err)
	}
	settle(tt)
	if a.mcpSaveErr == "" || !strings.Contains(a.mcpSaveErr, "1–65535") || a.state.MCP.Enabled || a.mcpStatus().Running {
		t.Fatalf("invalid port handling: saveErr=%q state=%+v status=%+v", a.mcpSaveErr, a.state.MCP, a.mcpStatus())
	}
	if !tt.HasText("无法保存 MCP 设置") {
		t.Fatal("settings did not render MCP validation error")
	}

	// Enable again on another free port; the real HTTP endpoint must answer.
	nextPort := freeLoopbackTestPort(t)
	a.mcpEnabledDraft = true
	a.mcpPortDraft = strconv.Itoa(nextPort)
	tt.Frame()
	if err := tt.Click("保存 MCP 设置"); err != nil {
		t.Fatalf("click save new MCP port: %v", err)
	}
	settle(tt)
	status := a.mcpStatus()
	if a.mcpSaveErr != "" || !a.state.MCP.Enabled || a.state.MCP.Port != nextPort || !status.Running || status.Port != nextPort {
		t.Fatalf("re-enable on %d failed: saveErr=%q state=%+v status=%+v", nextPort, a.mcpSaveErr, a.state.MCP, status)
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", nextPort))
	if err != nil {
		t.Fatalf("new MCP port not reachable: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"ok"`) {
		t.Fatalf("healthz status=%d body=%s", resp.StatusCode, raw)
	}
	disk, err = a.store.Load()
	if err != nil || !disk.MCP.Enabled || disk.MCP.Port != nextPort {
		t.Fatalf("enabled setting not persisted: %v %+v", err, disk.MCP)
	}

	// A port already occupied fails visibly, keeps the previous setting and
	// restores the previously working endpoint instead of taking MCP offline.
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	busyPort := occupied.Addr().(*net.TCPAddr).Port
	a.mcpPortDraft = strconv.Itoa(busyPort)
	tt.Frame()
	if err := tt.Click("保存 MCP 设置"); err != nil {
		t.Fatalf("click save busy MCP port: %v", err)
	}
	settle(tt)
	restored := a.mcpStatus()
	if a.mcpSaveErr == "" || !strings.Contains(a.mcpSaveErr, "127.0.0.1") ||
		!restored.Running || restored.Error != "" || restored.Port != nextPort ||
		!a.state.MCP.Enabled || a.state.MCP.Port != nextPort {
		t.Fatalf("busy port handling: saveErr=%q state=%+v status=%+v", a.mcpSaveErr, a.state.MCP, restored)
	}
	if !tt.HasText("无法保存 MCP 设置") {
		t.Fatal("busy port error not shown in settings")
	}
	disk, err = a.store.Load()
	if err != nil || !disk.MCP.Enabled || disk.MCP.Port != nextPort {
		t.Fatalf("failed save changed persisted setting: %v %+v", err, disk.MCP)
	}
	resp, err = http.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", nextPort))
	if err != nil {
		t.Fatalf("old endpoint not restored after busy port error: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restored old endpoint status=%d", resp.StatusCode)
	}
}
