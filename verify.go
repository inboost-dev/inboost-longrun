package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type limitedWriter struct {
	buf       bytes.Buffer
	maxBytes  int
	truncated bool
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
	if lw.maxBytes <= 0 {
		return len(p), nil
	}
	rem := lw.maxBytes - lw.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			lw.buf.Write(p[:rem])
			lw.truncated = true
		} else {
			lw.buf.Write(p)
		}
	} else {
		lw.truncated = true
	}
	return len(p), nil
}

func runCmdBounded(ctx context.Context, dir string, stdin []byte, maxOutBytes int, mergeStderr bool, name string, args ...string) ([]byte, []byte, bool, error) {
	return runCmdBoundedWithEnv(ctx, dir, nil, stdin, maxOutBytes, mergeStderr, name, args...)
}

func runCmdBoundedWithEnv(ctx context.Context, dir string, env []string, stdin []byte, maxOutBytes int, mergeStderr bool, name string, args ...string) ([]byte, []byte, bool, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	configureProcessGroup(cmd)
	cmd.Cancel = func() error {
		killProcessGroup(cmd)
		return nil
	}
	cmd.WaitDelay = 2 * time.Second

	var stdoutLW, stderrLW limitedWriter
	stdoutLW.maxBytes = maxOutBytes
	stderrLW.maxBytes = maxOutBytes
	cmd.Stdout = &stdoutLW
	if mergeStderr {
		cmd.Stderr = &stdoutLW
	} else {
		cmd.Stderr = &stderrLW
	}
	err := cmd.Run()
	return stdoutLW.buf.Bytes(), stderrLW.buf.Bytes(), stdoutLW.truncated || stderrLW.truncated, err
}

func isCheckableCodeExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".py", ".go", ".rs", ".json", ".js", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

func isUnsupportedCodeExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ts", ".tsx", ".jsx":
		return true
	default:
		return false
	}
}

func isJSONCPath(path string) bool {
	norm := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
	base := filepath.Base(norm)
	if strings.Contains(norm, "/.vscode/") || strings.HasPrefix(norm, ".vscode/") {
		return true
	}
	return base == "tsconfig.json" ||
		(strings.HasPrefix(base, "tsconfig.") && strings.HasSuffix(base, ".json")) ||
		base == "jsconfig.json" ||
		(strings.HasPrefix(base, "jsconfig.") && strings.HasSuffix(base, ".json")) ||
		base == "biome.json" ||
		base == "devcontainer.json"
}

func stripJSONC(src string) string {
	var out strings.Builder
	out.Grow(len(src))
	inString := false
	inLineComment := false
	inBlockComment := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inLineComment {
			if c == '\n' {
				inLineComment = false
				out.WriteByte(c)
			}
			continue
		}
		if inBlockComment {
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				inBlockComment = false
				i++
			} else if c == '\n' {
				out.WriteByte(c)
			}
			continue
		}
		if inString {
			out.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				i++
				out.WriteByte(src[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				inLineComment = true
				i++
				continue
			}
			if src[i+1] == '*' {
				inBlockComment = true
				i++
				continue
			}
		}
		if c == ',' {
			j := i + 1
			for j < len(src) {
				if src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n' {
					j++
					continue
				}
				if src[j] == '/' && j+1 < len(src) && src[j+1] == '/' {
					j += 2
					for j < len(src) && src[j] != '\n' {
						j++
					}
					continue
				}
				if src[j] == '/' && j+1 < len(src) && src[j+1] == '*' {
					j += 2
					for j+1 < len(src) && !(src[j] == '*' && src[j+1] == '/') {
						j++
					}
					j += 2
					continue
				}
				break
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.String()
}

func checkGoSyntax(filePath string, content string) (string, string) {
	fset := token.NewFileSet()
	name := filePath
	if strings.TrimSpace(name) == "" {
		name = "input.go"
	}
	if _, err := parser.ParseFile(fset, name, content, parser.SkipObjectResolution); err != nil {
		return "invalid", err.Error()
	}
	return "valid", ""
}

func detectRustEdition(filePath string) string {
	if strings.TrimSpace(filePath) == "" {
		return "2021"
	}
	abs, err := filepath.Abs(filePath)
	if err != nil {
		return "2021"
	}
	dir := filepath.Dir(abs)
	for i := 0; i < 6; i++ {
		cargoPath := filepath.Join(dir, "Cargo.toml")
		if data, err := os.ReadFile(cargoPath); err == nil {
			for _, ln := range strings.Split(string(data), "\n") {
				t := strings.TrimSpace(ln)
				if strings.HasPrefix(t, "edition") {
					for _, ed := range []string{"2024", "2021", "2018", "2015"} {
						if strings.Contains(t, `"`+ed+`"`) || strings.Contains(t, `'`+ed+`'`) {
							return ed
						}
					}
				}
			}
			return "2021"
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "2021"
}

func checkRustSyntax(filePath string, content string) (string, string) {
	if _, err := exec.LookPath("rustfmt"); err != nil {
		return "skipped", "rustfmt not found in PATH"
	}
	edition := detectRustEdition(filePath)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	outBytes, _, _, err := runCmdBounded(ctx, os.TempDir(), []byte(content), 512*1024, true, "rustfmt", "--emit", "stdout", "--edition", edition)
	if err != nil {
		msg := strings.TrimSpace(string(outBytes))
		if msg == "" {
			msg = fmt.Sprintf("rustfmt syntax error: %v", err)
		}
		return "invalid", msg
	}
	return "valid", ""
}

func checkPythonSyntax(content string) (string, string) {
	pyCmd := "python3"
	if _, err := exec.LookPath(pyCmd); err != nil {
		pyCmd = "python"
	}
	if _, err := exec.LookPath(pyCmd); err != nil {
		return "skipped", "python3/python not found in PATH"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	env := filterEnvVar(os.Environ(), "PYTHONUTF8")
	env = filterEnvVar(env, "LC_ALL")
	env = filterEnvVar(env, "LANG")
	env = append(env, "PYTHONUTF8=1", "LC_ALL=C.UTF-8", "LANG=C.UTF-8")
	outBytes, _, _, err := runCmdBoundedWithEnv(ctx, os.TempDir(), env, []byte(content), 256*1024, true, pyCmd, "-I", "-S", "-c", "import ast, sys; ast.parse(sys.stdin.buffer.read().decode('utf-8-sig', errors='replace'))")
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(outBytes)), "\n")
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			return "invalid", lines[len(lines)-1]
		}
		return "invalid", "Python AST syntax parse error"
	}
	return "valid", ""
}

