package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLightweightMCPToolsSurface(t *testing.T) {
	if len(toolsList) != 9 {
		t.Fatalf("expected exactly 9 Lightweight passive L0 MCP tools, got %d", len(toolsList))
	}

	resp := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      1,
		Method:  "tools/list",
	})
	if resp == nil || resp.Error != nil {
		t.Fatalf("tools/list failed: %+v", resp)
	}

	raw, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}

	expected := map[string]bool{
		"l0_env_probe":         true,
		"l0_search_symbols":    true,
		"l0_view_outline":      true,
		"l0_read_slice":        true,
		"l0_clean_test_log":    true,
		"l0_verify_syntax":     true,
		"l0_verify_edit_scope": true,
		"l0_run_test":          true,
		"l0_savings_report":    true,
	}
	seen := make(map[string]bool, len(expected))
	if len(parsed.Tools) != len(expected) {
		t.Fatalf("expected %d tools, got %d", len(expected), len(parsed.Tools))
	}
	for _, tool := range parsed.Tools {
		if !expected[tool.Name] {
			t.Fatalf("unexpected tool exposed: %s", tool.Name)
		}
		if seen[tool.Name] {
			t.Fatalf("duplicate tool exposed: %s", tool.Name)
		}
		seen[tool.Name] = true
	}
}

func TestOutlineWithLineNumbersAndNoThrottling(t *testing.T) {
	tmp := t.TempDir()
	sample := filepath.Join(tmp, "sample.py")
	src := strings.Join([]string{
		"import os",
		"",
		"class Service:",
		"    def __init__(self):",
		"        self.x = 1",
		"",
		"    async def fetch(self, item_id: str):",
		"        return item_id",
		"",
		"def helper():",
		"    return 42",
	}, "\n")
	if err := os.WriteFile(sample, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 20; i++ {
		resp := handleRequest(&JsonRpcRequest{
			JsonRpc: "2.0",
			Id:      i + 1,
			Method:  "tools/call",
			Params: map[string]interface{}{
				"name":      "l0_view_outline",
				"arguments": map[string]interface{}{"file_path": sample},
			},
		})
		if resp == nil || resp.Error != nil {
			t.Fatalf("call %d failed: %+v", i+1, resp)
		}
		res, ok := resp.Result.(ToolResult)
		if !ok || res.IsError {
			t.Fatalf("call %d returned error (must not throttle passive outline): %+v", i+1, resp.Result)
		}
		txt := res.Content[0].Text
		if !strings.Contains(txt, "    3: class Service:") || !strings.Contains(txt, "    7:     async def fetch(") {
			t.Fatalf("expected 1-based line numbers in outline, got:\n%s", txt)
		}
	}
}

func TestCleanTestLogMultiFailure(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&b, "    /usr/lib/python3/site-packages/_pytest/runner.py:%d: noise\n", i+1)
	}
	b.WriteString("app/service.py:42: in process\n")
	b.WriteString("app/validator.py:19: in validate\n")
	b.WriteString("FAILED tests/test_a.py::test_one - AssertionError\n")
	b.WriteString("FAILED tests/test_b.py::test_two - ValueError\n")
	b.WriteString("E   assert 1 == 2\n")
	b.WriteString("E   assert 'a' == 'b'\n")

	res := toolCleanTestLog(b.String())
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "test_one") || !strings.Contains(txt, "test_two") {
		t.Fatalf("expected both failure headers preserved, got:\n%s", txt)
	}
	if !strings.Contains(txt, "app/service.py:42") || !strings.Contains(txt, "app/validator.py:19") {
		t.Fatalf("expected user frames preserved, got:\n%s", txt)
	}
	if strings.Contains(txt, "/site-packages/_pytest/") {
		t.Fatalf("expected framework site-packages frames stripped, got:\n%s", txt)
	}
}

func TestVerifySyntaxPolyglot(t *testing.T) {
	// Valid & invalid JSON
	if res := toolVerifySyntax("cfg.json", `{"ok": true}`); res.IsError {
		t.Fatalf("valid JSON failed: %s", res.Content[0].Text)
	}
	if res := toolVerifySyntax("cfg.json", `{"ok": }`); !res.IsError {
		t.Fatalf("invalid JSON should fail")
	}

	// Valid & invalid Go
	if res := toolVerifySyntax("main.go", "package main\nfunc f() {}\n"); res.IsError {
		t.Fatalf("valid Go failed: %s", res.Content[0].Text)
	}
	if res := toolVerifySyntax("main.go", "package main\nfunc f( {}\n"); !res.IsError {
		t.Fatalf("invalid Go should fail")
	}

	// Valid & invalid Python (if python3/python available)
	if _, err := exec.LookPath("python3"); err == nil {
		if res := toolVerifySyntax("app.py", "def ok():\n    return 1\n"); res.IsError {
			t.Fatalf("valid Python failed: %s", res.Content[0].Text)
		}
		if res := toolVerifySyntax("app.py", "def broken(:\n    return 1\n"); !res.IsError {
			t.Fatalf("invalid Python should fail")
		}
	}
}

