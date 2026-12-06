package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var envAssignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

func expandEqualsFlags(args []string) []string {
	out := make([]string, 0, len(args))
	stopFlags := false
	for _, a := range args {
		if stopFlags {
			out = append(out, a)
			continue
		}
		if a == "--" {
			stopFlags = true
			out = append(out, a)
			continue
		}
		if strings.HasPrefix(a, "--") {
			if eq := strings.IndexByte(a, '='); eq > 2 {
				out = append(out, a[:eq], a[eq+1:])
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

func isStdinTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func prepareCLIRun(rawArgs []string) (extraEnv []string, cleanArgs []string, forceFlag bool) {
	for _, a := range rawArgs {
		if a == "--force-full-suite" {
			forceFlag = true
			continue
		}
		cleanArgs = append(cleanArgs, a)
	}
	if len(cleanArgs) > 0 && cleanArgs[0] == "--" {
		cleanArgs = cleanArgs[1:]
	}
	for len(cleanArgs) > 1 && envAssignRe.MatchString(cleanArgs[0]) {
		extraEnv = append(extraEnv, cleanArgs[0])
		cleanArgs = cleanArgs[1:]
	}
	if len(cleanArgs) > 0 && cleanArgs[0] == "--" {
		cleanArgs = cleanArgs[1:]
	}
	return extraEnv, cleanArgs, forceFlag
}

func printToolAndExit(res ToolResult) {
	if len(res.Content) > 0 {
		fmt.Println(res.Content[0].Text)
	}
	if res.IsError {
		os.Exit(1)
	}
	os.Exit(0)
}

func parsePositiveIntFlag(flag string, args []string, idx *int) int {
	if *idx+1 >= len(args) {
		fmt.Fprintf(os.Stderr, "Error: %s requires a positive integer value\n", flag)
		os.Exit(2)
	}
	n, err := strconv.Atoi(args[*idx+1])
	if err != nil || n <= 0 {
		fmt.Fprintf(os.Stderr, "Error: invalid value %q for %s (expected positive integer)\n", args[*idx+1], flag)
		os.Exit(2)
	}
	*idx++
	return n
}

func requireStringFlag(flag string, args []string, idx *int) string {
	if *idx+1 >= len(args) {
		fmt.Fprintf(os.Stderr, "Error: %s requires a value\n", flag)
		os.Exit(2)
	}
	*idx++
	return args[*idx]
}

func printUsage() {
	fmt.Printf("InBoost LongRun Community Edition (BSL 1.1) v%s\n", communityVersion)
	fmt.Println("Status:         ACTIVE")
	fmt.Printf("License:        %s\n", communityLicense)
	fmt.Println("Architecture:   Lightweight L0 Tools (9 Passive MCP Tools, Zero Hooks)")
	fmt.Println("Savings Engine: Active (Local CPU Offload, Test Crusher, AST/Structural Outline, Slice/Search, Env Probe)")
	fmt.Println("\nCLI Commands:")
	fmt.Println("  inboost-longrun env [dir]                                              Probe workspace manifests & test runners")
	fmt.Println("  inboost-longrun search <query> [dir] [--glob PAT] [--max N] [--case-sensitive]  Search workspace code (skips .git/venv/bin)")
	fmt.Println("  inboost-longrun outline <file> [--no-line-numbers] [--max N]           Extract Go/Python AST or structural outline")
	fmt.Println("  inboost-longrun read <file> [--start N --end M | --symbol S] [--max N] Read bounded slice with line numbers")
	fmt.Println("  inboost-longrun run <command...> [--force-full-suite]                 Run test command with crushed failures (or INBOOST_ALLOW_FULL_REGRESSION=1)")
	fmt.Println("  inboost-longrun clean [file_path]                                      Compress raw test log (file or stdin)")
	fmt.Println("  inboost-longrun check [--changed [dir] [--base REF] [--strict] | [--strict] <file...>]  Local syntax check (.py/.go/.rs/.json/.js)")
	fmt.Println("  inboost-longrun scope [dir] [--base REF] [--max-lines N]               Verify git diff budget & hygiene warnings")
	fmt.Println("  inboost-longrun report                                                 Note: session savings are tracked inside active MCP sessions")
	fmt.Println("  inboost-longrun                                                        Run MCP JSON-RPC server on stdin/stdout")
	fmt.Println("  inboost-longrun --read-only                                            Run MCP server without l0_run_test (no shell execution; or INBOOST_DISABLE_RUN_TEST=1)")
}

func runCLICheck(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: inboost-longrun check [--changed [dir] [--base REF] [--strict] | [--strict] <file_path...>]")
		return 1
	}

	args = expandEqualsFlags(args)
	changedMode := false
	strict := false
	baseRef := ""
	dir := "."
	var positionals []string
	stopFlags := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !stopFlags {
			if a == "--" {
				stopFlags = true
				continue
			}
			if a == "-h" || a == "--help" {
				fmt.Println("Usage: inboost-longrun check [--changed [dir] [--base REF] [--strict] | [--strict] <file_path...>]")
				return 0
			} else if a == "--changed" {
				changedMode = true
				continue
			} else if a == "--strict" {
				strict = true
				continue
			} else if a == "--base" {
				baseRef = strings.TrimSpace(requireStringFlag("--base", args, &i))
				continue
			} else if strings.HasPrefix(a, "-") {
				fmt.Fprintf(os.Stderr, "Unknown flag for check: %s\n", a)
				return 2
			}
		}
		positionals = append(positionals, a)
	}

	var files []string
	if changedMode {
		if len(positionals) > 1 {
			fmt.Fprintln(os.Stderr, "Error: cannot combine --changed with multiple file paths")
			return 2
		}
		if len(positionals) == 1 {
			dir = positionals[0]
		}
	} else {
		files = positionals
	}
	if !changedMode && len(files) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: inboost-longrun check [--changed [dir] [--base REF] [--strict] | [--strict] <file_path...>]")
		return 2
	}

	if changedMode {
		res := toolVerifySyntaxChanged(dir, baseRef)
		text := ""
		if len(res.Content) > 0 {
			text = res.Content[0].Text
			fmt.Println(text)
		}
		if res.IsError {
			return 1
		}
		if strict && strings.Contains(text, "⚠") {
			fmt.Fprintln(os.Stderr, "✗ [InBoost LongRun] --strict: syntax check skipped for one or more modified files.")
			return 1
		}
		return 0
	}

	failed := false
	for _, f := range files {
		res := toolVerifySyntax(f, "")
		text := ""
		if len(res.Content) > 0 {
			text = res.Content[0].Text
			fmt.Println(text)
		}
		if res.IsError || (strict && strings.HasPrefix(text, "⚠")) {
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

func main() {
	if len(os.Args) >= 2 && (os.Args[1] == "serve" || os.Args[1] == "mcp") {
		for _, flag := range os.Args[2:] {
			if flag == "--read-only" || flag == "--no-exec" {
				mcpReadOnly = true
			} else if flag == "-h" || flag == "--help" {
				fmt.Println("Usage: inboost-longrun [serve] [--read-only]")
				os.Exit(0)
			} else {
				fmt.Fprintf(os.Stderr, "Unknown flag for %s: %s\n", os.Args[1], flag)
				os.Exit(2)
			}
		}
	} else if len(os.Args) == 2 && (os.Args[1] == "--read-only" || os.Args[1] == "--no-exec") {
		mcpReadOnly = true
	} else if len(os.Args) > 1 {
		arg := os.Args[1]
		switch arg {
		case "env", "probe":
			dir := "."
			if len(os.Args) >= 3 {
				if os.Args[2] == "-h" || os.Args[2] == "--help" {
					fmt.Println("Usage: inboost-longrun env [dir]")
					os.Exit(0)
				}
				dir = os.Args[2]
			}
			printToolAndExit(toolEnvProbe(dir))

		case "search":
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "Usage: inboost-longrun search <query> [dir] [--glob PAT] [--max N] [--case-sensitive]")
				os.Exit(1)
			}
			query := ""
			dir := "."
			dirSet := false
			globPat := ""
			maxRes := 50
			caseSens := false
			searchArgs := expandEqualsFlags(os.Args[2:])
			for i := 0; i < len(searchArgs); i++ {
				a := searchArgs[i]
				if a == "-h" || a == "--help" {
					fmt.Println("Usage: inboost-longrun search <query> [dir] [--glob PAT] [--max N] [--case-sensitive]")
					os.Exit(0)
				} else if a == "--" {
					if i+1 < len(searchArgs) && query == "" {
						query = searchArgs[i+1]
						if i+2 < len(searchArgs) && !dirSet {
							dir = searchArgs[i+2]
							dirSet = true
						}
					}
					break
				} else if a == "--glob" {
					globPat = requireStringFlag("--glob", searchArgs, &i)
				} else if a == "--max" {
					maxRes = parsePositiveIntFlag("--max", searchArgs, &i)
				} else if a == "--case-sensitive" {
					caseSens = true
				} else if strings.HasPrefix(a, "-") {
					fmt.Fprintf(os.Stderr, "Unknown flag for search: %s\n", a)
					os.Exit(2)
				} else if query == "" {
					query = a
				} else if !dirSet {
					dir = a
					dirSet = true
				}
			}
			if query == "" {
				fmt.Fprintln(os.Stderr, "Usage: inboost-longrun search <query> [dir] [--glob PAT] [--max N] [--case-sensitive]")
				os.Exit(2)
			}
			printToolAndExit(toolSearchSymbols(query, dir, globPat, caseSens, maxRes))

		case "read":
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "Usage: inboost-longrun read <file> [--start N] [--end M] [--symbol S] [--max N]")
				os.Exit(1)
			}
			filePath := ""
			startLine, endLine, maxLines := 0, 0, 150
			maxSet := false
			sym := ""
			readArgs := expandEqualsFlags(os.Args[2:])
			for i := 0; i < len(readArgs); i++ {
				a := readArgs[i]
				switch a {
				case "-h", "--help":
					fmt.Println("Usage: inboost-longrun read <file> [--start N] [--end M] [--symbol S] [--max N]")
					os.Exit(0)
				case "--start":
					startLine = parsePositiveIntFlag("--start", readArgs, &i)
				case "--end":
					endLine = parsePositiveIntFlag("--end", readArgs, &i)
				case "--symbol":
					sym = requireStringFlag("--symbol", readArgs, &i)
				case "--max":
					maxLines = parsePositiveIntFlag("--max", readArgs, &i)
					maxSet = true
				default:
					if strings.HasPrefix(a, "-") {
						fmt.Fprintf(os.Stderr, "Unknown flag for read: %s\n", a)
						os.Exit(2)
					}
					if filePath == "" {
						filePath = a
					}
				}
			}
			if filePath == "" {
				fmt.Fprintln(os.Stderr, "Usage: inboost-longrun read <file> [--start N] [--end M] [--symbol S] [--max N]")
				os.Exit(2)
			}
			if endLine > 0 && !maxSet {
				maxLines = 300
			}
			printToolAndExit(toolReadSlice(filePath, startLine, endLine, sym, maxLines))

		case "outline":
			withLineNumbers := true
			maxSigs := 0
			filePath := ""
			outlineArgs := expandEqualsFlags(os.Args[2:])
			for i := 0; i < len(outlineArgs); i++ {
				a := outlineArgs[i]
				if a == "-h" || a == "--help" {
					fmt.Println("Usage: inboost-longrun outline <file> [--no-line-numbers] [--max N]")
					os.Exit(0)
				} else if a == "--no-line-numbers" {
					withLineNumbers = false
				} else if a == "--max" {
					maxSigs = parsePositiveIntFlag("--max", outlineArgs, &i)
				} else if strings.HasPrefix(a, "-") {
					fmt.Fprintf(os.Stderr, "Unknown flag for outline: %s\n", a)
					os.Exit(2)
				} else if filePath == "" {
					filePath = a
				}
			}
			printToolAndExit(toolViewOutline(filePath, "auto", withLineNumbers, maxSigs))

		case "run":
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "Usage: inboost-longrun run <command...> [--force-full-suite]")
				os.Exit(1)
			}
			if os.Args[2] == "-h" || os.Args[2] == "--help" {
				fmt.Println("Usage: inboost-longrun run <command...> [--force-full-suite]")
				os.Exit(0)
			}
			extraEnv, cleanArgs, forceFlag := prepareCLIRun(os.Args[2:])
			if len(cleanArgs) == 0 {
				fmt.Fprintln(os.Stderr, "🛑 [InBoost LongRun] `command` is empty after stripping `--force-full-suite`.")
				os.Exit(1)
			}
			if len(cleanArgs) == 1 && (len(extraEnv) == 0 || strings.ContainsAny(cleanArgs[0], " \t;&|<>")) {
				printToolAndExit(executeTestCmd(cleanArgs[0], nil, extraEnv, forceFlag, "."))
			}
			printToolAndExit(toolRunTestExec(cleanArgs, extraEnv, forceFlag, "."))

		case "clean":
			var rawBytes []byte
			var err error
			if len(os.Args) >= 3 && (os.Args[2] == "-h" || os.Args[2] == "--help") {
				fmt.Println("Usage: inboost-longrun clean [file_path|-]")
				os.Exit(0)
			}
			if len(os.Args) < 3 && isStdinTTY() {
				fmt.Fprintln(os.Stderr, "Usage: inboost-longrun clean <file_path|->")
				os.Exit(2)
			}
			if len(os.Args) >= 3 && os.Args[2] != "-" {
				rawBytes, err = readRegularFileBounded(os.Args[2], 16*1024*1024)
			} else {
				rawBytes, err = io.ReadAll(io.LimitReader(os.Stdin, 16*1024*1024))
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error reading test log: %v\n", err)
				os.Exit(1)
			}
			if bytes.IndexByte(rawBytes, 0) >= 0 {
				fmt.Fprintln(os.Stderr, "Error: refusing to process binary input (NUL bytes detected).")
				os.Exit(1)
			}
			printToolAndExit(toolCleanTestLog(string(rawBytes)))

		case "check", "verify":
			os.Exit(runCLICheck(os.Args[2:]))

		case "scope":
			dir := "."
			baseRef := ""
			maxLines := 180
			scopeArgs := expandEqualsFlags(os.Args[2:])
			for i := 0; i < len(scopeArgs); i++ {
				a := scopeArgs[i]
				if a == "-h" || a == "--help" {
					fmt.Println("Usage: inboost-longrun scope [dir] [--base REF] [--max-lines N]")
					os.Exit(0)
				} else if a == "--max-lines" {
					maxLines = parsePositiveIntFlag("--max-lines", scopeArgs, &i)
				} else if a == "--base" {
					baseRef = requireStringFlag("--base", scopeArgs, &i)
				} else if strings.HasPrefix(a, "-") {
					fmt.Fprintf(os.Stderr, "Unknown flag for scope: %s\n", a)
					os.Exit(2)
				} else {
					dir = a
				}
			}
			printToolAndExit(toolVerifyEditScope("", dir, baseRef, maxLines))

		case "report", "savings":
			fmt.Println("Session savings are tracked in-memory during active MCP server sessions.")
			fmt.Println("Invoke the `l0_savings_report` MCP tool inside your IDE/agent session to view cumulative savings.")
			os.Exit(0)

		case "version", "--version", "-v", "status", "--status", "--license", "help", "--help", "-h":
			printUsage()
			os.Exit(0)

		default:
			fmt.Fprintf(os.Stderr, "Unknown subcommand: %s\n\n", arg)
			printUsage()
			os.Exit(2)
		}
	}

	if isStdinTTY() {
		fmt.Fprintln(os.Stderr, "inboost-longrun: MCP stdio server listening on stdin (Ctrl+C to exit; run 'inboost-longrun --help' for CLI)")
	}
	const maxMCPLineBytes = 32 * 1024 * 1024
	reader := bufio.NewReaderSize(os.Stdin, 64*1024)
	for {
		var buf []byte
		var readErr error
		oversized := false
		for {
			frag, fragErr := reader.ReadSlice('\n')
			if !oversized {
				buf = append(buf, frag...)
				if len(buf) > maxMCPLineBytes {
					oversized = true
					buf = nil
				}
			}
			if fragErr != bufio.ErrBufferFull {
				readErr = fragErr
				break
			}
		}
		if oversized {
			errResp := &JsonRpcResponse{
				JsonRpc: "2.0",
				Id:      nil,
				Error:   map[string]interface{}{"code": -32600, "message": fmt.Sprintf("Invalid Request: line exceeds %d bytes", maxMCPLineBytes)},
			}
			outBytes, _ := json.Marshal(errResp)
			fmt.Println(string(outBytes))
			if readErr == io.EOF {
				break
			}
			continue
		}
		if readErr != nil && readErr != io.EOF {
			break
		}

		trimmed := strings.TrimSpace(string(buf))
		if trimmed == "" {
			if readErr == io.EOF {
				break
			}
			continue
		}

		var rawObj map[string]json.RawMessage
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.UseNumber()
		var req JsonRpcRequest
		err := dec.Decode(&req)
		if err == nil {
			var extra interface{}
			if tokErr := dec.Decode(&extra); tokErr != io.EOF {
				err = fmt.Errorf("unexpected trailing JSON data")
			}
		}
		if err != nil {
			errResp := &JsonRpcResponse{
				JsonRpc: "2.0",
				Id:      nil,
				Error:   map[string]interface{}{"code": -32700, "message": fmt.Sprintf("Parse error: %v", err)},
			}
			outBytes, _ := json.Marshal(errResp)
			fmt.Println(string(outBytes))
			if readErr == io.EOF {
				break
			}
			continue
		}
		if err := json.Unmarshal([]byte(trimmed), &rawObj); err != nil || req.Method == "" {
			errResp := &JsonRpcResponse{
				JsonRpc: "2.0",
				Id:      req.Id,
				Error:   map[string]interface{}{"code": -32600, "message": "Invalid Request"},
			}
			outBytes, _ := json.Marshal(errResp)
			fmt.Println(string(outBytes))
			if readErr == io.EOF {
				break
			}
			continue
		}
		_, hasID := rawObj["id"]

		if resp := handleRequestWithID(&req, hasID); resp != nil && hasID {
			outBytes, _ := json.Marshal(resp)
			fmt.Println(string(outBytes))
		}
		if readErr == io.EOF {
			break
		}
	}
}
