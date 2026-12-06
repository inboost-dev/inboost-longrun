package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func isNonCodeDocExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md", ".rst", ".csv", ".log":
		return true
	default:
		return false
	}
}

func toolViewOutline(filePath string, language string, withLineNumbers bool, maxSignatures int) ToolResult {
	if strings.TrimSpace(filePath) == "" {
		return errResult("Error: file_path is required.")
	}
	if isSensitivePath(filePath) {
		return errResult(fmt.Sprintf("Error: refusing to read sensitive credential/env file `%s`.", filePath))
	}
	if isNonCodeDocExt(filePath) {
		return okResult(fmt.Sprintf("Non-code file (`%s`); read directly with a targeted line range.", filePath))
	}
	if maxSignatures <= 0 {
		maxSignatures = 60
	}
	if maxSignatures > 500 {
		maxSignatures = 500
	}

	outlineText, mode, totalLines, outlineCount, origTokens, outTokens, err := extractAstOutline(filePath, language, withLineNumbers, maxSignatures)
	if err != nil {
		return errResult(fmt.Sprintf("Error reading file: %v", err))
	}
	if origTokens > outTokens {
		globalSession.addSavings(origTokens - outTokens)
	}
	globalSession.mu.Lock()
	globalSession.outlinesGenerated++
	globalSession.mu.Unlock()

	return okResult(fmt.Sprintf("### %s outline [%s] (%d declarations, %d total lines)\n```\n%s\n```",
		filePath, mode, outlineCount, totalLines, outlineText))
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func isSensitivePathRaw(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	slash := strings.ReplaceAll(filepath.ToSlash(strings.ToLower(p)), "\\", "/")
	if slash == "/proc" || strings.HasPrefix(slash, "/proc/") || slash == "/sys" || strings.HasPrefix(slash, "/sys/") {
		return true
	}
	if strings.Contains(slash, "/.config/gh/") || strings.HasSuffix(slash, "/.config/gh") ||
		strings.Contains(slash, "/.config/gcloud/") || strings.HasSuffix(slash, "/.config/gcloud") ||
		strings.HasSuffix(slash, "/.codex/auth.json") ||
		strings.HasSuffix(slash, "/.claude/.credentials.json") ||
		strings.HasSuffix(slash, "/.git/config") {
		return true
	}
	for _, seg := range strings.Split(slash, "/") {
		switch seg {
		case ".ssh", ".aws", ".kube", ".gnupg", ".docker", ".azure", ".gcloud":
			return true
		}
	}
	base := strings.ToLower(filepath.Base(slash))
	if idx := strings.IndexByte(base, ':'); idx >= 0 {
		base = base[:idx]
	}
	base = strings.TrimRight(base, " .")
	if strings.HasPrefix(base, ".env") || strings.HasSuffix(base, ".env") {
		return true
	}
	if strings.HasPrefix(base, "secrets.") || strings.Contains(base, ".tfstate") {
		return true
	}
	if !strings.HasSuffix(base, ".pub") {
		for _, keyPrefix := range []string{"id_rsa", "id_ed25519", "id_ecdsa", "id_dsa"} {
			if base == keyPrefix || strings.HasPrefix(base, keyPrefix+"_") || strings.HasPrefix(base, keyPrefix+"-") || strings.HasPrefix(base, keyPrefix+".") {
				return true
			}
		}
	}
	if strings.HasPrefix(base, "credentials") && strings.HasSuffix(base, ".json") {
		return true
	}
	if strings.Contains(slash, "/.cargo/") && strings.HasPrefix(base, "credentials") {
		return true
	}
	switch base {
	case ".npmrc", ".pypirc", ".netrc", ".git-credentials", ".pgpass",
		"kubeconfig", "secret.yaml", "secret.yml", "secret.json",
		".vault-token", ".claude.json", "application_default_credentials.json",
		".htpasswd", ".my.cnf":
		return true
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kdbx", ".tfvars", ".tfstate", ".ppk":
		return true
	}
	return false
}

func isSensitivePath(path string) bool {
	if isSensitivePathRaw(path) {
		return true
	}
	if abs, err := filepath.Abs(path); err == nil && isSensitivePathRaw(abs) {
		return true
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		if isSensitivePathRaw(real) {
			return true
		}
		if absReal, err2 := filepath.Abs(real); err2 == nil && isSensitivePathRaw(absReal) {
			return true
		}
	}
	return false
}

func readFileCap(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("file `%s` exceeds maximum allowed size (%d bytes)", path, maxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file `%s` exceeds maximum allowed size (%d bytes)", path, maxBytes)
	}
	return data, nil
}

func readRegularFileBounded(path string, maxBytes int64) ([]byte, error) {
	if isSensitivePath(path) {
		return nil, fmt.Errorf("refusing to read sensitive credential/env file `%s`", path)
	}
	target := path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		target = real
		if isSensitivePath(target) {
			return nil, fmt.Errorf("refusing to read sensitive credential/env file `%s`", path)
		}
	}
	return readFileCap(target, maxBytes)
}

