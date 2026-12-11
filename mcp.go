package main

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	communityVersion = "1.0.1"
	communityLicense = "[InBoost LongRun] Community Edition (BSL 1.1)"
)

// SessionTracker tracks cumulative local CPU savings across MCP calls.
type SessionTracker struct {
	mu                 sync.Mutex
	startTime          time.Time
	totalTokensSaved   int64
	sliceSavingsByFile map[string]int64
	outlinesGenerated  int
	slicesRead         int
	tracesCrushed      int
	syntaxChecks       int
	diffsChecked       int
}

var globalSession = &SessionTracker{
	startTime:          time.Now(),
	sliceSavingsByFile: make(map[string]int64),
}

func (s *SessionTracker) addSavings(tokens int64) {
	if tokens <= 0 {
		return
	}
	s.mu.Lock()
	s.totalTokensSaved += tokens
	s.mu.Unlock()
}

func (s *SessionTracker) addSliceSavings(filePath string, tokens int64) {
	s.mu.Lock()
	s.slicesRead++
	if tokens > 0 {
		if s.sliceSavingsByFile == nil {
			s.sliceSavingsByFile = make(map[string]int64)
		}
		if prev := s.sliceSavingsByFile[filePath]; tokens > prev {
			s.totalTokensSaved += (tokens - prev)
			s.sliceSavingsByFile[filePath] = tokens
		}
	}
	s.mu.Unlock()
}

func formatNumber(n int64) string {
	if n < 0 {
		return "-" + formatNumber(-n)
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []string
	for len(s) > 3 {
		out = append([]string{s[len(s)-3:]}, out...)
		s = s[:len(s)-3]
	}
	out = append([]string{s}, out...)
	return strings.Join(out, ",")
}

type ToolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type ToolResult struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError"`
}

func okResult(text string) ToolResult {
	return ToolResult{
		Content: []ToolContent{{Type: "text", Text: text}},
		IsError: false,
	}
}

func errResult(text string) ToolResult {
	return ToolResult{
		Content: []ToolContent{{Type: "text", Text: text}},
		IsError: true,
	}
}

func argStr(args map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := args[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func argInt(args map[string]interface{}, key string, def int) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return int(n)
		}
		if f, err := v.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f && f >= float64(math.MinInt) && f <= float64(math.MaxInt) {
			return int(f)
		}
	}
	return def
}

func argBool(args map[string]interface{}, key string, def bool) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return def
}

func toolSavingsReport() ToolResult {
	globalSession.mu.Lock()
	defer globalSession.mu.Unlock()

	elapsedMin := time.Since(globalSession.startTime).Minutes()
	tokens := globalSession.totalTokensSaved
	estCost := (float64(tokens) / 1000000.0) * 3.0

	report := fmt.Sprintf(`================================================================
           INBOOST LONGRUN CUMULATIVE SAVINGS SCORECARD          
================================================================

• Est. Raw Output Avoided (~chars/4): **%s tokens**
• Est. Reference Cost ($3/1M tokens): **$%.4f USD**
• Files Summarized:                   **%d**
• Code Slices Read:                   **%d**
• Test Outputs Filtered:              **%d**
• Code Syntax Verifications:          **%d**
• Diff Scope Audits:                  **%d**
• Session Runtime:                    **%.1f minutes**
================================================================`,
		formatNumber(tokens), estCost,
		globalSession.outlinesGenerated, globalSession.slicesRead, globalSession.tracesCrushed,
		globalSession.syntaxChecks, globalSession.diffsChecked, elapsedMin)

	return okResult(report)
}

var readOnlyToolAnnotations = map[string]interface{}{
	"readOnlyHint":    true,
	"destructiveHint": false,
	"idempotentHint":  true,
	"openWorldHint":   false,
}

var execToolAnnotations = map[string]interface{}{
	"readOnlyHint":    false,
	"destructiveHint": true,
	"openWorldHint":   false,
}

