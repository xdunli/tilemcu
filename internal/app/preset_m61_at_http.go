//go:build !js

package app

// Ai-M61-32S AT 固件 HTTP 示例模板：CH32V303CBT6 通过 UART 控制外挂 M61，
// 使用 AT+HTTPCLIENTLINE 访问 HTTP 80 服务；at.http_request 只发起请求，
// at.http_poll 在主循环里非阻塞按行接收 JSON 并等待 OK/ERROR。

const m61ATHTTPChip = "CH32V303CBT6"

type m61ATHTTPSpec struct {
	ID          string
	Name        string
	Badge       string
	Description string
	Variables   []VarDef
	Blocks      []Block
	Edges       []Edge
}

func m61ATHTTPDemoSpecs() []m61ATHTTPSpec {
	edge := func(id, from, fromPort, to, toPort string) Edge {
		return Edge{ID: id, From: from, FromPort: fromPort, To: to, ToPort: toPort}
	}
	blk := func(id, typ, label string, x, y float32, params map[string]string) Block {
		return Block{ID: id, Type: typ, Label: label, X: x, Y: y, Params: params}
	}

	b := []Block{
		blk("b1", "uart.init", "M61 AT 串口 USART2 (PA2/PA3 115200)", 40, 40, map[string]string{
			"instance": "USART2", "baud": "115200", "tx": "PA2", "rx": "PA3",
		}),
		blk("b2", "at.command", "M61 AT 握手", 40, 110, map[string]string{
			"instance": "USART2", "command": "AT", "expect": "OK", "timeout_ms": "1000",
			"variable": "m61_ready", "response": "m61_resp",
		}),
		blk("b3", "at.command", "开启上电自动重连 AT+WAUTOCONN=1", 40, 180, map[string]string{
			"instance": "USART2", "command": "AT+WAUTOCONN=1", "expect": "OK", "timeout_ms": "3000",
			"variable": "m61_autoconn", "response": "m61_resp",
		}),
		blk("b4", "at.command", "BluFi 配网模式 AT+WCONFIG=2（未用可删除）", 40, 250, map[string]string{
			"instance": "USART2", "command": "AT+WCONFIG=2", "expect": "OK", "timeout_ms": "3000",
			"variable": "m61_blufi", "response": "m61_resp",
		}),
		blk("b5", "flow.loop", "主循环：每 5 秒查询控制状态并回写遥测", 40, 330, map[string]string{
			"condition": "1",
		}),
		blk("b6", "at.http_request", "查询云端控制 JSON /get_control.php（非阻塞）", 300, 330, map[string]string{
			"instance": "USART2", "host": "waterbox.mybug.cn", "port": "80",
			"path": "/get_control.php", "timeout_ms": "5000", "variable": "http_started",
		}),
		blk("b7", "flow.set", "重置轮询状态 http_done=0", 560, 330, map[string]string{
			"variable": "http_done", "value": "0",
		}),
		blk("b8", "flow.loop", "等待 HTTP 响应完成（不阻塞按键）", 820, 330, map[string]string{
			"condition": "http_done == 0",
		}),
		blk("b9", "at.http_poll", "轮询 JSON 响应（0=等待 1=成功 -1=失败）", 1080, 330, map[string]string{
			"instance": "USART2", "response": "http_resp", "variable": "http_done",
		}),
		blk("b10", "flow.delay", "让出主循环 20 ms", 1340, 330, map[string]string{
			"ms": "20",
		}),
		blk("b11", "flow.if", "控制 JSON 已收到？", 300, 520, map[string]string{
			"condition": "http_done == 1",
		}),
		blk("b12", "at.http_request", "上报传感器数据 /post_data.php?temp=25.0&tds=300&turb=12&ph=7.2&status=1", 560, 520, map[string]string{
			"instance": "USART2", "host": "waterbox.mybug.cn", "port": "80",
			"path":       "/post_data.php?temp=25.0&tds=300&turb=12&ph=7.2&status=1",
			"timeout_ms": "5000", "variable": "http_started",
		}),
		blk("b13", "flow.set", "重置上报轮询状态 http_done=0", 820, 520, map[string]string{
			"variable": "http_done", "value": "0",
		}),
		blk("b14", "flow.loop", "等待上报响应完成", 1080, 520, map[string]string{
			"condition": "http_done == 0",
		}),
		blk("b15", "at.http_poll", "轮询上报 JSON 响应", 1340, 520, map[string]string{
			"instance": "USART2", "response": "http_resp", "variable": "http_done",
		}),
		blk("b16", "flow.delay", "让出主循环 20 ms", 1600, 520, map[string]string{
			"ms": "20",
		}),
		blk("b17", "flow.delay", "采集周期 5000 ms", 300, 700, map[string]string{
			"ms": "5000",
		}),
	}
	e := []Edge{
		edge("e1", "b1", "out", "b2", "in"),
		edge("e2", "b2", "out", "b3", "in"),
		edge("e3", "b3", "out", "b4", "in"),
		edge("e4", "b4", "out", "b5", "in"),
		edge("e5", "b5", "body", "b6", "in"),
		edge("e6", "b6", "out", "b7", "in"),
		edge("e7", "b7", "out", "b8", "in"),
		edge("e8", "b8", "body", "b9", "in"),
		edge("e9", "b9", "out", "b10", "in"),
		edge("e10", "b8", "exit", "b11", "in"),
		edge("e11", "b11", "true", "b12", "in"),
		edge("e12", "b12", "out", "b13", "in"),
		edge("e13", "b13", "out", "b14", "in"),
		edge("e14", "b14", "body", "b15", "in"),
		edge("e15", "b15", "out", "b16", "in"),
		edge("e16", "b11", "next", "b17", "in"),
	}

	return []m61ATHTTPSpec{{
		ID:          "m61-at-http-waterbox",
		Name:        "Ai-M61-32S AT HTTP 云端测控（查询控制 + 上报数据 + BluFi 配网）",
		Badge:       "M61 AT HTTP",
		Description: "CH32V303CBT6 + Ai-M61-32S AT 固件（MounRiver / RISC-V 导出）示例：USART2/PA2/PA3 115200 连接 M61，AT 握手后开启 AT+WAUTOCONN=1 并演示 AT+WCONFIG=2 BluFi 配网；主循环用 at.http_request 非阻塞发起 AT+HTTPCLIENTLINE（HTTP 80），at.http_poll 在等待循环中按行接收 512 字节响应缓存 JSON 并等待 OK/ERROR，轮询等待期间可继续响应按键。默认访问水盒项目 waterbox.mybug.cn 的 /get_control.php 与 /post_data.php（阈值查询将 path 改为 /get_judgment.php，传感器/事件上报或本地参数回写按实际云接口拼参数到 path），可按实际云平台地址、字段和事件修改。",
		Variables: []VarDef{
			{Name: "m61_ready", Type: "int", Init: "0", Comment: "M61 AT 握手结果 1=成功"},
			{Name: "m61_autoconn", Type: "int", Init: "0", Comment: "AT+WAUTOCONN=1 开启结果"},
			{Name: "m61_blufi", Type: "int", Init: "0", Comment: "AT+WCONFIG=2 BluFi 配网模式结果（按需启用）"},
			{Name: "http_started", Type: "int", Init: "0", Comment: "AT HTTP 请求已发起 1=成功"},
			{Name: "http_done", Type: "int", Init: "0", Comment: "AT HTTP 轮询状态 0=等待中 1=成功 -1=超时/错误"},
		},
		Blocks: b,
		Edges:  e,
	}}
}