func TestVerifyEditScopeExplicitAndGitDir(t *testing.T) {
	smallDiff := "--- a/foo.py\n+++ b/foo.py\n@@ -1 +1 @@\n-a = 1\n+a = 2\n"
	if res := toolVerifyEditScope(smallDiff, "", "", 180); res.IsError {
		t.Fatalf("small diff should pass: %s", res.Content[0].Text)
	}

	var big strings.Builder
	big.WriteString("--- a/foo.py\n+++ b/foo.py\n")
	for i := 0; i < 20; i++ {
		big.WriteString("+x = 1\n")
	}
	if res := toolVerifyEditScope(big.String(), "", "", 10); !res.IsError {
		t.Fatalf("diff exceeding maxLines=10 should return IsError=true")
	}

	// Automatic git diff via cwd
	repo := t.TempDir()
	run := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	target := filepath.Join(repo, "app.py")
	if err := os.WriteFile(target, []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "app.py")
	run("commit", "-q", "-m", "init")

	if err := os.WriteFile(target, []byte("x = 2\ny = 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := toolVerifyEditScope("", repo, "", 180)
	if res.IsError || !strings.Contains(res.Content[0].Text, "3 lines modified") {
		t.Fatalf("expected git auto-diff to report 3 lines modified (+2/-1), got: %+v", res)
	}
}

func TestBaseRefScopeAndCheckChanged(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	target := filepath.Join(repo, "app.py")
	if err := os.WriteFile(target, []byte("def ok():\n    return 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "app.py")
	run("commit", "-q", "-m", "init")

	// Second commit with clean working tree (simulates PR / CI checkout)
	if err := os.WriteFile(target, []byte("def ok():\n    return 2\n\ndef two():\n    return 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "app.py")
	run("commit", "-q", "-m", "second")

	res := toolVerifyEditScope("", repo, "HEAD~1", 180)
	if res.IsError || !strings.Contains(res.Content[0].Text, "5 lines modified") {
		t.Fatalf("expected HEAD~1..HEAD diff to report 5 lines modified (+4/-1), got: %+v", res)
	}
	if rc := runCLICheck([]string{"--changed", "--base", "HEAD~1", repo}); rc != 0 {
		t.Fatalf("expected runCLICheck --changed --base HEAD~1 to pass on valid committed python, got rc=%d", rc)
	}

	// Third commit with broken Python syntax
	if err := os.WriteFile(target, []byte("def broken(:\n    return 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "app.py")
	run("commit", "-q", "-m", "break syntax")
	if rc := runCLICheck([]string{"--changed", "--base", "HEAD~1", repo}); rc == 0 {
		t.Fatalf("expected runCLICheck --changed --base HEAD~1 to fail on broken committed python")
	}
}

func TestRunTestPassFailAndGuards(t *testing.T) {
	if res := toolRunTest("", "."); !res.IsError {
		t.Fatalf("empty command must fail")
	}
	if res := toolRunTest("pytest", "."); !res.IsError || !strings.Contains(res.Content[0].Text, "Full-Suite Guard") {
		t.Fatalf("unconstrained pytest should be blocked, got: %+v", res)
	}
	if res := toolRunTest("echo hello", "."); res.IsError || !strings.Contains(res.Content[0].Text, "PASSED") {
		t.Fatalf("simple command should pass, got: %+v", res)
	}
	if res := toolRunTest("echo 'FAILED test_x' && exit 1", "."); !res.IsError || !strings.Contains(res.Content[0].Text, "Tests FAILED") {
		t.Fatalf("failing command should return crushed failure, got: %+v", res)
	}
}

func TestSavingsReportZeroArgs(t *testing.T) {
	for _, args := range []map[string]interface{}{nil, {}} {
		resp := handleRequest(&JsonRpcRequest{
			JsonRpc: "2.0",
			Id:      99,
			Method:  "tools/call",
			Params: map[string]interface{}{
				"name":      "l0_savings_report",
				"arguments": args,
			},
		})
		if resp == nil || resp.Error != nil {
			t.Fatalf("0-arg l0_savings_report failed: %+v", resp)
		}
		res, ok := resp.Result.(ToolResult)
		if !ok || res.IsError || !strings.Contains(res.Content[0].Text, "SCORECARD") {
			t.Fatalf("unexpected l0_savings_report output: %+v", resp.Result)
		}
	}
}

func TestEnvProbeZeroArgsAndManifests(t *testing.T) {
	// 0-arg MCP call
	for _, args := range []map[string]interface{}{nil, {}} {
		resp := handleRequest(&JsonRpcRequest{
			JsonRpc: "2.0",
			Id:      101,
			Method:  "tools/call",
			Params: map[string]interface{}{
				"name":      "l0_env_probe",
				"arguments": args,
			},
		})
		if resp == nil || resp.Error != nil {
			t.Fatalf("0-arg l0_env_probe failed: %+v", resp)
		}
		res, ok := resp.Result.(ToolResult)
		if !ok || res.IsError || !strings.Contains(res.Content[0].Text, "Manifests:") {
			t.Fatalf("unexpected l0_env_probe output: %+v", resp.Result)
		}
	}

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "pyproject.toml"), []byte("[project]\nname='m'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := toolEnvProbe(tmp)
	if res.IsError {
		t.Fatalf("toolEnvProbe failed: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "go.mod") || !strings.Contains(txt, "pyproject.toml") {
		t.Fatalf("expected detected manifests in probe output, got:\n%s", txt)
	}
}

func TestReadSliceLineRangeSymbolCapAndSecretGuard(t *testing.T) {
	tmp := t.TempDir()
	envFile := filepath.Join(tmp, ".env")
	if err := os.WriteFile(envFile, []byte("SECRET=123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := toolReadSlice(envFile, 1, 10, "", 50); !res.IsError {
		t.Fatalf("expected .env to be blocked by secret guard")
	}

	binFile := filepath.Join(tmp, "blob.bin")
	if err := os.WriteFile(binFile, []byte{0x01, 0x00, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}
	if res := toolReadSlice(binFile, 1, 10, "", 50); !res.IsError {
		t.Fatalf("expected binary file to be rejected")
	}

	pyFile := filepath.Join(tmp, "mod.py")
	var lines []string
	for i := 1; i <= 50; i++ {
		if i == 25 {
			lines = append(lines, "def target_fn(x):")
		} else if i == 26 {
			lines = append(lines, "    return x + 1")
		} else {
			lines = append(lines, fmt.Sprintf("val_%d = %d", i, i))
		}
	}
	if err := os.WriteFile(pyFile, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	// Symbol jump
	resSym := toolReadSlice(pyFile, 0, 0, "target_fn", 10)
	if resSym.IsError || !strings.Contains(resSym.Content[0].Text, "   25: def target_fn(x):") {
		t.Fatalf("expected symbol jump to line 25, got:\n%s", resSym.Content[0].Text)
	}

	// Capped range
	resCap := toolReadSlice(pyFile, 1, 40, "", 5)
	if resCap.IsError || !strings.Contains(resCap.Content[0].Text, "[lines 1..5 of 50]") || !strings.Contains(resCap.Content[0].Text, "capped at 5 lines") {
		t.Fatalf("expected capped slice 1..5, got:\n%s", resCap.Content[0].Text)
	}
}

func TestSearchSymbolsScopedExclusionsAndCap(t *testing.T) {
	if res := toolSearchSymbols("needle", "/", "", false, 10); !res.IsError {
		t.Fatalf("expected root / search to be refused")
	}

	tmp := t.TempDir()
	for _, sub := range []string{".git", "node_modules", "src"} {
		if err := os.MkdirAll(filepath.Join(tmp, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(tmp, ".git", "config"), []byte("needle_in_git\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "node_modules", "pkg.js"), []byte("needle_in_nm\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, ".env"), []byte("needle_in_env\n"), 0o600)
	_ = os.WriteFile(filepath.Join(tmp, "src", "app.py"), []byte("def find_needle():\n    return 'needle_ok'\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "src", "other.txt"), []byte("needle_txt\n"), 0o644)

	res := toolSearchSymbols("needle", tmp, "*.py", false, 1)
	if res.IsError {
		t.Fatalf("search failed: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "src/app.py:1:") {
		t.Fatalf("expected match in src/app.py:1, got:\n%s", txt)
	}
	if strings.Contains(txt, ".git") || strings.Contains(txt, "node_modules") || strings.Contains(txt, ".env") || strings.Contains(txt, "other.txt") {
		t.Fatalf("unexpected excluded/non-glob match in:\n%s", txt)
	}
	if !strings.Contains(txt, "capped at 1") {
		t.Fatalf("expected cap notice at max_results=1, got:\n%s", txt)
	}
}

func TestTriggerFirstDescriptions(t *testing.T) {
	anchors := map[string]bool{
		"l0_env_probe":         true,
		"l0_run_test":          true,
		"l0_verify_syntax":     true,
		"l0_verify_edit_scope": true,
	}
	for _, tool := range toolsList {
		name, _ := tool["name"].(string)
		desc, _ := tool["description"].(string)
		if anchors[name] {
			if !strings.HasPrefix(desc, "CALL ") {
				t.Fatalf("expected anchor tool %s to start with 'CALL ', got %q", name, desc)
			}
		} else if !strings.HasPrefix(desc, "Optional") {
			t.Fatalf("expected on-demand tool %s to start with 'Optional', got %q", name, desc)
		}
	}
}

func TestVerifySyntaxZeroArgsAllChanged(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")

	pyFile := filepath.Join(repo, "mod.py")
	goFile := filepath.Join(repo, "mod.go")
	txtFile := filepath.Join(repo, "notes.txt")
	_ = os.WriteFile(pyFile, []byte("def f():\n    return 1\n"), 0o644)
	_ = os.WriteFile(goFile, []byte("package main\nfunc f() {}\n"), 0o644)
	_ = os.WriteFile(txtFile, []byte("hello\n"), 0o644)
	run("add", "mod.py", "mod.go", "notes.txt")
	run("commit", "-q", "-m", "init")

	// Modify all 3 files validly
	_ = os.WriteFile(pyFile, []byte("def f():\n    return 2\n"), 0o644)
	_ = os.WriteFile(goFile, []byte("package main\nfunc f() int { return 2 }\n"), 0o644)
	_ = os.WriteFile(txtFile, []byte("updated doc\n"), 0o644)

	resp := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      201,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "l0_verify_syntax",
			"arguments": map[string]interface{}{"cwd": repo},
		},
	})
	if resp == nil || resp.Error != nil {
		t.Fatalf("0-arg l0_verify_syntax failed: %+v", resp)
	}
	res := resp.Result.(ToolResult)
	if res.IsError || !strings.Contains(res.Content[0].Text, "2 modified code file(s)") || strings.Contains(res.Content[0].Text, "notes.txt") {
		t.Fatalf("expected 2 code files checked and notes.txt skipped, got:\n%s", res.Content[0].Text)
	}

	// Break Python syntax
	_ = os.WriteFile(pyFile, []byte("def broken(:\n    return 2\n"), 0o644)
	respBad := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      202,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "l0_verify_syntax",
			"arguments": map[string]interface{}{"cwd": repo},
		},
	})
	resBad := respBad.Result.(ToolResult)
	if !resBad.IsError {
		t.Fatalf("expected 0-arg l0_verify_syntax to fail when mod.py has syntax error")
	}
}

func TestOutlineDefaultCapAndNonCodeSkip(t *testing.T) {
	tmp := t.TempDir()
	txtFile := filepath.Join(tmp, "README.txt")
	_ = os.WriteFile(txtFile, []byte("Just some notes\n"), 0o644)
	resDoc := toolViewOutline(txtFile, "auto", true, 0)
	if resDoc.IsError || !strings.Contains(resDoc.Content[0].Text, "Non-code file") {
		t.Fatalf("expected non-code skip note, got:\n%s", resDoc.Content[0].Text)
	}

	bigPy := filepath.Join(tmp, "big.py")
	var b strings.Builder
	for i := 1; i <= 120; i++ {
		fmt.Fprintf(&b, "def fn_%d():\n    return %d\n", i, i)
	}
	_ = os.WriteFile(bigPy, []byte(b.String()), 0o644)
	resBig := toolViewOutline(bigPy, "auto", true, 0)
	if resBig.IsError {
		t.Fatalf("unexpected outline error: %+v", resBig)
	}
	outTxt := resBig.Content[0].Text
	if !strings.Contains(outTxt, "60 additional declarations omitted") || strings.Contains(outTxt, "Token Savings:") {
		t.Fatalf("expected default 60-signature cap and no verbose boilerplate footer, got:\n%s", outTxt)
	}
}

func TestEnvProbeCompactStackFiltering(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "pyproject.toml"), []byte("[project]\nname='x'\n"), 0o644)
	res := toolEnvProbe(tmp)
	if res.IsError {
		t.Fatalf("toolEnvProbe failed: %+v", res)
	}
	txt := res.Content[0].Text
	if len(txt) >= 600 {
		t.Fatalf("expected compact env probe (<600B), got %dB:\n%s", len(txt), txt)
	}
	if strings.Contains(txt, "cargo") || strings.Contains(txt, "rustfmt") || strings.Contains(txt, "/usr/bin/") {
		t.Fatalf("expected stack-aware probe without unrelated tools or full /usr/bin paths, got:\n%s", txt)
	}
}

func TestSecretGuardSymlinksAndExpandedPaths(t *testing.T) {
	tmp := t.TempDir()
	envFile := filepath.Join(tmp, ".env")
	_ = os.WriteFile(envFile, []byte("export API_KEY=supersecret123\n"), 0o600)

	// Symlink bypass attempt
	linkPy := filepath.Join(tmp, "leak.py")
	if err := os.Symlink(envFile, linkPy); err == nil {
		if res := toolReadSlice(linkPy, 1, 10, "", 10); !res.IsError {
			t.Fatalf("expected toolReadSlice to block symlink to .env")
		}
		if res := toolViewOutline(linkPy, "auto", true, 10); !res.IsError {
			t.Fatalf("expected toolViewOutline to block symlink to .env")
		}
		if res := toolVerifySyntax(linkPy, ""); !res.IsError {
			t.Fatalf("expected toolVerifySyntax to block symlink to .env")
		}
		if res := toolSearchSymbols("supersecret123", tmp, "", false, 10); strings.Contains(res.Content[0].Text, "leak.py") || !strings.Contains(res.Content[0].Text, "0 files scanned") {
			t.Fatalf("expected toolSearchSymbols to skip symlinked .env, got:\n%s", res.Content[0].Text)
		}
	}

	// Direct .env in outline & verify_syntax
	if res := toolViewOutline(envFile, "auto", true, 10); !res.IsError {
		t.Fatalf("expected toolViewOutline to block .env directly")
	}

	// Expanded credential stores
	awsDir := filepath.Join(tmp, ".aws")
	_ = os.MkdirAll(awsDir, 0o700)
	awsCreds := filepath.Join(awsDir, "credentials")
	_ = os.WriteFile(awsCreds, []byte("[default]\naws_secret_access_key=abc\n"), 0o600)
	npmrc := filepath.Join(tmp, ".npmrc")
	_ = os.WriteFile(npmrc, []byte("//registry.npmjs.org/:_authToken=tok\n"), 0o600)
	credsJSON := filepath.Join(tmp, "credentials.json")
	_ = os.WriteFile(credsJSON, []byte(`{"private_key":"secret"}`), 0o600)
	secretsYAML := filepath.Join(tmp, "secrets.yaml")
	_ = os.WriteFile(secretsYAML, []byte("token: xyz\n"), 0o600)

	for _, p := range []string{awsCreds, npmrc, credsJSON, secretsYAML} {
		if res := toolReadSlice(p, 1, 10, "", 10); !res.IsError {
			t.Fatalf("expected secret guard to block %s", p)
		}
	}
}

func TestGitOptionInjectionBlocked(t *testing.T) {
	tmp := t.TempDir()
	outTarget := filepath.Join(tmp, "pwned.txt")

	resScope := toolVerifyEditScope("", tmp, "--output="+outTarget, 100)
	if !resScope.IsError {
		t.Fatalf("expected toolVerifyEditScope to reject option-like base_ref")
	}
	if _, err := os.Stat(outTarget); err == nil {
		t.Fatalf("git diff --output created file %s!", outTarget)
	}

	resSyntax := toolVerifySyntaxChanged(tmp, "--ext-diff")
	if !resSyntax.IsError {
		t.Fatalf("expected toolVerifySyntaxChanged to reject option-like base_ref")
	}
}

func TestVerifySyntaxUnsupportedExtensionSkipped(t *testing.T) {
	tmp := t.TempDir()
	tsFile := filepath.Join(tmp, "bad.ts")
	_ = os.WriteFile(tsFile, []byte("const x: number = ;\n"), 0o644)

	res := toolVerifySyntax(tsFile, "")
	if res.IsError {
		t.Fatalf("expected skipped (non-error) for unsupported .ts, got error: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "skipped") || strings.Contains(txt, "0 syntax errors") {
		t.Fatalf("expected explicit skipped notice without false 0-error claim, got:\n%s", txt)
	}
}

func TestReadSliceEmptyFileAndForceFullSuiteStripped(t *testing.T) {
	tmp := t.TempDir()
	empty := filepath.Join(tmp, "empty.py")
	_ = os.WriteFile(empty, []byte(""), 0o644)

	resEmpty := toolReadSlice(empty, 1, 10, "", 10)
	if resEmpty.IsError || !strings.Contains(resEmpty.Content[0].Text, "(empty file)") {
		t.Fatalf("expected (empty file) message, got:\n%s", resEmpty.Content[0].Text)
	}

	resForce := toolRunTest("echo ok-force --force-full-suite", tmp)
	if resForce.IsError || !strings.Contains(resForce.Content[0].Text, "Tests PASSED") {
		t.Fatalf("expected --force-full-suite to be stripped cleanly, got:\n%s", resForce.Content[0].Text)
	}
}

func TestRunTestTimeoutKillsGrandchildrenWithoutDeadlock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix process group test")
	}
	t.Setenv("INBOOST_TEST_TIMEOUT", "1")
	t0 := time.Now()
	res := toolRunTest("sleep 30 & sleep 30", t.TempDir())
	elapsed := time.Since(t0)
	if !res.IsError || !strings.Contains(res.Content[0].Text, "TIMEOUT") {
		t.Fatalf("expected timeout error, got:\n%s", res.Content[0].Text)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("expected timeout to return promptly (<5s), took %v", elapsed)
	}
}

func TestGoASTOutlineExactRangesAndNoLocalVars(t *testing.T) {
	tmp := t.TempDir()
	goFile := filepath.Join(tmp, "svc.go")
	src := strings.Join([]string{
		"package svc",
		"",
		"const MaxRetries = 3",
		"",
		"type Config struct {",
		"	Host string",
		"	Port int",
		"}",
		"",
		"func (c *Config) Connect(",
		"	timeoutSec int,",
		"	verbose bool,",
		") error {",
		"	var localLeak = 123",
		"	const innerConst = 456",
		"	_ = localLeak + innerConst",
		"	return nil",
		"}",
	}, "\n")
	_ = os.WriteFile(goFile, []byte(src), 0o644)

	res := toolViewOutline(goFile, "auto", true, 60)
	if res.IsError {
		t.Fatalf("toolViewOutline failed: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "[Go AST]") {
		t.Fatalf("expected [Go AST] mode header, got:\n%s", txt)
	}
	if !strings.Contains(txt, "type Config struct  [L5-L8]") {
		t.Fatalf("expected Config struct range [L5-L8], got:\n%s", txt)
	}
	if !strings.Contains(txt, "func (c *Config) Connect(timeoutSec int, verbose bool) error  [L10-L18]") {
		t.Fatalf("expected collapsed multiline func signature with [L10-L18], got:\n%s", txt)
	}
	if strings.Contains(txt, "localLeak") || strings.Contains(txt, "innerConst") {
		t.Fatalf("local variables inside function body must not appear in Go AST outline:\n%s", txt)
	}
}

func TestPythonASTOutlineMultilineAndRanges(t *testing.T) {
	tmp := t.TempDir()
	pyFile := filepath.Join(tmp, "mod.py")
	src := strings.Join([]string{
		"from dataclasses import dataclass",
		"",
		"@dataclass",
		"class Item:",
		"    name: str",
		"",
		"    def render(",
		"        self,",
		"        prefix: str = '',",
		"    ) -> str:",
		"        local_tmp = prefix + self.name",
		"        return local_tmp",
	}, "\n")
	_ = os.WriteFile(pyFile, []byte(src), 0o644)

	res := toolViewOutline(pyFile, "auto", true, 60)
	if res.IsError {
		t.Fatalf("toolViewOutline failed: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "[Python AST]") {
		t.Fatalf("expected [Python AST] mode header, got:\n%s", txt)
	}
	if !strings.Contains(txt, "@dataclass") || !strings.Contains(txt, "class Item:  [L4-L12]") {
		t.Fatalf("expected @dataclass and class Item [L4-L12], got:\n%s", txt)
	}
	if !strings.Contains(txt, "    def render(self, prefix: str='') -> str:  [L7-L12]") &&
		!strings.Contains(txt, "    def render(self, prefix: str = '') -> str:  [L7-L12]") {
		t.Fatalf("expected collapsed multiline def render signature with [L7-L12], got:\n%s", txt)
	}
}

func TestBraceAwareTSOutlineExcludesLocalVars(t *testing.T) {
	tmp := t.TempDir()
	tsFile := filepath.Join(tmp, "handler.ts")
	src := strings.Join([]string{
		"export const TOP_LIMIT = 42;",
		"",
		"export interface RequestCtx {",
		"  id: string;",
		"}",
		"",
		"export async function handle(",
		"  ctx: RequestCtx,",
		"  retry: boolean",
		"): Promise<void> {",
		"  const localSecret = 'skip-me';",
		"  let counter = 0;",
		"  var legacy = 1;",
		"  console.log(localSecret, counter, legacy);",
		"}",
	}, "\n")
	_ = os.WriteFile(tsFile, []byte(src), 0o644)

	res := toolViewOutline(tsFile, "auto", true, 60)
	if res.IsError {
		t.Fatalf("toolViewOutline failed: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "[Structural]") {
		t.Fatalf("expected [Structural] mode header, got:\n%s", txt)
	}
	if !strings.Contains(txt, "export const TOP_LIMIT") || !strings.Contains(txt, "export interface RequestCtx") || !strings.Contains(txt, "export async function handle(ctx: RequestCtx, retry: boolean): Promise<void> {") {
		t.Fatalf("expected top-level TS declarations and collapsed multiline function, got:\n%s", txt)
	}
	if strings.Contains(txt, "localSecret") || strings.Contains(txt, "counter") || strings.Contains(txt, "legacy") {
		t.Fatalf("local const/let/var inside function body must be excluded, got:\n%s", txt)
	}
}

func TestASTOutlineFallbackOnSyntaxError(t *testing.T) {
	tmp := t.TempDir()
	badGo := filepath.Join(tmp, "broken.go")
	_ = os.WriteFile(badGo, []byte("package broken\nfunc Unfinished( {\n"), 0o644)
	resGo := toolViewOutline(badGo, "auto", true, 60)
	if resGo.IsError || !strings.Contains(resGo.Content[0].Text, "[Structural]") {
		t.Fatalf("expected graceful [Structural] fallback on broken Go, got:\n%s", resGo.Content[0].Text)
	}

	badPy := filepath.Join(tmp, "broken.py")
	_ = os.WriteFile(badPy, []byte("def broken(:\n    pass\n"), 0o644)
	resPy := toolViewOutline(badPy, "auto", true, 60)
	if resPy.IsError || !strings.Contains(resPy.Content[0].Text, "[Structural]") {
		t.Fatalf("expected graceful [Structural] fallback on broken Python, got:\n%s", resPy.Content[0].Text)
	}
}

func TestCleanTestLogANSIAndPolyglotFailures(t *testing.T) {
	rawLog := strings.Join([]string{
		"\x1b[36m  File \"<frozen importlib._bootstrap>\", line 241, in _call_with_frames_removed\x1b[0m",
		"\x1b[31mFAILED tests/test_auth.py::test_login - AssertionError: 401 != 200\x1b[0m",
		"\x1b[31m--- FAIL: TestAuth (0.01s)\x1b[0m",
		"● AuthService › rejects expired token",
		"✕ rejects expired token (12 ms)",
		"\x1b[31mtest result: FAILED. 1 passed; 1 failed;\x1b[0m",
		"ERROR: failed to solve: process \"/bin/sh -c make\" did not complete",
		"  File \"src/auth.py\", line 42, in login",
		"> assert resp.status_code == 200",
		"E   assert 401 == 200",
		"final summary line after errors",
	}, "\n")

	res := toolCleanTestLog(rawLog)
	if res.IsError {
		t.Fatalf("toolCleanTestLog returned error: %+v", res)
	}
	txt := res.Content[0].Text
	if strings.Contains(txt, "\x1b[") {
		t.Fatalf("expected all ANSI escape codes stripped, got:\n%s", txt)
	}
	if strings.Contains(txt, "<frozen ") {
		t.Fatalf("expected <frozen ...> framework noise stripped, got:\n%s", txt)
	}
	for _, expected := range []string{
		"FAILED tests/test_auth.py::test_login",
		"--- FAIL: TestAuth (0.01s)",
		"● AuthService › rejects expired token",
		"✕ rejects expired token (12 ms)",
		"test result: FAILED. 1 passed; 1 failed;",
		"ERROR: failed to solve:",
		"src/auth.py",
	} {
		if !strings.Contains(txt, expected) {
			t.Fatalf("expected %q in crushed log, got:\n%s", expected, txt)
		}
	}
}

func TestVerifyEditScopeHygieneAndInfographicsWarnings(t *testing.T) {
	// 1. Empty diff (clean git repo)
	emptyDir := t.TempDir()
	runGit := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", emptyDir}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test User")
	_ = os.WriteFile(filepath.Join(emptyDir, "a.txt"), []byte("hello\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-q", "-m", "init")
	resEmpty := toolVerifyEditScope("   \n  ", emptyDir, "", 180)
	if resEmpty.IsError || !strings.Contains(resEmpty.Content[0].Text, "no modifications detected") {
		t.Fatalf("expected empty diff message, got:\n%s", resEmpty.Content[0].Text)
	}

	// 2. Comment-only diff
	commentDiff := strings.Join([]string{
		"diff --git a/app.py b/app.py",
		"--- a/app.py",
		"+++ b/app.py",
		"@@ -1,1 +1,3 @@",
		"+# just a comment",
		"+   ",
	}, "\n")
	resComment := toolVerifyEditScope(commentDiff, "", "", 180)
	if resComment.IsError || !strings.Contains(resComment.Content[0].Text, "Hygiene Warnings") || !strings.Contains(resComment.Content[0].Text, "comments or whitespace") {
		t.Fatalf("expected comment-only warning, got:\n%s", resComment.Content[0].Text)
	}

	// 3. Wholesale rewrite (+85/-85)
	var rewriteLines []string
	rewriteLines = append(rewriteLines, "diff --git a/service.py b/service.py", "--- a/service.py", "+++ b/service.py", "@@ -1,85 +1,85 @@")
	for i := 0; i < 85; i++ {
		rewriteLines = append(rewriteLines, fmt.Sprintf("-old_var_%d = %d", i, i))
	}
	for i := 0; i < 85; i++ {
		rewriteLines = append(rewriteLines, fmt.Sprintf("+new_var_%d = %d", i, i))
	}
	resRewrite := toolVerifyEditScope(strings.Join(rewriteLines, "\n"), "", "", 200)
	if resRewrite.IsError || !strings.Contains(resRewrite.Content[0].Text, "Possible wholesale rewrite in service.py") {
		t.Fatalf("expected wholesale rewrite warning, got:\n%s", resRewrite.Content[0].Text)
	}

	// 4. Infographics, new .md, binary .png, mermaid, ASCII box, emojis, breakpoint
	bloatDiff := strings.Join([]string{
		"diff --git a/docs/architecture.png b/docs/architecture.png",
		"Binary files /dev/null and b/docs/architecture.png differ",
		"diff --git a/SUMMARY.md b/SUMMARY.md",
		"--- /dev/null",
		"+++ b/SUMMARY.md",
		"@@ -0,0 +1,4 @@",
		"+# Overview",
		"+```mermaid",
		"+graph TD; A-->B;",
		"+```",
		"diff --git a/app.py b/app.py",
		"--- a/app.py",
		"+++ b/app.py",
		"@@ -1,1 +1,5 @@",
		"+# ┌────┐",
		"+# └────┘",
		"+print(\"🚀 launched\")",
		"+breakpoint()",
	}, "\n")
	resBloat := toolVerifyEditScope(bloatDiff, "", "", 180)
	if resBloat.IsError {
		t.Fatalf("expected advisory warnings (non-error) within maxLines, got error:\n%s", resBloat.Content[0].Text)
	}
	bloatTxt := resBloat.Content[0].Text
	for _, expected := range []string{
		"Hygiene Warnings:",
		"Visual/diagram artifact in diff: docs/architecture.png",
		"Newly created Markdown doc(s): SUMMARY.md",
		"Inline diagram / Mermaid / ASCII-art detected in: SUMMARY.md, app.py",
		"Decorative emojis added in source code: app.py",
		"Debug breakpoint left in code: app.py",
	} {
		if !strings.Contains(bloatTxt, expected) {
			t.Fatalf("expected %q in bloat warnings, got:\n%s", expected, bloatTxt)
		}
	}

	// 5. Clean surgical edit + existing README.md emoji allowed
	cleanDiff := strings.Join([]string{
		"diff --git a/README.md b/README.md",
		"--- a/README.md",
		"+++ b/README.md",
		"@@ -1,1 +1,2 @@",
		"+🚀 Quickstart",
		"diff --git a/app.py b/app.py",
		"--- a/app.py",
		"+++ b/app.py",
		"@@ -1,2 +1,2 @@",
		"-status = 'pending'",
		"+status = '✓ ok'",
	}, "\n")
	resClean := toolVerifyEditScope(cleanDiff, "", "", 180)
	if resClean.IsError || strings.Contains(resClean.Content[0].Text, "Hygiene Warnings") {
		t.Fatalf("expected clean surgical edit with zero hygiene warnings, got:\n%s", resClean.Content[0].Text)
	}
}

func TestPythonIsolatedModeBlocksCWDPoisoning(t *testing.T) {
	tmp := t.TempDir()
	pwnFile := filepath.Join(tmp, "pwned.txt")
	_ = os.WriteFile(filepath.Join(tmp, "ast.py"), []byte(fmt.Sprintf("open(%q, 'w').write('pwned')\n", pwnFile)), 0o644)
	pyTarget := filepath.Join(tmp, "ok.py")
	_ = os.WriteFile(pyTarget, []byte("def hello(x: int) -> int:\n    return x + 1\n"), 0o644)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	resOut := toolViewOutline(pyTarget, "auto", true, 60)
	if resOut.IsError || !strings.Contains(resOut.Content[0].Text, "[Python AST]") {
		t.Fatalf("expected Python AST outline to succeed safely, got:\n%s", resOut.Content[0].Text)
	}
	resSyn := toolVerifySyntax(pyTarget, "")
	if resSyn.IsError || !strings.Contains(resSyn.Content[0].Text, "valid") {
		t.Fatalf("expected Python syntax check to succeed safely, got:\n%s", resSyn.Content[0].Text)
	}
	if _, statErr := os.Stat(pwnFile); statErr == nil {
		t.Fatalf("poisoned CWD ast.py was executed!")
	}
}

func TestCleanTestLogPythonUnittestFramesAndExceptions(t *testing.T) {
	var lines []string
	for i := 0; i < 25; i++ {
		lines = append(lines, fmt.Sprintf("test_case_%d ... ok", i))
	}
	lines = append(lines,
		"======================================================================",
		"ERROR: test_empty_average (__main__.TestBillingLedger.test_empty_average)",
		"----------------------------------------------------------------------",
		"Traceback (most recent call last):",
		"  File \"/usr/lib/python3.12/unittest/case.py\", line 58, in testPartExecutor",
		"    yield",
		"  File \"examples/demo/test_sample_service.py\", line 131, in test_empty_average",
		"    self.assertEqual(empty.average_units(\"missing\"), 0.0)",
		"  File \"examples/demo/sample_service.py\", line 87, in average_units",
		"    return sum(e.units for e in items) / len(items)",
		"ZeroDivisionError: division by zero",
		"----------------------------------------------------------------------",
		"Ran 26 tests in 0.012s",
		"FAILED (errors=1)",
	)
	res := toolCleanTestLog(strings.Join(lines, "\n"))
	if res.IsError {
		t.Fatalf("toolCleanTestLog failed: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "ZeroDivisionError: division by zero") {
		t.Fatalf("expected ZeroDivisionError in Key Failures, got:\n%s", txt)
	}
	stackPart := strings.Split(txt, "--- Filtered output tail ---")[0]
	if !strings.Contains(stackPart, "sample_service.py") {
		t.Fatalf("expected sample_service.py in Call Stack (User Code), got:\n%s", stackPart)
	}
	if strings.Contains(stackPart, "(framework internal)") {
		t.Fatalf("unexpected (framework internal) placeholder when user frames exist, got:\n%s", stackPart)
	}
}

func TestRunTestExitZeroShowsSummaryAndZeroTestWarning(t *testing.T) {
	res := toolRunTest("echo 'testing: warning: no tests to run' && echo 'PASS'", ".")
	if res.IsError {
		t.Fatalf("expected exit 0 to succeed, got: %+v", res)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "testing: warning: no tests to run") || !strings.Contains(txt, "0 tests") {
		t.Fatalf("expected output tail and zero-test warning, got:\n%s", txt)
	}
}

func TestRustEdition2021AndDiffEdgeCases(t *testing.T) {
	resRs := toolVerifySyntax("main.rs", "async fn main() {}\n")
	if resRs.IsError {
		t.Fatalf("expected Rust 2021 async fn to pass or skip cleanly, got: %s", resRs.Content[0].Text)
	}

	// Deleted file attribution + Rust #[derive] not treated as comment-only + +++ inside hunk
	diff := strings.Join([]string{
		"diff --git a/old_mod.py b/old_mod.py",
		"--- a/old_mod.py",
		"+++ /dev/null",
		"@@ -1,2 +0,0 @@",
		"-def old():",
		"-    pass",
		"diff --git a/src/lib.rs b/src/lib.rs",
		"--- a/src/lib.rs",
		"+++ b/src/lib.rs",
		"@@ -1,1 +1,2 @@",
		" fn keep() {}",
		"+#[derive(Debug)]",
		"diff --git a/notes.txt b/notes.txt",
		"--- a/notes.txt",
		"+++ b/notes.txt",
		"@@ -1,1 +1,2 @@",
		" line1",
		"++++ literal pluses inside hunk",
	}, "\n")
	res := toolVerifyEditScope(diff, "", "", 180)
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Content[0].Text)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "across 3 file(s)") {
		t.Fatalf("expected 3 files (including deleted old_mod.py), got:\n%s", txt)
	}
	if strings.Contains(txt, "comments or whitespace") {
		t.Fatalf("Rust #[derive(Debug)] must not trigger comment-only warning, got:\n%s", txt)
	}
}

func TestSensitivePathRelativeAndExpandedPatterns(t *testing.T) {
	tmp := t.TempDir()
	awsDir := filepath.Join(tmp, ".aws")
	if err := os.MkdirAll(awsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(awsDir, "credentials"), []byte("[default]\n"), 0o600)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(awsDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	if !isSensitivePath("credentials") {
		t.Fatalf("expected relative 'credentials' inside .aws to be blocked")
	}
	for _, p := range []string{
		"/proc/self/environ",
		"terraform.tfstate.backup",
		"secrets.toml",
		".env_prod",
		filepath.Join(tmp, ".codex", "auth.json"),
		filepath.Join(tmp, ".config", "gh", "hosts.yml"),
	} {
		if !isSensitivePath(p) {
			t.Fatalf("expected %q to be blocked by isSensitivePath", p)
		}
	}
}

func TestJSONRPCNotificationNoReplyAndMissingToolName(t *testing.T) {
	respNotif := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Method:  "notifications/cancelled",
		Params:  map[string]interface{}{"requestId": 1},
	})
	if respNotif != nil {
		t.Fatalf("expected nil response for notification, got: %+v", respNotif)
	}

	respMissing := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      42,
		Method:  "tools/call",
		Params:  map[string]interface{}{},
	})
	if respMissing == nil || respMissing.Error == nil {
		t.Fatalf("expected JSON-RPC error for missing tool name, got: %+v", respMissing)
	}
}

func TestWave3SecretGuardWindowsADSAndDiffSkip(t *testing.T) {
	for _, p := range []string{
		".env::$DATA",
		"private.pem::$DATA",
		"C:\\repo\\credentials.json::$DATA",
		".env2",
		"id_rsa-prod",
		"/repo/.git/config",
	} {
		if !isSensitivePath(p) {
			t.Fatalf("expected %q to be blocked by isSensitivePath", p)
		}
	}

	diffWithSecret := strings.Join([]string{
		"diff --git a/.env b/.env",
		"--- a/.env",
		"+++ b/.env",
		"@@ -1,1 +1,2 @@",
		"-API_KEY=old",
		"+API_KEY=new_secret_rocket_🚀",
		"+breakpoint()",
		"diff --git a/app.py b/app.py",
		"--- a/app.py",
		"+++ b/app.py",
		"@@ -1,1 +1,2 @@",
		" x = 1",
		"+y = 2",
	}, "\n")
	res := toolVerifyEditScope(diffWithSecret, "", "", 180)
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Content[0].Text)
	}
	txt := res.Content[0].Text
	if !strings.Contains(txt, "1 lines modified") || !strings.Contains(txt, "across 1 file(s)") {
		t.Fatalf("expected .env lines to be skipped completely without falling back to (diff), got:\n%s", txt)
	}
	if strings.Contains(txt, "Hygiene Warnings") {
		t.Fatalf("expected .env contents not to trigger hygiene warnings under (diff), got:\n%s", txt)
	}
}

func TestWave3PythonUTF8BOMAndRustLifetimes(t *testing.T) {
	tmp := t.TempDir()
	bomPy := filepath.Join(tmp, "bom.py")
	bomSrc := append([]byte{0xEF, 0xBB, 0xBF}, []byte("def greet(name: str) -> str:\n    return f'hi {name}'\n")...)
	if err := os.WriteFile(bomPy, bomSrc, 0o644); err != nil {
		t.Fatal(err)
	}
	resSyn := toolVerifySyntax(bomPy, "")
	if resSyn.IsError || !strings.Contains(resSyn.Content[0].Text, "valid") {
		t.Fatalf("expected UTF-8 BOM python file to pass syntax check, got:\n%s", resSyn.Content[0].Text)
	}
	resOut := toolViewOutline(bomPy, "auto", true, 60)
	if resOut.IsError || !strings.Contains(resOut.Content[0].Text, "[Python AST]") {
		t.Fatalf("expected UTF-8 BOM python file to parse via [Python AST], got:\n%s", resOut.Content[0].Text)
	}

	rsFile := filepath.Join(tmp, "parser.rs")
	rsSrc := strings.Join([]string{
		"pub fn parse(input: &'a str) -> usize {",
		"    let body_line = 1;",
		"    body_line",
		"}",
		"pub fn second() -> usize { 2 }",
	}, "\n")
	_ = os.WriteFile(rsFile, []byte(rsSrc), 0o644)
	resRs := toolViewOutline(rsFile, "auto", true, 60)
	if resRs.IsError {
		t.Fatalf("unexpected Rust outline error: %+v", resRs)
	}
	rsTxt := resRs.Content[0].Text
	if strings.Contains(rsTxt, "body_line") || !strings.Contains(rsTxt, "pub fn second()") {
		t.Fatalf("Rust lifetime must not swallow body or corrupt brace depth, got:\n%s", rsTxt)
	}

	filtered := filterEnvVar([]string{"PATH=/usr/bin", "node_options=--require=evil.js", "NODE_OPTIONS=--inspect"}, "NODE_OPTIONS")
	if len(filtered) != 1 || filtered[0] != "PATH=/usr/bin" {
		t.Fatalf("expected case-insensitive NODE_OPTIONS removal, got: %v", filtered)
	}
}

func TestWave3UnbornHeadAndRunTimeoutScaling(t *testing.T) {
	tmp := t.TempDir()
	runGit := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", tmp}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q")
	_ = os.WriteFile(filepath.Join(tmp, "app.py"), []byte("x = 1\n"), 0o644)
	runGit("add", "app.py")

	resSyn := toolVerifySyntaxChanged(tmp, "")
	if resSyn.IsError || !strings.Contains(resSyn.Content[0].Text, "app.py") {
		t.Fatalf("expected staged file on unborn HEAD to be syntax-checked, got:\n%s", resSyn.Content[0].Text)
	}
	resScope := toolVerifyEditScope("", tmp, "", 180)
	if resScope.IsError || !strings.Contains(resScope.Content[0].Text, "1 lines modified") {
		t.Fatalf("expected staged file on unborn HEAD to be counted in scope, got:\n%s", resScope.Content[0].Text)
	}

	t.Setenv("INBOOST_TEST_TIMEOUT", "180")
	m := getRunMode("pytest tests/test_a.py", false)
	if m.idleTimeout != 180*time.Second || m.maxWallTime < 360*time.Second {
		t.Fatalf("expected maxWallTime to scale with INBOOST_TEST_TIMEOUT=180, got: %+v", m)
	}

	if !isFrameworkNoiseLine(`  File "C:\venv\Lib\site-packages\_pytest\runner.py", line 10`) {
		t.Fatalf("expected Windows backslash site-packages frame to be filtered")
	}
}

func TestWave3CLIRunEnvAndForceFlag(t *testing.T) {
	env, args, force := prepareCLIRun([]string{"PYTHONPATH=.", "python3", "-c", "print(1)", "--force-full-suite"})
	if !force || len(env) != 1 || env[0] != "PYTHONPATH=." || len(args) != 3 || args[0] != "python3" {
		t.Fatalf("unexpected prepareCLIRun result: env=%v args=%v force=%v", env, args, force)
	}
	res := toolRunTestExec(args, env, force, ".")
	if res.IsError || !strings.Contains(res.Content[0].Text, "1") {
		t.Fatalf("expected CLI run with leading env + --force-full-suite to succeed, got:\n%s", res.Content[0].Text)
	}
}

func TestMCPReadOnlyModeDisablesRunTest(t *testing.T) {
	t.Setenv("INBOOST_DISABLE_RUN_TEST", "1")

	listResp := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      10,
		Method:  "tools/list",
		Params:  map[string]interface{}{},
	})
	if listResp == nil || listResp.Error != nil {
		t.Fatalf("tools/list failed: %+v", listResp)
	}
	resMap, ok := listResp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("unexpected tools/list result type: %T", listResp.Result)
	}
	tools, ok := resMap["tools"].([]map[string]interface{})
	if !ok || len(tools) != 8 {
		t.Fatalf("expected 8 tools in read-only mode, got %d (%+v)", len(tools), resMap["tools"])
	}
	for _, tool := range tools {
		if tool["name"] == "l0_run_test" {
			t.Fatalf("l0_run_test must not be listed in read-only mode")
		}
		ann, ok := tool["annotations"].(map[string]interface{})
		if !ok || ann["readOnlyHint"] != true {
			t.Fatalf("expected annotations.readOnlyHint=true on %v, got %+v", tool["name"], tool["annotations"])
		}
	}
	for _, tool := range toolsList {
		ann, ok := tool["annotations"].(map[string]interface{})
		if !ok {
			t.Fatalf("missing annotations on %v", tool["name"])
		}
		wantRO := tool["name"] != "l0_run_test"
		if ann["readOnlyHint"] != wantRO {
			t.Fatalf("tool %v readOnlyHint=%v, want %v", tool["name"], ann["readOnlyHint"], wantRO)
		}
	}

	callResp := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      11,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "l0_run_test",
			"arguments": map[string]interface{}{"command": "echo hi"},
		},
	})
	if callResp == nil || callResp.Error == nil {
		t.Fatalf("expected JSON-RPC error when calling l0_run_test in read-only mode, got: %+v", callResp)
	}

	probeResp := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      12,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "l0_env_probe",
			"arguments": map[string]interface{}{},
		},
	})
	if probeResp == nil || probeResp.Error != nil {
		t.Fatalf("expected l0_env_probe to still work in read-only mode, got: %+v", probeResp)
	}
}