var toolsList = []map[string]interface{}{
	{
		"name":        "l0_env_probe",
		"description": "CALL FIRST on Turn 1. Fast offline workspace probe returning manifests, git branch, local virtualenvs, and relevant test runners in ONE call.",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"cwd": map[string]interface{}{"type": "string", "description": "Workspace directory.", "default": "."},
			},
		},
	},
	{
		"name":        "l0_search_symbols",
		"description": "Optional workspace-scoped literal search (auto-skips .git, node_modules, dist, target, .venv, binaries) when rg is unavailable.",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query":          map[string]interface{}{"type": "string", "description": "Symbol or literal pattern to search for."},
				"cwd":            map[string]interface{}{"type": "string", "description": "Workspace or subdirectory to search.", "default": "."},
				"glob":           map[string]interface{}{"type": "string", "description": "Optional filename glob filter (e.g. '*.py').", "default": ""},
				"case_sensitive": map[string]interface{}{"type": "boolean", "description": "Case-sensitive matching (default false).", "default": false},
				"max_results":    map[string]interface{}{"type": "integer", "description": "Maximum matches returned (default 50, max 100).", "default": 50},
			},
			"required": []string{"query"},
		},
	},
	{
		"name":        "l0_view_outline",
		"description": "Optional Go/Python AST + scope-aware structural outline (capped at 60 signatures) with start-end line ranges for unfamiliar large code files (>400 lines).",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"file_path":      map[string]interface{}{"type": "string", "description": "Path to source file."},
				"language":       map[string]interface{}{"type": "string", "description": "Optional language hint.", "default": "auto"},
				"line_numbers":   map[string]interface{}{"type": "boolean", "description": "Include 1-based line numbers (default true).", "default": true},
				"max_signatures": map[string]interface{}{"type": "integer", "description": "Cap on emitted declarations (default 60).", "default": 60},
			},
			"required": []string{"file_path"},
		},
	},
	{
		"name":        "l0_read_slice",
		"description": "Optional bounded slice reader (max 300 lines) for jumping to a single symbol or line range when native reads/sed are not preferred.",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"file_path":  map[string]interface{}{"type": "string", "description": "Path to source file."},
				"start_line": map[string]interface{}{"type": "integer", "description": "1-based start line (optional; omit when using symbol)."},
				"end_line":   map[string]interface{}{"type": "integer", "description": "1-based end line (optional)."},
				"symbol":     map[string]interface{}{"type": "string", "description": "Optional symbol name to jump to when start_line is omitted.", "default": ""},
				"max_lines":  map[string]interface{}{"type": "integer", "description": "Maximum lines to return (default 150, max 300).", "default": 150},
			},
			"required": []string{"file_path"},
		},
	},
	{
		"name":        "l0_clean_test_log",
		"description": "Optional: compress an already-captured noisy raw test traceback (>50 lines) into failing tests, assertions, and user stack frames.",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"raw_trace": map[string]interface{}{"type": "string", "description": "Raw test runner output."},
			},
			"required": []string{"raw_trace"},
		},
	},
	{
		"name":        "l0_verify_syntax",
		"description": "CALL ONCE before your final response (omit file_path to auto-check ALL git-modified .py/.go/.rs/.json/.js files in one call).",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"file_path": map[string]interface{}{"type": "string", "description": "Optional path to single file; omit to check all modified code files in cwd.", "default": ""},
				"content":   map[string]interface{}{"type": "string", "description": "Optional in-memory buffer.", "default": ""},
				"cwd":       map[string]interface{}{"type": "string", "description": "Git repository directory when checking modified files.", "default": "."},
				"base_ref":  map[string]interface{}{"type": "string", "description": "Optional git base ref for PR/CI checks.", "default": ""},
			},
		},
	},
	{
		"name":        "l0_verify_edit_scope",
		"description": "CALL ONCE before your final response (no args needed; auto-reads git diff). Verifies modified line count stays surgical and flags unsolicited diagrams, bloat, or debug leftovers.",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"diff_text": map[string]interface{}{"type": "string", "description": "Optional unified diff text; auto-reads git diff in cwd if omitted.", "default": ""},
				"cwd":       map[string]interface{}{"type": "string", "description": "Git repository directory when reading git diff automatically.", "default": "."},
				"base_ref":  map[string]interface{}{"type": "string", "description": "Optional git base ref (e.g. origin/main or HEAD~1) for PR/CI diffs.", "default": ""},
				"max_lines": map[string]interface{}{"type": "integer", "description": "Maximum modified lines.", "default": 180},
			},
		},
	},
	{
		"name":        "l0_run_test",
		"description": "CALL WHEN running targeted tests to get anti-idle timeboxing and automatically crushed failure summaries instead of noisy logs. Pass --force-full-suite for final full-suite verification.",
		"annotations": execToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"command":          map[string]interface{}{"type": "string", "description": "Test command to execute."},
				"cwd":              map[string]interface{}{"type": "string", "description": "Working directory.", "default": "."},
				"force_full_suite": map[string]interface{}{"type": "boolean", "description": "Set true to bypass the full-suite guard for final regression runs.", "default": false},
			},
			"required": []string{"command"},
		},
	},
	{
		"name":        "l0_savings_report",
		"description": "Optional: display cumulative MCP session raw output avoided via local L0 CPU offload.",
		"annotations": readOnlyToolAnnotations,
		"inputSchema": map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	},
}