func buildM61ATHTTPProject(spec m61ATHTTPSpec) *Project {
	p := NewProject(spec.ID, m61ATHTTPChip)
	p.Description = spec.Description
	p.Settings.TargetPlatform = "mounriver"
	p.Variables = append([]VarDef{}, spec.Variables...)
	r := p.Main()
	idByBlock := map[string]string{}
	for _, b := range spec.Blocks {
		cp := b
		oldID := cp.ID
		cp.ID = ""
		added := p.AddBlock(r, cp.Type, cp.X, cp.Y)
		if added == nil {
			continue
		}
		added.Label = cp.Label
		for k, v := range cp.Params {
			added.Params[k] = v
		}
		idByBlock[oldID] = added.ID
	}
	for _, e := range spec.Edges {
		from, okF := idByBlock[e.From]
		to, okT := idByBlock[e.To]
		if !okF || !okT {
			continue
		}
		p.AddEdge(r, from, e.FromPort, to, e.ToPort)
	}
	p.NormalizeVariables()
	p.AutoLayoutAll()
	return p
}

func init() {
	for _, spec := range m61ATHTTPDemoSpecs() {
		s := spec
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID:          s.ID,
			Name:        s.Name,
			Category:    TemplateCategoryProjects,
			Badge:       s.Badge,
			Chip:        m61ATHTTPChip,
			Description: s.Description,
			Build:       func() *Project { return buildM61ATHTTPProject(s) },
		})
	}
}