func quickToolVersion(bin string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, _, _, err := runCmdBounded(ctx, "", nil, 4096, true, bin, args...)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	return truncateRunes(line, 80)
}

func toolEnvProbe(cwd string) ToolResult {
	if strings.TrimSpace(cwd) == "" {
		cwd = "."
	}
	absDir, err := filepath.Abs(cwd)
	if err != nil {
		absDir = cwd
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		return errResult(fmt.Sprintf("Error: directory not found: %s", cwd))
	}

	gitInfo := "no-git"
	if branch, bErr := runGit(absDir, "rev-parse", "--abbrev-ref", "HEAD"); bErr == nil {
		if sha, sErr := runGit(absDir, "rev-parse", "--short", "HEAD"); sErr == nil {
			gitInfo = fmt.Sprintf("%s@%s", strings.TrimSpace(branch), strings.TrimSpace(sha))
		} else {
			gitInfo = "git"
		}
	} else if _, err := os.Stat(filepath.Join(absDir, ".git")); err == nil {
		gitInfo = "git"
	}

	manifestCandidates := []string{
		"pyproject.toml", "setup.py", "setup.cfg", "requirements.txt",
		"go.mod", "Cargo.toml", "package.json", "pnpm-lock.yaml", "yarn.lock", "Makefile",
	}
	var manifests []string
	manifestSet := make(map[string]bool)
	for _, m := range manifestCandidates {
		if _, err := os.Stat(filepath.Join(absDir, m)); err == nil {
			manifests = append(manifests, m)
			manifestSet[m] = true
		}
	}
	manifestStr := "none"
	if len(manifests) > 0 {
		manifestStr = strings.Join(manifests, ", ")
	}

	var venvs []string
	for _, v := range []string{".venv", "venv", ".tox"} {
		if st, err := os.Stat(filepath.Join(absDir, v)); err == nil && st.IsDir() {
			venvs = append(venvs, v)
		}
	}

	isPy := manifestSet["pyproject.toml"] || manifestSet["setup.py"] || manifestSet["setup.cfg"] || manifestSet["requirements.txt"] || len(venvs) > 0
	isGo := manifestSet["go.mod"]
	isRs := manifestSet["Cargo.toml"]
	isJS := manifestSet["package.json"] || manifestSet["pnpm-lock.yaml"] || manifestSet["yarn.lock"]
	anyStack := isPy || isGo || isRs || isJS

	var toolNames []string
	if !anyStack || isPy {
		toolNames = append(toolNames, "python3", "python", "pytest", "ruff", "uv")
	}
	if !anyStack || isGo {
		toolNames = append(toolNames, "go", "gofmt")
	}
	if !anyStack || isRs {
		toolNames = append(toolNames, "cargo", "rustc", "rustfmt")
	}
	if !anyStack || isJS {
		toolNames = append(toolNames, "node", "npm", "pnpm", "yarn", "vitest", "jest", "tsc")
	}
	toolNames = append(toolNames, "git", "rg")

	var foundTools []string
	foundSet := make(map[string]bool)
	for _, name := range toolNames {
		if p, err := exec.LookPath(name); err == nil {
			foundSet[name] = true
			entry := name
			switch name {
			case "python3", "cargo", "node":
				if v := quickToolVersion(p, "--version"); v != "" {
					entry = fmt.Sprintf("%s [%s]", name, v)
				}
			case "go":
				if v := quickToolVersion(p, "version"); v != "" {
					entry = fmt.Sprintf("%s [%s]", name, v)
				}
			}
			foundTools = append(foundTools, entry)
		} else if name == "vitest" || name == "jest" {
			for _, relBin := range []string{filepath.Join("node_modules", ".bin", name), filepath.Join("node_modules", ".bin", name+".cmd")} {
				if _, stErr := os.Stat(filepath.Join(absDir, relBin)); stErr == nil {
					foundSet[name] = true
					foundTools = append(foundTools, name+" [local]")
					break
				}
			}
		}
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("OS: %s/%s (%dc) | Git: %s | Manifests: %s", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), gitInfo, manifestStr))
	if len(venvs) > 0 {
		parts = append(parts, "Venvs: "+strings.Join(venvs, ", "))
	}
	if len(foundTools) > 0 {
		parts = append(parts, "Tools: "+strings.Join(foundTools, ", "))
	}

	var suggestions []string
	if isPy {
		venvPytest := ""
		for _, cand := range []string{".venv/bin/pytest", "venv/bin/pytest", ".venv/Scripts/pytest.exe", "venv/Scripts/pytest.exe"} {
			if _, err := os.Stat(filepath.Join(absDir, cand)); err == nil {
				venvPytest = cand
				break
			}
		}
		if venvPytest != "" {
			suggestions = append(suggestions, venvPytest+" -q <test_file>")
		} else if foundSet["pytest"] {
			suggestions = append(suggestions, "pytest -q <test_file>")
		} else if foundSet["python3"] {
			suggestions = append(suggestions, "python3 -m unittest <test_module>")
		}
	}
	if isGo && foundSet["go"] {
		suggestions = append(suggestions, "go test ./...")
	}
	if isRs && foundSet["cargo"] {
		suggestions = append(suggestions, "cargo test -p <pkg> -- <filter>")
	}
	if isJS {
		if foundSet["vitest"] {
			suggestions = append(suggestions, "npx vitest run <file>")
		} else if foundSet["jest"] {
			suggestions = append(suggestions, "npx jest <file>")
		} else if foundSet["npm"] {
			suggestions = append(suggestions, "npm test -- <file>")
		}
	}
	if len(suggestions) > 0 {
		parts = append(parts, "Test: "+strings.Join(suggestions, " | "))
	}
	return okResult(strings.Join(parts, "\n"))
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func compileSymbolMatcher(symbol string) *regexp.Regexp {
	if symbol == "" {
		return nil
	}
	pat := regexp.QuoteMeta(symbol)
	if isWordByte(symbol[0]) {
		pat = `\b` + pat
	}
	if isWordByte(symbol[len(symbol)-1]) {
		pat = pat + `\b`
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil
	}
	return re
}

