package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	userFrameRe         = regexp.MustCompile(`(?:\.(?:py|pyw|ts|tsx|js|jsx|mjs|cjs|rs|go):\d+|\.(?:ts|tsx)\(\d+,\d+\)|File "[^"]+\.(?:py|pyw)", line \d+)`)
	ansiEscapeRe        = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	pyExceptionHeaderRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*(?:Error|Exception|Failure):(?:\s|$)`)
	makeCmdRe           = regexp.MustCompile(`(?:^|[;&|]\s*)make(?:\s|$)`)
	forceFlagRe         = regexp.MustCompile(`(?:^|\s)--force-full-suite(?:\s|$)`)
	rustRunningTestsRe  = regexp.MustCompile(`running [1-9]\d* test`)
	goPassedPkgRe       = regexp.MustCompile(`(?m)^ok\s+`)
)

func stripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	return ansiEscapeRe.ReplaceAllString(s, "")
}

func isTargetedReadCommand(rawCmd string) bool {
	lower := strings.ToLower(rawCmd)
	testTokens := []string{
		"pytest", "runtests.py", "unittest", "cargo test", "go test",
		"npm test", "pnpm test", "yarn test", "vitest", "jest",
	}
	for _, tok := range testTokens {
		if strings.Contains(lower, tok) {
			return false
		}
	}
	readTokens := []string{
		"sed -n", "rg ", "grep ", "cat ", "head ", "tail ",
		"git diff", "git show", "git status", "git log",
		"awk ", "nl ", "ast-grep", "sg ",
	}
	for _, tok := range readTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

type testCrusherConfig struct {
	Enabled       bool
	MaxFrames     int
	MaxFailures   int
	MaxAssertions int
	TailLines     int
}

type bashFilterConfig struct {
	Enabled  bool
	MinLines int
	MinBytes int
}

func envBoolDefault(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "0", "false", "off", "no":
		return false
	case "1", "true", "on", "yes":
		return true
	default:
		return def
	}
}

func envIntDefault(key string, def int, allowZero bool) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || (!allowZero && n == 0) {
		return def
	}
	return n
}

func loadBashFilterConfig() bashFilterConfig {
	return bashFilterConfig{
		Enabled:  envBoolDefault("INBOOST_BASH_FILTER_ENABLED", true),
		MinLines: envIntDefault("INBOOST_BASH_FILTER_MIN_LINES", 400, false),
		MinBytes: envIntDefault("INBOOST_BASH_FILTER_MIN_BYTES", 32000, false),
	}
}

func loadTestCrusherConfig() testCrusherConfig {
	return testCrusherConfig{
		Enabled:       envBoolDefault("INBOOST_TEST_CRUSHER_ENABLED", true),
		MaxFrames:     envIntDefault("INBOOST_TEST_CRUSHER_MAX_FRAMES", 10, true),
		MaxFailures:   envIntDefault("INBOOST_TEST_CRUSHER_MAX_FAILURES", 8, true),
		MaxAssertions: envIntDefault("INBOOST_TEST_CRUSHER_MAX_ASSERTIONS", 10, true),
		TailLines:     envIntDefault("INBOOST_TEST_CRUSHER_TAIL_LINES", 15, true),
	}
}

func compressPassedTestOutput(rawCmd string, raw string, elapsedSec float64) string {
	cfg := loadBashFilterConfig()
	if !cfg.Enabled {
		return raw
	}
	lines := strings.Split(strings.TrimRight(raw, "\r\n"), "\n")
	if isTargetedReadCommand(rawCmd) && len(lines) <= 800 && len(raw) <= 64000 {
		return raw
	}
	if len(lines) <= cfg.MinLines && len(raw) <= cfg.MinBytes {
		return raw
	}
	const headCount = 20
	const tailCount = 60
	if len(lines) <= headCount+tailCount {
		return raw
	}
	tailStart := len(lines) - tailCount
	omitted := tailStart - headCount
	out := make([]string, 0, headCount+tailCount+1)
	out = append(out, lines[:headCount]...)
	out = append(out, fmt.Sprintf("... [InBoost L0 Bash Filter: %d verbose lines compressed in %.2fs] ...", omitted, elapsedSec))
	out = append(out, lines[tailStart:]...)
	return strings.Join(out, "\n") + "\n"
}

func isFrameworkNoiseLine(s string) bool {
	norm := strings.ReplaceAll(s, "\\", "/")
	return strings.Contains(norm, "/site-packages/") ||
		strings.Contains(norm, "/dist-packages/") ||
		strings.Contains(norm, "/_pytest/") ||
		strings.Contains(norm, "/pluggy/") ||
		((strings.Contains(norm, "/lib/python") || strings.Contains(norm, "/python3")) && strings.Contains(norm, "/unittest/")) ||
		strings.Contains(norm, "node_modules") ||
		strings.Contains(norm, "<frozen ")
}

func isFailureHeaderLine(s string) bool {
	return pyExceptionHeaderRe.MatchString(s) ||
		strings.HasPrefix(s, "FAILED") ||
		strings.HasPrefix(s, "FAIL:") ||
		strings.HasPrefix(s, "FAIL\t") ||
		strings.HasPrefix(s, "FAIL ") ||
		strings.HasPrefix(s, "--- FAIL:") ||
		strings.HasPrefix(s, "test result: FAILED") ||
		strings.HasPrefix(s, "error[E") ||
		strings.HasPrefix(s, "error: ") ||
		strings.HasPrefix(s, "● ") ||
		strings.HasPrefix(s, "✕ ") ||
		strings.HasPrefix(s, "× ") ||
		strings.HasPrefix(s, "npm ERR!") ||
		strings.HasPrefix(s, "npm error") ||
		strings.Contains(s, "): error TS") ||
		strings.Contains(s, ": error TS") ||
		strings.HasPrefix(s, "ERROR: failed to solve:") ||
		strings.HasPrefix(s, "failed to build:") ||
		strings.HasPrefix(s, "executor failed running") ||
		strings.HasPrefix(s, "ERROR:") ||
		strings.HasPrefix(s, "panic:") ||
		(strings.HasPrefix(s, "thread '") && strings.Contains(s, "panicked"))
}

func isAssertionLine(s string) bool {
	return strings.HasPrefix(s, "> ") ||
		strings.HasPrefix(s, "E   ") ||
		strings.HasPrefix(s, "Expected:") ||
		strings.HasPrefix(s, "Received:") ||
		strings.HasPrefix(s, "left:") ||
		strings.HasPrefix(s, "right:") ||
		strings.HasPrefix(s, "assertion ") ||
		strings.HasPrefix(s, "- Expected") ||
		strings.HasPrefix(s, "+ Received") ||
		strings.HasPrefix(s, "expected:") ||
		strings.HasPrefix(s, "actual")
}

func toolCleanTestLog(rawTrace string) ToolResult {
	if strings.TrimSpace(rawTrace) == "" {
		return errResult("Empty test log provided.")
	}

	cfg := loadTestCrusherConfig()
	if !cfg.Enabled {
		return okResult(rawTrace)
	}

	origTokens := int64(len(rawTrace) / 4)
	if origTokens <= 0 {
		origTokens = 1
	}

	lines := strings.Split(strings.TrimRight(rawTrace, "\r\n"), "\n")
	var failureHeaders, assertions, userFrames []string

	for _, line := range lines {
		cleanLine := stripANSI(line)
		s := strings.TrimSpace(cleanLine)
		if s == "" || isFrameworkNoiseLine(s) {
			continue
		}
		matchedHeader := isFailureHeaderLine(s)
		if matchedHeader {
			if cfg.MaxFailures == 0 || len(failureHeaders) < cfg.MaxFailures {
				failureHeaders = append(failureHeaders, s)
			}
		}
		if userFrameRe.MatchString(s) {
			userFrames = append(userFrames, s)
		} else if !matchedHeader && isAssertionLine(s) {
			if cfg.MaxAssertions == 0 || len(assertions) < cfg.MaxAssertions {
				assertions = append(assertions, s)
			}
		}
	}

	if len(failureHeaders) == 0 {
		for i := len(lines) - 1; i >= 0; i-- {
			if s := strings.TrimSpace(stripANSI(lines[i])); s != "" {
				failureHeaders = append(failureHeaders, s)
				break
			}
		}
	}
	if len(failureHeaders) == 0 {
		failureHeaders = []string{"Test execution failure detected"}
	}

	parts := []string{
		"### [InBoost LongRun] Test Failure Summary",
		"**Key Failures:**",
	}
	for _, h := range failureHeaders {
		parts = append(parts, fmt.Sprintf("• `%s`", h))
	}
	if len(assertions) > 0 {
		parts = append(parts, "**Failing Assertions:**")
		for _, a := range assertions {
			parts = append(parts, fmt.Sprintf("  %s", a))
		}
	}
	if cfg.MaxFrames > 0 {
		selectedFrames := userFrames
		if len(selectedFrames) > cfg.MaxFrames {
			selectedFrames = selectedFrames[len(selectedFrames)-cfg.MaxFrames:]
		}
		if len(selectedFrames) == 0 {
			selectedFrames = []string{"(framework internal)"}
		}
		parts = append(parts, "**Call Stack (User Code):**")
		for _, f := range selectedFrames {
			parts = append(parts, fmt.Sprintf("• `%s`", f))
		}
	}

	if cfg.TailLines > 0 && len(lines) > 0 {
		cleanTail := make([]string, 0, cfg.TailLines)
		for i := len(lines) - 1; i >= 0 && len(cleanTail) < cfg.TailLines; i-- {
			clean := stripANSI(lines[i])
			s := strings.TrimSpace(clean)
			if s == "" || isFrameworkNoiseLine(s) {
				continue
			}
			cleanTail = append(cleanTail, clean)
		}
		slices.Reverse(cleanTail)
		if len(cleanTail) > 0 {
			parts = append(parts, "--- Filtered output tail ---")
			parts = append(parts, cleanTail...)
		}
	}

	crushedText := strings.Join(parts, "\n")
	crushedTokens := int64(len(crushedText) / 4)
	if crushedTokens <= 0 {
		crushedTokens = 1
	}
	if origTokens > crushedTokens {
		globalSession.addSavings(origTokens - crushedTokens)
	}
	globalSession.mu.Lock()
	globalSession.tracesCrushed++
	globalSession.mu.Unlock()

	summaryLines := len(strings.Split(crushedText, "\n")) + 1
	parts = append(parts, fmt.Sprintf("[crushed %d -> %d lines]", len(lines), summaryLines))
	return okResult(strings.Join(parts, "\n"))
}

const maxActivityBufferBytes = 16 * 1024 * 1024

type activityBuffer struct {
	mu           sync.Mutex
	buf          bytes.Buffer
	lastActivity atomic.Int64
	truncated    bool
}

func (ab *activityBuffer) Write(p []byte) (int, error) {
	ab.mu.Lock()
	defer ab.mu.Unlock()
	ab.lastActivity.Store(time.Now().UnixNano())
	rem := maxActivityBufferBytes - ab.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			_, _ = ab.buf.Write(p)
		} else {
			_, _ = ab.buf.Write(p[:rem])
			ab.truncated = true
		}
	} else {
		ab.truncated = true
	}
	return len(p), nil
}

func (ab *activityBuffer) Bytes() []byte {
	ab.mu.Lock()
	defer ab.mu.Unlock()
	cp := make([]byte, ab.buf.Len())
	copy(cp, ab.buf.Bytes())
	return cp
}

type runMode struct {
	idleTimeout time.Duration
	maxWallTime time.Duration
	modeDesc    string
}

func getRunMode(command string, hasForceFlag bool) runMode {
	trimmed := strings.ToLower(strings.TrimSpace(command))
	if os.Getenv("INBOOST_ALLOW_FULL_REGRESSION") == "1" || hasForceFlag {
		return runMode{
			idleTimeout: 60 * time.Second,
			maxWallTime: 360 * time.Second,
			modeDesc:    "Full-Suite Verification",
		}
	}

	isBuild := strings.Contains(trimmed, "cargo check") ||
		strings.Contains(trimmed, "cargo build") ||
		strings.Contains(trimmed, "npm run build") ||
		strings.Contains(trimmed, "npm install") ||
		strings.Contains(trimmed, "pip install") ||
		strings.Contains(trimmed, "go build") ||
		makeCmdRe.MatchString(trimmed)
	if isBuild {
		return runMode{
			idleTimeout: 45 * time.Second,
			maxWallTime: 240 * time.Second,
			modeDesc:    "Build/Compilation",
		}
	}

	idleSec := envIntDefault("INBOOST_TEST_TIMEOUT", 35, false)
	if idleSec > 3600 {
		idleSec = 3600
	}
	idleDur := time.Duration(idleSec) * time.Second
	maxWall := 90 * time.Second
	if maxWall < idleDur*2 {
		maxWall = idleDur * 2
		if maxWall > 7200*time.Second {
			maxWall = 7200 * time.Second
		}
	}
	return runMode{
		idleTimeout: idleDur,
		maxWallTime: maxWall,
		modeDesc:    "Targeted Unit Test",
	}
}

func extractCommandEnvOverrides(command string, extraEnv []string) (allowFull bool, strippedCmd string) {
	allowFull = os.Getenv("INBOOST_ALLOW_FULL_REGRESSION") == "1"
	for _, kv := range extraEnv {
		if kv == "INBOOST_ALLOW_FULL_REGRESSION=1" {
			allowFull = true
		}
	}
	fields := strings.Fields(command)
	i := 0
	for i < len(fields) {
		tok := fields[i]
		if tok == "INBOOST_ALLOW_FULL_REGRESSION=1" {
			allowFull = true
			i++
			continue
		}
		if strings.HasPrefix(tok, "INBOOST_ALLOW_FULL_REGRESSION=") || strings.HasPrefix(tok, "INBOOST_TEST_TIMEOUT=") {
			i++
			continue
		}
		break
	}
	strippedCmd = strings.Join(fields[i:], " ")
	if strippedCmd == "" {
		strippedCmd = command
	}
	return allowFull, strippedCmd
}

func isUnconstrainedSuite(command string) (bool, string) {
	norm := strings.Join(strings.Fields(command), " ")
	switch norm {
	case "cargo test", "cargo test --workspace":
		return true, "Unconstrained workspace 'cargo test' blocked during iteration. Use fast type-check 'cargo check --tests' or targeted 'cargo test <filter>' (or 'cargo test -p <pkg> -- <filter>' in workspaces)."
	case "npm test", "pnpm test", "yarn test":
		return true, "Unconstrained workspace npm test blocked. Pass targeted file: 'npm test -- <file>'."
	case "pytest", "python -m pytest", "python3 -m pytest":
		return true, "Unconstrained global pytest blocked. Pass targeted test: 'pytest <file> -k <filter>'."
	default:
		return false, ""
	}
}

func tailLinesBounded(raw string, maxLines int) string {
	trimmed := strings.TrimRight(raw, "\r\n")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) <= maxLines {
		return trimmed
	}
	return strings.Join(lines[len(lines)-maxLines:], "\n")
}

func hasZeroTestsWarning(raw string) bool {
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "no tests to run") ||
		strings.Contains(lower, "ran 0 tests") ||
		strings.Contains(lower, "collected 0 items") ||
		strings.Contains(lower, "no tests found") {
		return true
	}
	if strings.Contains(lower, "[no test files]") {
		if !goPassedPkgRe.MatchString(raw) {
			return true
		}
	}
	if strings.Contains(lower, "running 0 tests") && !rustRunningTestsRe.MatchString(lower) {
		return true
	}
	return false
}

func toolRunTest(command string, cwd string) ToolResult {
	return executeTestCmd(command, nil, nil, false, cwd)
}

func toolRunTestExec(argv []string, extraEnv []string, forceFlag bool, cwd string) ToolResult {
	return executeTestCmd(strings.Join(argv, " "), argv, extraEnv, forceFlag, cwd)
}

func executeTestCmd(command string, argv []string, extraEnv []string, forceOverride bool, cwd string) ToolResult {
	if strings.TrimSpace(command) == "" {
		return errResult("🛑 [InBoost LongRun] `command` is required and cannot be empty; refusing to report a false PASS.")
	}
	if cwd == "" {
		cwd = "."
	}

	hasForceFlag := forceOverride
	execCommand := command
	var cleanArgv []string
	if len(argv) > 0 {
		for _, a := range argv {
			if a == "--force-full-suite" {
				hasForceFlag = true
				continue
			}
			cleanArgv = append(cleanArgv, a)
		}
		execCommand = strings.Join(cleanArgv, " ")
	} else {
		if forceFlagRe.MatchString(command) {
			hasForceFlag = true
		}
		execCommand = strings.TrimSpace(forceFlagRe.ReplaceAllString(command, " "))
	}
	if execCommand == "" || (len(argv) > 0 && len(cleanArgv) == 0) {
		return errResult("🛑 [InBoost LongRun] `command` is empty after stripping `--force-full-suite`.")
	}

	allowFullEnv, strippedForGuard := extractCommandEnvOverrides(execCommand, extraEnv)
	mode := getRunMode(execCommand, hasForceFlag || allowFullEnv)

	if !allowFullEnv && !hasForceFlag {
		if blocked, reason := isUnconstrainedSuite(strippedForGuard); blocked {
			return errResult(fmt.Sprintf("🛑 [InBoost Full-Suite Guard] %s\n(To override for final exit verification, pass INBOOST_ALLOW_FULL_REGRESSION=1 or append --force-full-suite)", reason))
		}
	}

	t0 := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var cmd *exec.Cmd
	if len(cleanArgv) > 0 {
		cmd = exec.CommandContext(ctx, cleanArgv[0], cleanArgv[1:]...)
	} else if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/c", execCommand)
	} else if bashPath, bashErr := exec.LookPath("bash"); bashErr == nil {
		cmd = exec.CommandContext(ctx, bashPath, "-o", "pipefail", "-c", execCommand)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", execCommand)
	}
	cmd.Dir = cwd
	env := append(os.Environ(), extraEnv...)
	hasCI := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "CI=") {
			hasCI = true
			break
		}
	}
	if !hasCI {
		env = append(env, "CI=true")
	}
	cmd.Env = env
	configureProcessGroup(cmd)
	cmd.Cancel = func() error {
		killProcessGroup(cmd)
		return nil
	}
	cmd.WaitDelay = 2 * time.Second

	ab := &activityBuffer{}
	ab.lastActivity.Store(time.Now().UnixNano())
	cmd.Stdout = ab
	cmd.Stderr = ab

	if err := cmd.Start(); err != nil {
		return errResult(fmt.Sprintf("✗ [InBoost LongRun] Failed to start command: %v", err))
	}

	stopWatchdog := make(chan struct{})
	var timeoutMu sync.Mutex
	killedByTimeout := false
	timeoutReason := ""
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatchdog:
				return
			case now := <-ticker.C:
				lastAct := time.Unix(0, ab.lastActivity.Load())
				reason := ""
				if now.Sub(lastAct) > mode.idleTimeout {
					reason = fmt.Sprintf("⏱️ [InBoost LongRun] IDLE TIMEOUT: Command produced zero output for %v in %s. Terminated to prevent deadlock/passive waiting.", mode.idleTimeout, mode.modeDesc)
				} else if now.Sub(t0) > mode.maxWallTime {
					reason = fmt.Sprintf("⏱️ [InBoost LongRun] MAX WALL TIMEOUT: Command exceeded maximum allowed execution time of %v in %s. Terminated.", mode.maxWallTime, mode.modeDesc)
				}
				if reason != "" {
					timeoutMu.Lock()
					killedByTimeout = true
					timeoutReason = reason
					timeoutMu.Unlock()
					cancel()
					return
				}
			}
		}
	}()

	waitErr := cmd.Wait()
	close(stopWatchdog)

	elapsed := time.Since(t0).Seconds()
	rawOut := string(ab.Bytes())

	timeoutMu.Lock()
	timedOut := killedByTimeout
	tReason := timeoutReason
	timeoutMu.Unlock()

	if timedOut {
		tail := tailLinesBounded(stripANSI(rawOut), 20)
		msg := fmt.Sprintf("%s\nCommand: %s\n\nSuggestion: Narrow your test filter, pass INBOOST_TEST_TIMEOUT=<sec> / --force-full-suite, or run fast syntax check first.", tReason, execCommand)
		if tail != "" {
			msg += "\n\n--- Last output before timeout ---\n" + tail
		}
		if ab.truncated {
			msg += "\n\nNote: Raw output exceeded 16MB buffer and was truncated."
		}
		return errResult(msg)
	}

	if waitErr == nil {
		cleanOut := stripANSI(rawOut)
		body := compressPassedTestOutput(execCommand, cleanOut, elapsed)
		warn := ""
		if hasZeroTestsWarning(cleanOut) {
			warn = "\n⚠ Warning: command exited 0 but appears to have run 0 tests."
		}
		if ab.truncated {
			warn += "\nNote: Raw output exceeded 16MB buffer and was truncated."
		}
		if strings.TrimSpace(body) != "" {
			return okResult(fmt.Sprintf("✓ [InBoost LongRun] Tests PASSED in %.2fs (exit code 0).\nMode: %s%s\n\n%s", elapsed, mode.modeDesc, warn, body))
		}
		return okResult(fmt.Sprintf("✓ [InBoost LongRun] Tests PASSED in %.2fs (exit code 0).\nMode: %s%s", elapsed, mode.modeDesc, warn))
	}

	exitCode := 1
	if exitErr, ok := waitErr.(*exec.ExitError); ok {
		exitCode = exitErr.ExitCode()
	}

	crushedText := ""
	if strings.TrimSpace(rawOut) == "" {
		crushedText = fmt.Sprintf("Command exited with code %d and produced no output.", exitCode)
	} else {
		crushed := toolCleanTestLog(rawOut)
		if len(crushed.Content) > 0 {
			crushedText = crushed.Content[0].Text
		}
	}

	msg := fmt.Sprintf("✗ [InBoost LongRun] Tests FAILED in %.2fs (exit code %d) [%s]:\n\n%s", elapsed, exitCode, mode.modeDesc, crushedText)
	if ab.truncated {
		msg += "\n\nNote: Raw output exceeded 16MB buffer and was truncated."
	}
	if strings.Contains(rawOut, "ModuleNotFoundError") || strings.Contains(rawOut, "No module named") || strings.Contains(rawOut, "pytest: command not found") {
		msg += "\n\nNote: Missing test dependency or runner detected; inspect available virtualenvs/tools with `l0_env_probe`."
	}
	return errResult(msg)
}