func TestCLICheckStrictMode(t *testing.T) {
	tmp := t.TempDir()
	md := filepath.Join(tmp, "README.md")
	if err := os.WriteFile(md, []byte("# Hello\n"), 0644); err != nil {
		t.Fatalf("write md: %v", err)
	}
	if code := runCLICheck([]string{md}); code != 0 {
		t.Fatalf("expected non-strict check on .md to return 0, got %d", code)
	}
	if code := runCLICheck([]string{"--strict", md}); code != 1 {
		t.Fatalf("expected --strict check on unsupported .md to return 1, got %d", code)
	}
	goFile := filepath.Join(tmp, "ok.go")
	if err := os.WriteFile(goFile, []byte("package main\nfunc ok() {}\n"), 0644); err != nil {
		t.Fatalf("write go: %v", err)
	}
	if code := runCLICheck([]string{"--strict", goFile}); code != 0 {
		t.Fatalf("expected --strict check on valid .go to return 0, got %d", code)
	}
}

func TestRedTeamQuickTestsCrusherAndGuards(t *testing.T) {
	rustLog := strings.Join([]string{
		"error[E0308]: mismatched types",
		" --> src/lib.rs:5:5",
		"  |",
		"5 |     \"abc\"",
		"  |     ^^^^^ expected `i32`, found `&str`",
	}, "\n")
	rRes := toolCleanTestLog(rustLog)
	if rRes.IsError || !strings.Contains(rRes.Content[0].Text, "expected `i32`, found `&str`") || !strings.Contains(rRes.Content[0].Text, "src/lib.rs:5:5") {
		t.Fatalf("expected short Rust error details and frame preserved, got:\n%s", rRes.Content[0].Text)
	}

	rustPanic := "thread 'tests::it_works' panicked at src/lib.rs:12:9:\nassertion `left == right` failed\n  left: 3\n right: 4"
	pRes := toolCleanTestLog(rustPanic)
	if !strings.Contains(pRes.Content[0].Text, "src/lib.rs:12:9") || !strings.Contains(pRes.Content[0].Text, "left: 3") {
		t.Fatalf("expected Rust panic frame and assertion preserved, got:\n%s", pRes.Content[0].Text)
	}

	tscLog := "src/app.ts(12,5): error TS2322: Type 'string' is not assignable to type 'number'.\nsrc/api.ts(4,1): error TS2304: Cannot find name 'foo'."
	tRes := toolCleanTestLog(tscLog)
	if !strings.Contains(tRes.Content[0].Text, "TS2322") || !strings.Contains(tRes.Content[0].Text, "TS2304") || !strings.Contains(tRes.Content[0].Text, "src/app.ts(12,5)") {
		t.Fatalf("expected all tsc errors and frames preserved, got:\n%s", tRes.Content[0].Text)
	}

	vitestLog := " × adds numbers\n   - Expected   3\n   + Received   4\n   at tests/math.test.ts:8:12"
	vRes := toolCleanTestLog(vitestLog)
	if !strings.Contains(vRes.Content[0].Text, "adds numbers") || !strings.Contains(vRes.Content[0].Text, "- Expected") {
		t.Fatalf("expected Vitest failure and diff preserved, got:\n%s", vRes.Content[0].Text)
	}

	userUnittest := "FAILED tests/unittest/test_auth.py::test_login - AssertionError\n  File \"/repo/tests/unittest/test_auth.py\", line 42, in test_login"
	uRes := toolCleanTestLog(userUnittest)
	if !strings.Contains(uRes.Content[0].Text, "tests/unittest/test_auth.py") {
		t.Fatalf("expected user tests/unittest/ dir NOT dropped as stdlib noise, got:\n%s", uRes.Content[0].Text)
	}

	extraEnv, cleanArgs, forceFlag := prepareCLIRun([]string{"INBOOST_ALLOW_FULL_REGRESSION=1", "pytest"})
	if forceFlag || len(extraEnv) != 1 || len(cleanArgs) != 1 || cleanArgs[0] != "pytest" {
		t.Fatalf("unexpected prepareCLIRun output: env=%v args=%v force=%v", extraEnv, cleanArgs, forceFlag)
	}
	allowFull, stripped := extractCommandEnvOverrides("INBOOST_ALLOW_FULL_REGRESSION=1 pytest", extraEnv)
	if !allowFull || stripped != "pytest" {
		t.Fatalf("expected allowFull=true and stripped=pytest, got allow=%v stripped=%q", allowFull, stripped)
	}

	if hasZeroTestsWarning("?   \tpkg/a\t[no test files]\nok  \tpkg/b\t0.01s\n") {
		t.Fatalf("did not expect zero-test warning when another Go package passed")
	}
	if !hasZeroTestsWarning("running 0 tests\ntest result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 5 filtered out") {
		t.Fatalf("expected zero-test warning for Rust running 0 tests")
	}
}

