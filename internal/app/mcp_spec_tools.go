package app

import (
	"context"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

func (b *mcpBackend) registerSpecTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_apply_spec", Title: "应用声明式规格",
		Description: "应用 vessel.yaml 声明式规格：按名称创建或更新网络与实例（不删除未声明条目），start:true 的实例会被启动。",
		InputSchema: mcp.SchemaObject([]string{"yaml"}, map[string]any{
			"yaml": mcp.PropString("vessel.yaml 全文（networks / instances）"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *struct {
			YAML string `json:"yaml"`
		}) (any, error) {
			var result core.SpecApplyResult
			var applyErr error
			if uiErr := b.onUI(func() { result, applyErr = b.app.applySpecText(args.YAML) }); uiErr != nil {
				return nil, uiErr
			}
			if applyErr != nil {
				return nil, applyErr
			}
			return map[string]any{
				"created_networks":  result.CreatedNetworks,
				"updated_networks":  result.UpdatedNetworks,
				"created_instances": result.CreatedInstances,
				"updated_instances": result.UpdatedInstances,
			}, nil
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_export_spec", Title: "导出声明式规格", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "把当前工作区的网络与实例导出为 vessel.yaml 文本。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(ctx context.Context, args *struct{}) (any, error) {
			var text string
			var exportErr error
			if uiErr := b.onUI(func() { text, exportErr = core.ExportSpec(&b.app.state) }); uiErr != nil {
				return nil, uiErr
			}
			if exportErr != nil {
				return nil, exportErr
			}
			return map[string]any{"yaml": text}, nil
		}),
	})
}

func (b *mcpBackend) registerTemplateTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_list_templates", Title: "列出内置模板", Annotations: mcp.ReadOnlyAnnotations(),
		Description: "列出内置模板库（ID、名称、分类、说明与 vessel.yaml 内容）。",
		InputSchema: mcp.SchemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(ctx context.Context, args *struct{}) (any, error) {
			templates := core.Templates()
			out := make([]map[string]any, len(templates))
			for i, t := range templates {
				out[i] = map[string]any{
					"id": t.ID, "name": t.Name, "category": t.Category,
					"description": t.Description, "yaml": t.YAML,
				}
			}
			return map[string]any{"templates": out}, nil
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_apply_template", Title: "应用内置模板",
		Description: "按 ID 或名称应用一个内置模板（等价于应用其 vessel.yaml）。",
		InputSchema: mcp.SchemaObject([]string{"template"}, map[string]any{
			"template": mcp.PropString("模板 ID 或名称，先用 vessel_list_templates 查看"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *struct {
			Template string `json:"template"`
		}) (any, error) {
			tmpl, ok := core.FindTemplate(args.Template)
			if !ok {
				return nil, errTemplateNotFound(args.Template)
			}
			var result core.SpecApplyResult
			var applyErr error
			if uiErr := b.onUI(func() { result, applyErr = b.app.applySpecText(tmpl.YAML) }); uiErr != nil {
				return nil, uiErr
			}
			if applyErr != nil {
				return nil, applyErr
			}
			return map[string]any{
				"template":          tmpl.ID,
				"created_instances": result.CreatedInstances,
				"updated_instances": result.UpdatedInstances,
			}, nil
		}),
	})
}

func errTemplateNotFound(name string) error {
	return &templateError{name: name}
}

type templateError struct{ name string }

func (e *templateError) Error() string {
	return "模板不存在: " + e.name + "（用 vessel_list_templates 查看可用模板）"
}