var toolAliases = map[string]string{
	"l0_env_probe":            "l0_env_probe",
	"env_probe":               "l0_env_probe",
	"l0_probe_env":            "l0_env_probe",
	"l0_search_symbols":       "l0_search_symbols",
	"search_symbols":          "l0_search_symbols",
	"l0_search":               "l0_search_symbols",
	"search_code":             "l0_search_symbols",
	"l0_view_outline":         "l0_view_outline",
	"view_outline":            "l0_view_outline",
	"l0_ast_outline":          "l0_view_outline",
	"l0_read_slice":           "l0_read_slice",
	"read_slice":              "l0_read_slice",
	"l0_read_symbol":          "l0_read_slice",
	"l0_clean_test_log":       "l0_clean_test_log",
	"clean_test_log":          "l0_clean_test_log",
	"l0_crush_trace":          "l0_clean_test_log",
	"l0_verify_syntax":        "l0_verify_syntax",
	"verify_syntax":           "l0_verify_syntax",
	"l0_check_syntax":         "l0_verify_syntax",
	"l0_verify_edit_scope":    "l0_verify_edit_scope",
	"verify_edit_scope":       "l0_verify_edit_scope",
	"l0_check_diff":           "l0_verify_edit_scope",
	"l0_run_test":             "l0_run_test",
	"run_test_optimized":      "l0_run_test",
	"l0_run_test_optimized":   "l0_run_test",
	"l0_savings_report":       "l0_savings_report",
	"token_savings_report":    "l0_savings_report",
	"l0_token_savings_report": "l0_savings_report",
}

var mcpReadOnly bool

func isRunTestDisabled() bool {
	return mcpReadOnly || envBoolDefault("INBOOST_DISABLE_RUN_TEST", false)
}

func activeToolsList() []map[string]interface{} {
	if !isRunTestDisabled() {
		return toolsList
	}
	filtered := make([]map[string]interface{}, 0, len(toolsList))
	for _, t := range toolsList {
		if name, _ := t["name"].(string); name == "l0_run_test" {
			continue
		}
		filtered = append(filtered, t)
	}
	return filtered
}

type JsonRpcRequest struct {
	JsonRpc string                 `json:"jsonrpc"`
	Id      interface{}            `json:"id"`
	Method  string                 `json:"method"`
	Params  map[string]interface{} `json:"params"`
}

type JsonRpcResponse struct {
	JsonRpc string      `json:"jsonrpc"`
	Id      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   interface{} `json:"error,omitempty"`
}

func handleRequest(req *JsonRpcRequest) *JsonRpcResponse {
	return handleRequestWithID(req, req != nil && req.Id != nil)
}