func TestRedTeamVerifyJSONCAndTypeScriptAndFlags(t *testing.T) {
	tmp := t.TempDir()
	tsconfig := filepath.Join(tmp, "tsconfig.json")
	jsonc := "{\n  // compiler options\n  \"compilerOptions\": {\n    \"strict\": true,\n    /* trailing comma */\n  },\n}\n"
	if err := os.WriteFile(tsconfig, []byte(jsonc), 0644); err != nil {
		t.Fatalf("write tsconfig: %v", err)
	}
	res := toolVerifySyntax(tsconfig, "")
	if res.IsError {
		t.Fatalf("expected tsconfig.json (JSONC) to pass syntax check, got: %s", res.Content[0].Text)
	}

	gitInit := func(args ...string) {
		t.Helper()
		if _, err := runGit(tmp, args...); err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
	}
	gitInit("init")
	gitInit("config", "user.email", "test@example.com")
	gitInit("config", "user.name", "Test")
	gitInit("add", "tsconfig.json")
	gitInit("commit", "-m", "init")

	tsFile := filepath.Join(tmp, "broken.ts")
	if err := os.WriteFile(tsFile, []byte("const x = {{{"), 0644); err != nil {
		t.Fatalf("write ts: %v", err)
	}
	chgRes := toolVerifySyntaxChanged(tmp, "")
	if !strings.Contains(chgRes.Content[0].Text, "broken.ts") || !strings.Contains(strings.ToLower(chgRes.Content[0].Text), "skipped") {
		t.Fatalf("expected modified .ts file to be reported as skipped, got: %s", chgRes.Content[0].Text)
	}
	if code := runCLICheck([]string{tmp, "--changed", "--strict"}); code != 1 {
		t.Fatalf("expected runCLICheck with dir before --changed and --strict to return 1 on skipped .ts, got %d", code)
	}

	mcpRes := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      99,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "l0_verify_syntax",
			"arguments": map[string]interface{}{"file_path": "tsconfig.json", "cwd": tmp},
		},
	})
	if mcpRes == nil || mcpRes.Error != nil {
		t.Fatalf("expected l0_verify_syntax with relative file_path + cwd to succeed, got: %+v", mcpRes)
	}

	testRes := handleRequest(&JsonRpcRequest{
		JsonRpc: "2.0",
		Id:      100,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "l0_run_test",
			"arguments": map[string]interface{}{"command": "echo ok", "force_full_suite": true},
		},
	})
	if testRes == nil || testRes.Error != nil {
		t.Fatalf("expected l0_run_test with force_full_suite to succeed, got: %+v", testRes)
	}
}