func matchesSymbol(s string, symbol string, re *regexp.Regexp) bool {
	if re != nil {
		return re.MatchString(s)
	}
	return strings.Contains(s, symbol)
}

func isDeclarationForSymbol(trimmed string, symbol string, re *regexp.Regexp) bool {
	if !matchesSymbol(trimmed, symbol, re) {
		return false
	}
	for _, group := range [][]string{braceScopePrefixes, topLevelOnlyPrefixes, pythonFallbackPrefixes} {
		for _, p := range group {
			if strings.HasPrefix(trimmed, p) {
				return true
			}
		}
	}
	return false
}

func toolReadSlice(filePath string, startLine int, endLine int, symbol string, maxLines int) ToolResult {
	if strings.TrimSpace(filePath) == "" {
		return errResult("Error: file_path is required.")
	}
	data, err := readRegularFileBounded(filePath, 8*1024*1024)
	if err != nil {
		return errResult(fmt.Sprintf("Error reading file: %v", err))
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return errResult(fmt.Sprintf("Error: binary file skipped (%s).", filePath))
	}

	if maxLines <= 0 {
		maxLines = 150
	}
	if maxLines > 300 {
		maxLines = 300
	}
	if len(data) == 0 {
		return okResult(fmt.Sprintf("### %s (empty file)", filePath))
	}

	normalized := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	lines := strings.Split(normalized, "\n")
	totalLines := len(lines)

	sym := strings.TrimSpace(symbol)
	capped := false
	symbolUsed := false
	if sym != "" && startLine <= 0 {
		symbolUsed = true
		symRe := compileSymbolMatcher(sym)
		matchedLine := 0
		for i, ln := range lines {
			if isDeclarationForSymbol(strings.TrimSpace(ln), sym, symRe) {
				matchedLine = i + 1
				break
			}
		}
		if matchedLine == 0 {
			for i, ln := range lines {
				if matchesSymbol(ln, sym, symRe) {
					matchedLine = i + 1
					break
				}
			}
		}
		if matchedLine == 0 {
			return errResult(fmt.Sprintf("Symbol `%s` not found in `%s`.", sym, filePath))
		}
		startLine = matchedLine - 2
		if startLine < 1 {
			startLine = 1
		}
		endLine = startLine + maxLines - 1
		if endLine < totalLines {
			capped = true
		}
	}

	if startLine <= 0 {
		startLine = 1
	}
	if startLine > totalLines {
		return errResult(fmt.Sprintf("Error: start_line %d exceeds total lines (%d) in `%s`.", startLine, totalLines, filePath))
	}
	if endLine <= 0 || endLine < startLine {
		endLine = startLine + maxLines - 1
		if endLine < totalLines {
			capped = true
		}
	}
	if endLine-startLine+1 > maxLines {
		endLine = startLine + maxLines - 1
		capped = true
	}
	if endLine > totalLines {
		endLine = totalLines
	}

	numbered := make([]string, 0, endLine-startLine+1)
	for i := startLine - 1; i < endLine; i++ {
		numbered = append(numbered, fmt.Sprintf("%5d: %s", i+1, strings.TrimRight(lines[i], "\r")))
	}
	sliceText := strings.Join(numbered, "\n")

	origTokens := int64(len(data) / 4)
	sliceTokens := int64(len(sliceText) / 4)
	if origTokens > sliceTokens {
		globalSession.addSliceSavings(filePath, origTokens-sliceTokens)
	} else {
		globalSession.addSliceSavings(filePath, 0)
	}

	header := fmt.Sprintf("### %s [lines %d..%d of %d]", filePath, startLine, endLine, totalLines)
	if symbolUsed {
		header += fmt.Sprintf(" (symbol: `%s`)", sym)
	}
	footer := ""
	if capped && endLine < totalLines {
		footer = fmt.Sprintf("\n\n... (capped at %d lines; pass --start %d / start_line=%d to continue)", maxLines, endLine+1, endLine+1)
	}
	return okResult(fmt.Sprintf("%s\n```\n%s\n```%s", header, sliceText, footer))
}