func filterEnvVar(env []string, dropKey string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		if k, _, ok := strings.Cut(entry, "="); ok && strings.EqualFold(k, dropKey) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func runNodeCheckFile(tmpDir string, tmpPath string, ext string, content string) (string, string) {
	if err := os.WriteFile(tmpPath, []byte(content), 0o600); err != nil {
		return "skipped", fmt.Sprintf("unable to write temp file: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--check", tmpPath)
	cmd.Dir = tmpDir
	cmd.Env = filterEnvVar(os.Environ(), "NODE_OPTIONS")
	configureProcessGroup(cmd)
	cmd.Cancel = func() error {
		killProcessGroup(cmd)
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	var outLW limitedWriter
	outLW.maxBytes = 256 * 1024
	cmd.Stdout = &outLW
	cmd.Stderr = &outLW
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(outLW.buf.String())
		msg = strings.ReplaceAll(msg, tmpPath, "input"+ext)
		msg = strings.ReplaceAll(msg, tmpDir, "<tmp>")
		if msg == "" {
			msg = fmt.Sprintf("node syntax error: %v", err)
		}
		return "invalid", msg
	}
	return "valid", ""
}

func checkNodeSyntax(ext string, content string) (string, string) {
	if _, err := exec.LookPath("node"); err != nil {
		return "skipped", "node not found in PATH"
	}
	tmpDir, err := os.MkdirTemp("", "inboost-node-*")
	if err != nil {
		return "skipped", fmt.Sprintf("unable to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	status, msg := runNodeCheckFile(tmpDir, filepath.Join(tmpDir, "check"+ext), ext, content)
	if status == "invalid" && ext == ".js" &&
		(strings.Contains(msg, "Cannot use import statement outside a module") ||
			strings.Contains(msg, "Unexpected token 'export'")) {
		if mjsStatus, mjsMsg := runNodeCheckFile(tmpDir, filepath.Join(tmpDir, "check.mjs"), ".mjs", content); mjsStatus == "valid" {
			return "valid", ""
		} else {
			return mjsStatus, mjsMsg
		}
	}
	return status, msg
}

const maxVerifyBytes = 8 * 1024 * 1024

func toolVerifySyntax(filePath string, content string) ToolResult {
	if strings.TrimSpace(filePath) != "" && isSensitivePath(filePath) {
		return errResult(fmt.Sprintf("Error: refusing to inspect sensitive credential/env file `%s`.", filePath))
	}
	if content == "" && filePath != "" {
		data, err := readRegularFileBounded(filePath, maxVerifyBytes)
		if err != nil {
			return errResult(fmt.Sprintf("✗ [InBoost LongRun] Failed to read `%s`: %v", filePath, err))
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return errResult(fmt.Sprintf("✗ [InBoost LongRun] Refusing to verify binary file `%s`.", filePath))
		}
		content = string(data)
	}
	if len(content) > maxVerifyBytes {
		return errResult(fmt.Sprintf("✗ [InBoost LongRun] Input exceeds maximum allowed size (%d bytes).", maxVerifyBytes))
	}
	if strings.IndexByte(content, 0) >= 0 {
		return errResult("✗ [InBoost LongRun] Refusing to verify binary content (NUL bytes detected).")
	}
	if strings.TrimSpace(content) == "" && strings.TrimSpace(filePath) == "" {
		return errResult("✗ [InBoost LongRun] Syntax check failed: Neither file_path nor code content was provided to verify.")
	}

	status := "valid"
	errMsg := ""
	ext := strings.ToLower(filepath.Ext(filePath))

	switch ext {
	case ".go":
		status, errMsg = checkGoSyntax(filePath, content)
	case ".rs":
		status, errMsg = checkRustSyntax(filePath, content)
	case ".json":
		payload := content
		if isJSONCPath(filePath) {
			payload = stripJSONC(content)
		}
		var dummy interface{}
		if err := json.Unmarshal([]byte(payload), &dummy); err != nil {
			status = "invalid"
			errMsg = fmt.Sprintf("Invalid JSON syntax: %v", err)
		}
	case ".py":
		status, errMsg = checkPythonSyntax(content)
	case ".js", ".mjs", ".cjs":
		status, errMsg = checkNodeSyntax(ext, content)
	default:
		if ext == "" && (strings.Contains(content, "def ") || (strings.Contains(content, "import ") && !strings.Contains(content, "package "))) {
			status, errMsg = checkPythonSyntax(content)
		} else {
			status = "skipped"
			if ext != "" {
				errMsg = fmt.Sprintf("unsupported file extension `%s` (supported: .py, .go, .rs, .json, .js/.mjs/.cjs)", ext)
			} else {
				errMsg = "unable to infer language without file extension"
			}
		}
	}

	globalSession.mu.Lock()
	globalSession.syntaxChecks++
	globalSession.mu.Unlock()

	switch status {
	case "skipped":
		return okResult(fmt.Sprintf("⚠ [InBoost LongRun] Syntax check skipped for `%s`: %s.", filePath, errMsg))
	case "valid":
		return okResult(fmt.Sprintf("✓ [InBoost LongRun] Code syntax is valid (0 syntax errors).\n• Verified target: `%s`\n\nReady for test verification.", filePath))
	default:
		return errResult(fmt.Sprintf("✗ [InBoost LongRun] Syntax validation issue detected in `%s`:\n• Detail: %s\n• Please correct before saving.", filePath, errMsg))
	}
}

func validateBaseRef(ref string) error {
	if ref == "" {
		return nil
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, " \t\r\n\x00") {
		return fmt.Errorf("invalid git base_ref %q", ref)
	}
	return nil
}

const gitEmptyTreeHash = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

func runGit(dir string, args ...string) (string, error) {
	out, _, err := runGitBounded(dir, 4*1024*1024, args...)
	return out, err
}

func runGitBounded(dir string, maxBytes int, args ...string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	hardened := make([]string, 0, len(args)+8)
	hardened = append(hardened,
		"-c", "core.fsmonitor=false",
		"-c", "core.pager=cat",
		"-c", "core.quotepath=false",
		"-c", "diff.external=",
	)
	hardened = append(hardened, args...)
	stdout, stderr, truncated, err := runCmdBounded(ctx, dir, nil, maxBytes, false, "git", hardened...)
	if err != nil {
		errMsg := strings.TrimSpace(string(stderr))
		if errMsg != "" {
			return strings.TrimRight(string(stdout), "\r\n"), truncated, fmt.Errorf("%w (%s)", err, errMsg)
		}
		return strings.TrimRight(string(stdout), "\r\n"), truncated, err
	}
	return strings.TrimRight(string(stdout), "\r\n"), truncated, nil
}

func splitNulPaths(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, "\x00") {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func gitRepoRoot(cwd string) string {
	if top, err := runGit(cwd, "rev-parse", "--show-toplevel"); err == nil && strings.TrimSpace(top) != "" {
		return strings.TrimSpace(top)
	}
	return cwd
}

func toolVerifySyntaxChanged(cwd string, baseRef string) ToolResult {
	if strings.TrimSpace(cwd) == "" {
		cwd = "."
	}
	baseRef = strings.TrimSpace(baseRef)
	if err := validateBaseRef(baseRef); err != nil {
		return errResult(fmt.Sprintf("✗ [InBoost LongRun] %v", err))
	}

	var out string
	var err error
	if baseRef != "" {
		out, err = runGit(cwd, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--diff-filter=ACMRTUXB", "--end-of-options", baseRef+"...HEAD", "--")
		if err != nil {
			out, err = runGit(cwd, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--diff-filter=ACMRTUXB", "--end-of-options", baseRef, "--")
		}
	} else {
		out, err = runGit(cwd, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--diff-filter=ACMRTUXB", "HEAD", "--")
		if err != nil {
			out, err = runGit(cwd, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--diff-filter=ACMRTUXB", gitEmptyTreeHash, "--")
			if err != nil {
				out, err = runGit(cwd, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--diff-filter=ACMRTUXB", "--")
			}
		}
	}
	if err != nil {
		return errResult(fmt.Sprintf("✗ [InBoost LongRun] Failed to list modified files in `%s`: %v", cwd, err))
	}

	relPaths := splitNulPaths(out)
	if baseRef == "" {
		if untracked, uErr := runGit(cwd, "ls-files", "--others", "--exclude-standard", "--full-name", "-z"); uErr == nil {
			seen := make(map[string]bool, len(relPaths))
			for _, p := range relPaths {
				seen[p] = true
			}
			for _, p := range splitNulPaths(untracked) {
				if !seen[p] {
					relPaths = append(relPaths, p)
				}
			}
		}
	}

	gitRoot := gitRepoRoot(cwd)
	var validFiles, skippedFiles, failures []string
	for _, rel := range relPaths {
		full := filepath.Join(gitRoot, rel)
		if isSensitivePath(full) {
			continue
		}
		if isUnsupportedCodeExt(rel) {
			skippedFiles = append(skippedFiles, rel)
			continue
		}
		if !isCheckableCodeExt(rel) {
			continue
		}
		res := toolVerifySyntax(full, "")
		if res.IsError && len(res.Content) > 0 {
			failures = append(failures, res.Content[0].Text)
		} else if len(res.Content) > 0 && strings.HasPrefix(res.Content[0].Text, "⚠") {
			skippedFiles = append(skippedFiles, rel)
		} else {
			validFiles = append(validFiles, rel)
		}
	}

	if len(validFiles) == 0 && len(skippedFiles) == 0 && len(failures) == 0 {
		return okResult("✓ [InBoost LongRun] No modified code files to verify (0 syntax errors).")
	}
	if len(failures) > 0 {
		return errResult(strings.Join(failures, "\n"))
	}
	if len(validFiles) == 0 && len(skippedFiles) > 0 {
		return okResult(fmt.Sprintf("⚠ [InBoost LongRun] Syntax check skipped for %d modified file(s) (checker unavailable): %s", len(skippedFiles), strings.Join(skippedFiles, ", ")))
	}
	if len(skippedFiles) > 0 {
		return okResult(fmt.Sprintf("✓ [InBoost LongRun] Syntax valid across %d modified code file(s): %s\n⚠ Skipped %d file(s) (checker unavailable): %s",
			len(validFiles), strings.Join(validFiles, ", "), len(skippedFiles), strings.Join(skippedFiles, ", ")))
	}
	return okResult(fmt.Sprintf("✓ [InBoost LongRun] Syntax valid across %d modified code file(s): %s", len(validFiles), strings.Join(validFiles, ", ")))
}

var (
	asciiBoxRe   = regexp.MustCompile(`\+[=-]{3,}\+`)
	hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
	debugCallRe  = regexp.MustCompile(`\b(?:pdb|ipdb)\.set_trace\(|\bbreakpoint\s*\(`)
	debuggerRe   = regexp.MustCompile(`^debugger\s*(?:;|//|/\*|$)`)
)

func isDocExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".txt", ".rst":
		return true
	default:
		return false
	}
}

func isUIOrTestFile(path string) bool {
	lower := strings.ToLower(filepath.Base(path))
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsx", ".jsx", ".html", ".htm", ".vue", ".svelte", ".json", ".svg":
		return true
	}
	return strings.HasPrefix(lower, "test_") ||
		strings.Contains(lower, "_test.") ||
		strings.Contains(lower, ".test.") ||
		strings.Contains(lower, ".spec.")
}

func isLockfile(path string) bool {
	lower := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(lower, ".snap") {
		return true
	}
	switch lower {
	case "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "cargo.lock", "go.sum", "poetry.lock", "uv.lock", "composer.lock", "pipfile.lock", "gemfile.lock":
		return true
	default:
		return false
	}
}

func isVisualArtifactExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".mmd", ".drawio", ".excalidraw", ".puml", ".plantuml":
		return true
	default:
		return false
	}
}

func isCommentOrBlankLine(path string, content string) bool {
	t := strings.TrimSpace(content)
	if t == "" {
		return true
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".md" || ext == ".txt" || ext == ".rst" {
		return strings.HasPrefix(t, "<!--")
	}
	for _, p := range []string{"//", "/*", "*/", "-- ", "<!--"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	if strings.HasPrefix(t, "* ") && ext != ".md" {
		return true
	}
	if strings.HasPrefix(t, "#") {
		if ext == ".rs" && (strings.HasPrefix(t, "#[") || strings.HasPrefix(t, "#![")) {
			return false
		}
		for _, directive := range []string{"#include", "#define", "#ifdef", "#ifndef", "#if ", "#elif", "#else", "#endif", "#undef", "#pragma", "#!"} {
			if strings.HasPrefix(t, directive) {
				return false
			}
		}
		return true
	}
	return false
}

func countBoxDrawingRunes(s string) int {
	n := 0
	for _, r := range s {
		if strings.ContainsRune("┌┐└┘├┤┬┴┼╔╗╚╝╠╣╦╩╬─│═║▼▲►◄", r) {
			n++
		}
	}
	return n
}

func hasDecorativeEmoji(s string) bool {
	for _, em := range []string{"🚀", "✨", "🎉", "🔥", "💡", "🌟", "👉", "👇", "🎯", "💪", "⚡"} {
		if strings.Contains(s, em) {
			return true
		}
	}
	return false
}

func hasDebugLeftover(path string, content string) bool {
	if isCommentOrBlankLine(path, content) || isUIOrTestFile(path) {
		return false
	}
	t := strings.TrimSpace(content)
	if strings.HasPrefix(t, "def ") || strings.HasPrefix(t, "func ") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	isUnnamed := path == "" || path == "(diff)"
	if ext == ".py" || isUnnamed {
		if debugCallRe.MatchString(t) {
			return true
		}
	}
	switch ext {
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx":
		return debuggerRe.MatchString(t)
	default:
		if isUnnamed {
			return debuggerRe.MatchString(t)
		}
	}
	return false
}

func cleanDiffHeaderPath(raw string, prefix string) string {
	s := strings.TrimPrefix(raw, prefix)
	if idx := strings.IndexByte(s, '\t'); idx >= 0 {
		s = s[:idx]
	}
	if strings.HasPrefix(s, "\"") && strings.HasSuffix(s, "\"") {
		if unq, err := strconv.Unquote(s); err == nil {
			s = unq
		}
	}
	switch prefix {
	case "--- ":
		s = strings.TrimPrefix(s, "a/")
	case "+++ ":
		s = strings.TrimPrefix(s, "b/")
	}
	return s
}

func isDiffPathSensitive(path string, repoRoot string) bool {
	if isSensitivePath(path) {
		return true
	}
	if repoRoot != "" && path != "" && path != "(diff)" {
		return isSensitivePath(filepath.Join(repoRoot, path))
	}
	return false
}

type diffFileStats struct {
	path            string
	isNew           bool
	isDeleted       bool
	added           int
	deleted         int
	boxDrawingLines int
	asciiBoxLines   int
	hasMermaidOrSVG bool
	hasEmoji        bool
	hasDebug        bool
}

type diffAnalysis struct {
	added             int
	deleted           int
	filesCount        int
	functionalAdded   int
	functionalDeleted int
	warnings          []string
}

func analyzeDiff(diffText string, repoRoot string) diffAnalysis {
	var res diffAnalysis
	var fileOrder []*diffFileStats
	byPath := make(map[string]*diffFileStats)

	getOrCreateFile := func(path string) *diffFileStats {
		if st, ok := byPath[path]; ok {
			return st
		}
		st := &diffFileStats{path: path}
		byPath[path] = st
		fileOrder = append(fileOrder, st)
		return st
	}

	var curFile *diffFileStats
	skipFile := false
	pendingNewFile := false
	pendingDeletedPath := ""
	inHunk := false
	oldRem, newRem := 0, 0

	for _, rawLine := range strings.Split(diffText, "\n") {
		line := strings.TrimRight(rawLine, "\r")

		if inHunk && (oldRem > 0 || newRem > 0) {
			if strings.HasPrefix(line, `\ No newline at end of file`) {
				continue
			}
			if strings.HasPrefix(line, " ") || (line == "" && oldRem > 0 && newRem > 0) {
				if oldRem > 0 {
					oldRem--
				}
				if newRem > 0 {
					newRem--
				}
				if oldRem == 0 && newRem == 0 {
					inHunk = false
				}
				continue
			}
			if strings.HasPrefix(line, "+") && newRem > 0 {
				newRem--
				if oldRem == 0 && newRem == 0 {
					inHunk = false
				}
				goto processAdded
			}
			if strings.HasPrefix(line, "-") && oldRem > 0 {
				oldRem--
				if oldRem == 0 && newRem == 0 {
					inHunk = false
				}
				goto processDeleted
			}
			// Malformed/truncated hunk header: fall through to header parsing.
			inHunk = false
		}

		if strings.HasPrefix(line, "diff --git ") {
			curFile = nil
			skipFile = false
			pendingNewFile = false
			pendingDeletedPath = ""
			inHunk = false
			continue
		}
		if strings.HasPrefix(line, "new file mode ") {
			pendingNewFile = true
			continue
		}
		if strings.HasPrefix(line, "Binary files ") && strings.HasSuffix(line, " differ") {
			if idx := strings.LastIndex(line, " and b/"); idx != -1 {
				binPath := strings.TrimSuffix(line[idx+len(" and b/"):], " differ")
				if isDiffPathSensitive(binPath, repoRoot) {
					curFile = nil
					skipFile = true
				} else {
					skipFile = false
					st := getOrCreateFile(binPath)
					if strings.Contains(line, "Binary files /dev/null and ") {
						st.isNew = true
					}
					curFile = st
				}
			}
			pendingNewFile = false
			pendingDeletedPath = ""
			continue
		}
		if line == "--- /dev/null" {
			pendingNewFile = true
			pendingDeletedPath = ""
			continue
		}
		if strings.HasPrefix(line, "--- ") {
			pendingNewFile = false
			pendingDeletedPath = cleanDiffHeaderPath(line, "--- ")
			continue
		}
		if line == "+++ /dev/null" {
			if pendingDeletedPath != "" && !isDiffPathSensitive(pendingDeletedPath, repoRoot) {
				skipFile = false
				curFile = getOrCreateFile(pendingDeletedPath)
				curFile.isDeleted = true
			} else {
				curFile = nil
				if pendingDeletedPath != "" {
					skipFile = true
				}
			}
			pendingNewFile = false
			pendingDeletedPath = ""
			continue
		}
		if strings.HasPrefix(line, "+++ ") {
			path := cleanDiffHeaderPath(line, "+++ ")
			if isDiffPathSensitive(path, repoRoot) {
				curFile = nil
				skipFile = true
			} else {
				skipFile = false
				curFile = getOrCreateFile(path)
				if pendingNewFile {
					curFile.isNew = true
				}
			}
			pendingNewFile = false
			pendingDeletedPath = ""
			continue
		}
		if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
			oldRem = 1
			if m[2] != "" {
				if v, err := strconv.Atoi(m[2]); err == nil {
					oldRem = v
				}
			}
			newRem = 1
			if m[4] != "" {
				if v, err := strconv.Atoi(m[4]); err == nil {
					newRem = v
				}
			}
			inHunk = oldRem > 0 || newRem > 0
			continue
		}
		if strings.HasPrefix(line, "+") {
			goto processAdded
		}
		if strings.HasPrefix(line, "-") {
			goto processDeleted
		}
		continue

	processAdded:
		{
			if skipFile {
				continue
			}
			content := line[1:]
			st := curFile
			if st == nil {
				st = getOrCreateFile("(diff)")
			}
			if isDiffPathSensitive(st.path, repoRoot) || isLockfile(st.path) {
				continue
			}
			res.added++
			st.added++
			if !isCommentOrBlankLine(st.path, content) {
				res.functionalAdded++
			}
			lower := strings.ToLower(content)
			if strings.Contains(lower, "```mermaid") || (strings.Contains(lower, "<svg") && !isUIOrTestFile(st.path)) {
				st.hasMermaidOrSVG = true
			}
			if !isDocExt(st.path) && !isUIOrTestFile(st.path) && countBoxDrawingRunes(content) >= 2 {
				st.boxDrawingLines++
			}
			if !isDocExt(st.path) && !isUIOrTestFile(st.path) && asciiBoxRe.MatchString(content) {
				st.asciiBoxLines++
			}
			if st.path == "" || (!isDocExt(st.path) && !isUIOrTestFile(st.path)) {
				if hasDecorativeEmoji(content) {
					st.hasEmoji = true
				}
				if hasDebugLeftover(st.path, content) {
					st.hasDebug = true
				}
			}
			continue
		}

	processDeleted:
		{
			if skipFile {
				continue
			}
			content := line[1:]
			st := curFile
			if st == nil {
				st = getOrCreateFile("(diff)")
			}
			if isDiffPathSensitive(st.path, repoRoot) || isLockfile(st.path) {
				continue
			}
			res.deleted++
			st.deleted++
			if !isCommentOrBlankLine(st.path, content) {
				res.functionalDeleted++
			}
		}
	}

	for _, st := range fileOrder {
		if st.path != "(diff)" && !isLockfile(st.path) {
			res.filesCount++
		}
	}
	if res.filesCount == 0 && len(fileOrder) > 0 && !isLockfile(fileOrder[0].path) {
		res.filesCount = 1
	}

	churn := res.added + res.deleted
	allDocs := len(fileOrder) > 0
	for _, st := range fileOrder {
		if !isDocExt(st.path) {
			allDocs = false
			break
		}
	}
	if churn > 0 && res.functionalAdded == 0 && res.functionalDeleted == 0 && !allDocs {
		res.warnings = append(res.warnings, "Diff contains only comments or whitespace (no functional code changes)")
	}

	var visualArtifacts, newMarkdowns, diagramFiles, emojiFiles, debugFiles []string
	for _, st := range fileOrder {
		label := st.path
		if label == "" {
			label = "(diff)"
		}
		if st.added >= 80 && st.deleted >= 80 {
			res.warnings = append(res.warnings, fmt.Sprintf("Possible wholesale rewrite in %s (+%d/-%d)", label, st.added, st.deleted))
		} else if st.deleted >= 80 && st.deleted > 3*st.added {
			res.warnings = append(res.warnings, fmt.Sprintf("Large destructive deletion in %s (+%d/-%d)", label, st.added, st.deleted))
		}
		if isVisualArtifactExt(st.path) && !isUIOrTestFile(st.path) {
			visualArtifacts = append(visualArtifacts, label)
		}
		if st.isNew && strings.EqualFold(filepath.Ext(st.path), ".md") {
			newMarkdowns = append(newMarkdowns, label)
		}
		if st.hasMermaidOrSVG || st.boxDrawingLines >= 2 || st.asciiBoxLines >= 2 {
			diagramFiles = append(diagramFiles, label)
		}
		if st.hasEmoji {
			emojiFiles = append(emojiFiles, label)
		}
		if st.hasDebug {
			debugFiles = append(debugFiles, label)
		}
	}

	if len(visualArtifacts) > 0 {
		res.warnings = append(res.warnings, fmt.Sprintf("Visual/diagram artifact in diff: %s (verify these were requested)", strings.Join(visualArtifacts, ", ")))
	}
	if len(newMarkdowns) > 0 {
		res.warnings = append(res.warnings, fmt.Sprintf("Newly created Markdown doc(s): %s (verify these were requested)", strings.Join(newMarkdowns, ", ")))
	}
	if len(diagramFiles) > 0 {
		res.warnings = append(res.warnings, fmt.Sprintf("Inline diagram / Mermaid / ASCII-art detected in: %s (verify requested)", strings.Join(diagramFiles, ", ")))
	}
	if len(emojiFiles) > 0 {
		res.warnings = append(res.warnings, fmt.Sprintf("Decorative emojis added in source code: %s", strings.Join(emojiFiles, ", ")))
	}
	if len(debugFiles) > 0 {
		res.warnings = append(res.warnings, fmt.Sprintf("Debug breakpoint left in code: %s", strings.Join(debugFiles, ", ")))
	}

	return res
}

func appendUntrackedDiffPreview(cwd string, existingDiff string) (string, []string) {
	untracked, err := runGit(cwd, "ls-files", "--others", "--exclude-standard", "--full-name", "-z")
	if err != nil || untracked == "" {
		return existingDiff, nil
	}
	gitRoot := gitRepoRoot(cwd)
	var b strings.Builder
	var extraWarnings []string
	var oversized []string
	b.WriteString(existingDiff)
	const maxUntrackedTotalBytes = 4 * 1024 * 1024
	const maxUntrackedFiles = 300
	totalAddedBytes := 0
	filesIncluded := 0
	capped := false

	for _, rel := range splitNulPaths(untracked) {
		if filesIncluded >= maxUntrackedFiles || totalAddedBytes >= maxUntrackedTotalBytes {
			capped = true
			break
		}
		full := filepath.Join(gitRoot, rel)
		if isSensitivePath(full) || isLockfile(rel) {
			continue
		}
		if isVisualArtifactExt(rel) {
			fmt.Fprintf(&b, "\ndiff --git a/%s b/%s\nBinary files /dev/null and b/%s differ\n", rel, rel, rel)
			filesIncluded++
			continue
		}
		data, err := readRegularFileBounded(full, 512*1024)
		if err != nil {
			if strings.Contains(err.Error(), "exceeds maximum allowed size") {
				oversized = append(oversized, rel)
			}
			continue
		}
		if bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		if totalAddedBytes+len(data) > maxUntrackedTotalBytes {
			capped = true
			break
		}
		totalAddedBytes += len(data)
		filesIncluded++
		fmt.Fprintf(&b, "\ndiff --git a/%s b/%s\n--- /dev/null\n+++ b/%s\n", rel, rel, rel)
		norm := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		if len(data) > 0 {
			lines := strings.Split(norm, "\n")
			fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
			for _, ln := range lines {
				b.WriteByte('+')
				b.WriteString(ln)
				b.WriteByte('\n')
			}
		}
	}
	if len(oversized) > 0 {
		extraWarnings = append(extraWarnings, fmt.Sprintf("Large untracked file(s) (>512KB) omitted from diff count: %s", strings.Join(oversized, ", ")))
	}
	if capped {
		extraWarnings = append(extraWarnings, "Untracked file preview exceeded 4MB/300-file cap; remaining untracked files were omitted")
	}
	return b.String(), extraWarnings
}

func formatHygieneWarnings(warnings []string) string {
	if len(warnings) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n• Hygiene Warnings:")
	for _, w := range warnings {
		b.WriteString("\n  - ")
		b.WriteString(w)
	}
	return b.String()
}

var diffLockfileExcludes = []string{
	".",
	":(exclude)*package-lock.json",
	":(exclude)*yarn.lock",
	":(exclude)*pnpm-lock.yaml",
	":(exclude)*bun.lock",
	":(exclude)*bun.lockb",
	":(exclude)*Cargo.lock",
	":(exclude)*go.sum",
	":(exclude)*poetry.lock",
	":(exclude)*uv.lock",
	":(exclude)*Pipfile.lock",
	":(exclude)*Gemfile.lock",
	":(exclude)*.snap",
}

func toolVerifyEditScope(diffText string, cwd string, baseRef string, maxLines int) ToolResult {
	if maxLines <= 0 {
		maxLines = 180
	}
	if strings.TrimSpace(cwd) == "" {
		cwd = "."
	}
	baseRef = strings.TrimSpace(baseRef)
	if err := validateBaseRef(baseRef); err != nil {
		return errResult(fmt.Sprintf("✗ [InBoost LongRun] %v", err))
	}

	sourceLabel := "provided diff"
	repoRoot := ""
	diffTruncated := false
	var extraWarnings []string
	if strings.TrimSpace(diffText) == "" {
		repoRoot = gitRepoRoot(cwd)
		var out string
		var err error
		if baseRef != "" {
			args3 := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", baseRef + "...HEAD", "--"}, diffLockfileExcludes...)
			out, diffTruncated, err = runGitBounded(cwd, 8*1024*1024, args3...)
			if err != nil {
				args2 := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", baseRef, "--"}, diffLockfileExcludes...)
				out, diffTruncated, err = runGitBounded(cwd, 8*1024*1024, args2...)
			}
			if err != nil {
				return errResult(fmt.Sprintf("✗ [InBoost LongRun] Failed to read git diff against `%s` in `%s`: %v", baseRef, cwd, err))
			}
			sourceLabel = fmt.Sprintf("git diff %s...HEAD (%s)", baseRef, cwd)
		} else {
			argsHead := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "HEAD", "--"}, diffLockfileExcludes...)
			out, diffTruncated, err = runGitBounded(cwd, 8*1024*1024, argsHead...)
			if err != nil {
				argsEmpty := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", gitEmptyTreeHash, "--"}, diffLockfileExcludes...)
				out2, trunc2, err2 := runGitBounded(cwd, 8*1024*1024, argsEmpty...)
				if err2 != nil {
					argsIdx := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--"}, diffLockfileExcludes...)
					out2, trunc2, err2 = runGitBounded(cwd, 8*1024*1024, argsIdx...)
				}
				if err2 != nil {
					return errResult(fmt.Sprintf("✗ [InBoost LongRun] Failed to read git diff in `%s`: %v", cwd, err))
				}
				out = out2
				diffTruncated = trunc2
			}
			out, extraWarnings = appendUntrackedDiffPreview(cwd, out)
			sourceLabel = "git diff (" + cwd + ")"
		}
		diffText = out
	}

	analysis := analyzeDiff(diffText, repoRoot)
	if diffTruncated {
		analysis.warnings = append(analysis.warnings, "Git diff exceeded 8MB buffer and was truncated; scope count may be incomplete")
	}
	analysis.warnings = append(analysis.warnings, extraWarnings...)
	churn := analysis.added + analysis.deleted
	globalSession.mu.Lock()
	globalSession.diffsChecked++
	globalSession.mu.Unlock()

	warningBlock := formatHygieneWarnings(analysis.warnings)

	if churn == 0 && len(analysis.warnings) == 0 {
		return okResult(fmt.Sprintf("ℹ [InBoost LongRun] Edit scope check (%s): no modifications detected (0 lines changed).", sourceLabel))
	}
	if churn <= maxLines {
		return okResult(fmt.Sprintf("✓ [InBoost LongRun] Edit scope verification passed (%s):\n• Scope: **%d lines modified** (+%d/-%d across %d file(s)) within limit (%d lines)\n• Status: **COMPLIANT** (Focused modification preserved)%s",
			sourceLabel, churn, analysis.added, analysis.deleted, analysis.filesCount, maxLines, warningBlock))
	}
	return errResult(fmt.Sprintf("⚠ [InBoost LongRun] Edit scope exceeds policy limit (%s):\n• Scope: **%d lines modified** (+%d/-%d across %d file(s)) > limit **%d lines**\n• Recommendation: Keep changes minimal and isolated.%s",
		sourceLabel, churn, analysis.added, analysis.deleted, analysis.filesCount, maxLines, warningBlock))
}