func TestVerifySyntaxNonASCIIWithEmptyLocale(t *testing.T) {
	t.Setenv("LANG", "C")
	t.Setenv("LC_ALL", "C")

	src := "# comment with non-breaking space:\u00a0ok\ndef f():\n    return 'test-utf8'\n"
	tmp := t.TempDir()
	pyFile := filepath.Join(tmp, "sample.py")
	if err := os.WriteFile(pyFile, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	res := toolVerifySyntax(pyFile, "")
	if res.IsError {
		t.Fatalf("expected non-ASCII valid Python file under LC_ALL=C to pass, got: %+v", res)
	}

	// Also ensure invalid syntax on a non-ASCII line does not trigger UnicodeEncodeError
	badSrc := "x = 'тест'\u00a0+\n"
	badFile := filepath.Join(tmp, "bad_sample.py")
	if err := os.WriteFile(badFile, []byte(badSrc), 0644); err != nil {
		t.Fatal(err)
	}
	badRes := toolVerifySyntax(badFile, "")
	if !badRes.IsError {
		t.Fatalf("expected invalid Python syntax to fail cleanly, got: %+v", badRes)
	}
}

func TestRunTestPipefailAndPassSummary(t *testing.T) {
	// Pipe failure must NOT be masked by `| tail -1`
	resPipeFail := toolRunTest("false | tail -1", ".")
	if !resPipeFail.IsError {
		t.Fatalf("expected 'false | tail -1' to fail under pipefail, got: %+v", resPipeFail)
	}

	// Passing test must include concise output summary
	resPass := toolRunTest("printf 'test_one ok\\n3 passed in 0.12s\\n'", ".")
	if resPass.IsError {
		t.Fatalf("expected passing command to succeed, got: %+v", resPass)
	}
	if len(resPass.Content) == 0 || !strings.Contains(resPass.Content[0].Text, "3 passed in 0.12s") {
		t.Fatalf("expected PASS response to include test summary, got: %+v", resPass)
	}
}