var searchSkipDirs = map[string]bool{
	".git":          true,
	"node_modules":  true,
	"vendor":        true,
	"dist":          true,
	"build":         true,
	"target":        true,
	"__pycache__":   true,
	".venv":         true,
	"venv":          true,
	".tox":          true,
	".mypy_cache":   true,
	".pytest_cache": true,
	".ruff_cache":   true,
	".next":         true,
	".cache":        true,
	"coverage":      true,
	".ssh":          true,
	".aws":          true,
	".kube":         true,
	".gnupg":        true,
	".docker":       true,
	".azure":        true,
	".gcloud":       true,
}

func toolSearchSymbols(query string, cwd string, globPattern string, caseSensitive bool, maxResults int) ToolResult {
	if strings.TrimSpace(query) == "" {
		return errResult("Error: query is required.")
	}
	if strings.TrimSpace(cwd) == "" {
		cwd = "."
	}
	cleanCwd := filepath.Clean(cwd)
	absCwd, absErr := filepath.Abs(cleanCwd)
	if absErr == nil {
		checkRoot := absCwd
		if realCwd, rErr := filepath.EvalSymlinks(absCwd); rErr == nil {
			checkRoot = realCwd
		}
		if checkRoot == filepath.VolumeName(checkRoot)+string(filepath.Separator) {
			return errResult("Error: refusing unbounded root search; pass a workspace or subdirectory in `cwd`.")
		}
		if isSensitivePath(checkRoot) || strings.EqualFold(filepath.Base(checkRoot), ".git") {
			return errResult(fmt.Sprintf("Error: refusing to search sensitive directory `%s`.", cwd))
		}
	}
	info, err := os.Stat(cleanCwd)
	if err != nil || !info.IsDir() {
		return errResult(fmt.Sprintf("Error: directory not found: %s", cwd))
	}
	if globPattern != "" {
		if _, gErr := filepath.Match(globPattern, ""); gErr != nil {
			return errResult(fmt.Sprintf("Error: invalid glob pattern `%s`: %v", globPattern, gErr))
		}
	}

	if maxResults <= 0 {
		maxResults = 50
	}
	if maxResults > 100 {
		maxResults = 100
	}

	needle := query
	if !caseSensitive {
		needle = strings.ToLower(query)
	}

	var matches []string
	truncated := false
	limitNote := ""
	filesScanned := 0
	const maxFilesScanned = 20000
	deadline := time.Now().Add(10 * time.Second)

	_ = filepath.WalkDir(cleanCwd, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if path != cleanCwd && searchSkipDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if filesScanned >= maxFilesScanned || time.Now().After(deadline) {
			truncated = true
			limitNote = "scan limit reached"
			return fs.SkipAll
		}
		if !d.Type().IsRegular() || isSensitivePath(path) {
			return nil
		}
		if globPattern != "" {
			ok, mErr := filepath.Match(globPattern, d.Name())
			if mErr != nil || !ok {
				return nil
			}
		}
		finfo, iErr := d.Info()
		if iErr != nil || finfo.Size() > 1024*1024 {
			return nil
		}
		data, rErr := readRegularFileBounded(path, 1024*1024)
		if rErr != nil {
			return nil
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		filesScanned++
		rel, rErr := filepath.Rel(cleanCwd, path)
		if rErr != nil {
			rel = path
		}

		for idx, ln := range strings.Split(string(data), "\n") {
			hay := ln
			if !caseSensitive {
				hay = strings.ToLower(ln)
			}
			if strings.Contains(hay, needle) {
				trimmed := strings.TrimSpace(strings.TrimRight(ln, "\r"))
				if len([]rune(trimmed)) > 200 {
					trimmed = truncateRunes(trimmed, 200) + "..."
				}
				matches = append(matches, fmt.Sprintf("%s:%d: %s", filepath.ToSlash(rel), idx+1, trimmed))
				if len(matches) >= maxResults {
					truncated = true
					return fs.SkipAll
				}
			}
		}
		return nil
	})

	if len(matches) == 0 {
		msg := fmt.Sprintf("No matches for `%s` in `%s` (%d files scanned).", query, cleanCwd, filesScanned)
		if limitNote != "" {
			msg = fmt.Sprintf("No matches for `%s` in `%s` (%d files scanned; %s).", query, cleanCwd, filesScanned, limitNote)
		}
		return okResult(msg)
	}

	header := fmt.Sprintf("### [InBoost LongRun] Search `%s` (%d match(es), %d files scanned)", query, len(matches), filesScanned)
	if truncated {
		if limitNote != "" {
			header += fmt.Sprintf(" [%s]", limitNote)
		} else {
			header += fmt.Sprintf(" [capped at %d]", maxResults)
		}
	}
	return okResult(header + "\n```\n" + strings.Join(matches, "\n") + "\n```")
}