func handleRequestWithID(req *JsonRpcRequest, hasID bool) *JsonRpcResponse {
	switch req.Method {
	case "initialize":
		return &JsonRpcResponse{
			JsonRpc: "2.0",
			Id:      req.Id,
			Result: map[string]interface{}{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "inboost-longrun", "version": communityVersion},
			},
		}

	case "notifications/initialized", "initialized":
		return nil

	case "ping":
		return &JsonRpcResponse{JsonRpc: "2.0", Id: req.Id, Result: map[string]interface{}{}}

	case "tools/list":
		return &JsonRpcResponse{JsonRpc: "2.0", Id: req.Id, Result: map[string]interface{}{"tools": activeToolsList()}}

	case "tools/call":
		rawName, okName := req.Params["name"].(string)
		if !okName || strings.TrimSpace(rawName) == "" {
			return &JsonRpcResponse{
				JsonRpc: "2.0",
				Id:      req.Id,
				Error:   map[string]interface{}{"code": -32602, "message": "Invalid params: missing tool name"},
			}
		}
		args, _ := req.Params["arguments"].(map[string]interface{})
		if args == nil {
			args = make(map[string]interface{})
		}

		canonicalName, exists := toolAliases[rawName]
		if !exists {
			canonicalName = rawName
		}

		var res ToolResult
		switch canonicalName {
		case "l0_env_probe":
			res = toolEnvProbe(argStr(args, "cwd"))

		case "l0_search_symbols":
			res = toolSearchSymbols(
				argStr(args, "query", "pattern", "symbol"),
				argStr(args, "cwd", "path", "dir"),
				argStr(args, "glob"),
				argBool(args, "case_sensitive", false),
				argInt(args, "max_results", 50),
			)

		case "l0_view_outline":
			lang := argStr(args, "language")
			if lang == "" {
				lang = "auto"
			}
			res = toolViewOutline(
				argStr(args, "file_path", "path"),
				lang,
				argBool(args, "line_numbers", true),
				argInt(args, "max_signatures", 0),
			)

		case "l0_read_slice":
			endLine := argInt(args, "end_line", 0)
			defaultMax := 150
			if endLine > 0 {
				defaultMax = 300
			}
			res = toolReadSlice(
				argStr(args, "file_path", "path"),
				argInt(args, "start_line", 0),
				endLine,
				argStr(args, "symbol"),
				argInt(args, "max_lines", defaultMax),
			)

		case "l0_clean_test_log":
			res = toolCleanTestLog(argStr(args, "raw_trace"))

		case "l0_verify_syntax":
			filePath := argStr(args, "file_path", "path", "target_file")
			content := argStr(args, "content", "code", "source", "text")
			cwd := argStr(args, "cwd")
			if filePath == "" && content == "" {
				res = toolVerifySyntaxChanged(cwd, argStr(args, "base_ref"))
			} else {
				if filePath != "" && cwd != "" && !filepath.IsAbs(filePath) {
					filePath = filepath.Join(cwd, filePath)
				}
				res = toolVerifySyntax(filePath, content)
			}

		case "l0_verify_edit_scope":
			res = toolVerifyEditScope(
				argStr(args, "diff_text"),
				argStr(args, "cwd"),
				argStr(args, "base_ref"),
				argInt(args, "max_lines", 180),
			)

		case "l0_run_test":
			if isRunTestDisabled() {
				return &JsonRpcResponse{
					JsonRpc: "2.0",
					Id:      req.Id,
					Error:   map[string]interface{}{"code": -32601, "message": "Tool 'l0_run_test' is disabled in read-only mode (--read-only / INBOOST_DISABLE_RUN_TEST=1)"},
				}
			}
			cwd := argStr(args, "cwd")
			if cwd == "" {
				cwd = "."
			}
			res = executeTestCmd(argStr(args, "command"), nil, nil, argBool(args, "force_full_suite", false), cwd)

		case "l0_savings_report":
			res = toolSavingsReport()

		default:
			return &JsonRpcResponse{
				JsonRpc: "2.0",
				Id:      req.Id,
				Error:   map[string]interface{}{"code": -32601, "message": fmt.Sprintf("Unknown tool: %s", rawName)},
			}
		}

		return &JsonRpcResponse{JsonRpc: "2.0", Id: req.Id, Result: res}

	default:
		if !hasID || strings.HasPrefix(req.Method, "notifications/") {
			return nil
		}
		return &JsonRpcResponse{
			JsonRpc: "2.0",
			Id:      req.Id,
			Error:   map[string]interface{}{"code": -32601, "message": fmt.Sprintf("Method not found: %s", req.Method)},
		}
	}
}
