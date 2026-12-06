package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type outlineDecl struct {
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Text    string `json:"text"`
}

func collapseSingleLine(s string) string {
	joined := strings.Join(strings.Fields(s), " ")
	joined = strings.ReplaceAll(joined, "( ", "(")
	joined = strings.ReplaceAll(joined, ", )", ")")
	joined = strings.ReplaceAll(joined, " )", ")")
	return joined
}

func extractGoASTOutline(filePath string, src []byte) ([]outlineDecl, bool) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}

	var decls []outlineDecl
	if file.Name != nil {
		pkgLine := fset.Position(file.Package).Line
		decls = append(decls, outlineDecl{
			Line:    pkgLine,
			EndLine: pkgLine,
			Text:    "package " + file.Name.Name,
		})
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			sig := *d
			sig.Body = nil
			sig.Doc = nil
			var buf bytes.Buffer
			if err := printer.Fprint(&buf, fset, &sig); err != nil {
				continue
			}
			start := fset.Position(d.Pos()).Line
			end := fset.Position(d.End()).Line
			decls = append(decls, outlineDecl{
				Line:    start,
				EndLine: end,
				Text:    collapseSingleLine(buf.String()),
			})

		case *ast.GenDecl:
			if d.Tok != token.TYPE && d.Tok != token.CONST && d.Tok != token.VAR {
				continue
			}
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					start := fset.Position(sp.Pos()).Line
					end := fset.Position(sp.End()).Line
					var text string
					typeParams := ""
					if sp.TypeParams != nil && len(sp.TypeParams.List) > 0 {
						var tpBuf bytes.Buffer
						if err := printer.Fprint(&tpBuf, fset, sp.TypeParams); err == nil {
							typeParams = collapseSingleLine(tpBuf.String())
						}
					}
					switch sp.Type.(type) {
					case *ast.StructType:
						text = "type " + sp.Name.Name + typeParams + " struct"
					case *ast.InterfaceType:
						text = "type " + sp.Name.Name + typeParams + " interface"
					default:
						var buf bytes.Buffer
						if err := printer.Fprint(&buf, fset, sp); err == nil {
							text = "type " + collapseSingleLine(buf.String())
						} else {
							text = "type " + sp.Name.Name
						}
					}
					decls = append(decls, outlineDecl{Line: start, EndLine: end, Text: text})

				case *ast.ValueSpec:
					if len(sp.Names) == 0 {
						continue
					}
					names := make([]string, 0, len(sp.Names))
					for _, id := range sp.Names {
						names = append(names, id.Name)
					}
					start := fset.Position(sp.Pos()).Line
					end := fset.Position(sp.End()).Line
					decls = append(decls, outlineDecl{
						Line:    start,
						EndLine: end,
						Text:    d.Tok.String() + " " + strings.Join(names, ", "),
					})
				}
			}
		}
	}
	return decls, true
}

const pythonASTOutlineScript = `import ast, json, sys
src = sys.stdin.buffer.read()
max_out = int(sys.argv[1]) if len(sys.argv) > 1 else 500
tree = ast.parse(src)
has_unparse = hasattr(ast, "unparse")
out = []

def cap_str(s, limit=200):
    return s[:limit-3] + "..." if len(s) > limit else s

def end_ln(node):
    return getattr(node, "end_lineno", None) or node.lineno

def u(node):
    if node is None:
        return ""
    if has_unparse:
        return cap_str(" ".join(ast.unparse(node).split()))
    if isinstance(node, ast.Name):
        return node.id
    if isinstance(node, ast.Attribute):
        return cap_str(f"{u(node.value)}.{node.attr}")
    if isinstance(node, ast.Call):
        return cap_str(f"{u(node.func)}(...)")
    return ""

def fmt_args(args):
    if has_unparse:
        return cap_str(" ".join(ast.unparse(args).split()))
    parts = [a.arg for a in getattr(args, "posonlyargs", [])]
    parts += [a.arg for a in args.args]
    if args.vararg:
        parts.append("*" + args.vararg.arg)
    parts += [a.arg for a in args.kwonlyargs]
    if args.kwarg:
        parts.append("**" + args.kwarg.arg)
    return cap_str(", ".join(parts))

def emit_decorators(node, indent):
    for dec in getattr(node, "decorator_list", []):
        if len(out) > max_out:
            return
        txt = u(dec)
        if txt:
            out.append({"line": dec.lineno, "end_line": end_ln(dec), "text": f"{indent}@{cap_str(txt, 100)}"})

def visit(body, depth):
    indent = "    " * depth
    for node in body:
        if len(out) > max_out:
            return
        if isinstance(node, ast.ClassDef):
            emit_decorators(node, indent)
            bases = [u(b) for b in node.bases if u(b)]
            base_str = f"({', '.join(bases)})" if bases else ""
            out.append({
                "line": node.lineno,
                "end_line": end_ln(node),
                "text": f"{indent}class {node.name}{base_str}:",
            })
            visit(node.body, depth + 1)
        elif isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            emit_decorators(node, indent)
            kw = "async def" if isinstance(node, ast.AsyncFunctionDef) else "def"
            ret = u(node.returns)
            ret_str = f" -> {ret}" if ret else ""
            out.append({
                "line": node.lineno,
                "end_line": end_ln(node),
                "text": f"{indent}{kw} {node.name}({fmt_args(node.args)}){ret_str}:",
            })
        elif depth == 0 and isinstance(node, (ast.If, ast.Try, ast.With, ast.AsyncWith)):
            visit(getattr(node, "body", []), depth)
            visit(getattr(node, "orelse", []), depth)
            for h in getattr(node, "handlers", []):
                visit(getattr(h, "body", []), depth)
            visit(getattr(node, "finalbody", []), depth)

visit(tree.body, 0)
print(json.dumps(out))
`

func extractPythonASTOutline(src []byte) ([]outlineDecl, bool) {
	pyCmd := "python3"
	if _, err := exec.LookPath(pyCmd); err != nil {
		pyCmd = "python"
	}
	if _, err := exec.LookPath(pyCmd); err != nil {
		return nil, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	outBytes, _, _, err := runCmdBounded(ctx, os.TempDir(), src, 2*1024*1024, false, pyCmd, "-I", "-S", "-c", pythonASTOutlineScript, "5000")
	if err != nil {
		return nil, false
	}

	var decls []outlineDecl
	if err := json.Unmarshal(bytes.TrimSpace(outBytes), &decls); err != nil {
		return nil, false
	}
	return decls, true
}

var braceScopePrefixes = []string{
	"package ", "func ", "type ",
	"fn ", "pub fn ", "pub(crate) fn ", "pub(super) fn ", "async fn ", "pub async fn ",
	"struct ", "pub struct ", "enum ", "pub enum ",
	"trait ", "pub trait ", "impl ", "mod ", "pub mod ",
	"pub type ", "pub const ", "#[",
	"class ", "abstract class ", "interface ",
	"function ", "async function ", "export ",
	"public ", "private ", "protected ", "static ", "readonly ", "constructor(",
	"describe(", "it(", "test(",
}

var topLevelOnlyPrefixes = []string{
	"const ", "let ", "var ",
}

var pythonFallbackPrefixes = []string{
	"def ", "async def ", "class ", "@",
}

func isRustCharLiteralStart(line string, i int) bool {
	if i+2 < len(line) && line[i+1] != '\\' && line[i+2] == '\'' {
		return true
	}
	if i+1 < len(line) && line[i+1] == '\\' {
		for j := i + 2; j < len(line) && j <= i+10; j++ {
			if line[j] == '\'' {
				return true
			}
		}
	}
	return false
}

func updateBraceDepth(line string, depth int, inBlockComment bool, inBacktick bool, isRust bool, isGo bool) (int, bool, bool) {
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(line); i++ {
		c := line[i]
		if inBlockComment {
			if c == '*' && i+1 < len(line) && line[i+1] == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble || (inBacktick && !isGo)) && c == '\\' {
			escaped = true
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			}
			continue
		}
		if inBacktick {
			if c == '`' {
				inBacktick = false
			}
			continue
		}
		if c == '/' && i+1 < len(line) {
			if line[i+1] == '/' {
				break
			}
			if line[i+1] == '*' {
				inBlockComment = true
				i++
				continue
			}
		}
		switch c {
		case '\'':
			if !isRust || isRustCharLiteralStart(line, i) {
				inSingle = true
			}
		case '"':
			inDouble = true
		case '`':
			if !isRust {
				inBacktick = true
			}
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		}
	}
	return depth, inBlockComment, inBacktick
}

func parenBalanceDelta(s string, isRust bool) int {
	delta := 0
	inSingle, inDouble, inBacktick, escaped := false, false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble || inBacktick) && c == '\\' {
			escaped = true
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			}
			continue
		}
		if inBacktick {
			if c == '`' {
				inBacktick = false
			}
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			break
		}
		switch c {
		case '\'':
			if !isRust || isRustCharLiteralStart(s, i) {
				inSingle = true
			}
		case '"':
			inDouble = true
		case '`':
			if !isRust {
				inBacktick = true
			}
		case '(':
			delta++
		case ')':
			delta--
		}
	}
	return delta
}

func extractStructuralOutline(lines []string, ext string) []outlineDecl {
	var decls []outlineDecl
	if ext == ".py" {
		for idx, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			for _, p := range pythonFallbackPrefixes {
				if strings.HasPrefix(trimmed, p) {
					decls = append(decls, outlineDecl{
						Line:    idx + 1,
						EndLine: idx + 1,
						Text:    strings.TrimRight(line, "\r"),
					})
					break
				}
			}
		}
		return decls
	}

	isRust := ext == ".rs"
	isGo := ext == ".go"
	depth := 0
	inBlockComment := false
	inBacktick := false
	for idx := 0; idx < len(lines); idx++ {
		line := lines[idx]
		trimmed := strings.TrimSpace(line)
		matched := false
		if trimmed != "" && !inBlockComment && !inBacktick {
			if depth == 0 {
				for _, p := range topLevelOnlyPrefixes {
					if strings.HasPrefix(trimmed, p) {
						matched = true
						break
					}
				}
			}
			if !matched && depth <= 1 {
				for _, p := range braceScopePrefixes {
					if strings.HasPrefix(trimmed, p) {
						matched = true
						break
					}
				}
			}
		}

		endIdx := idx
		if matched {
			header := strings.TrimRight(line, "\r")
			bal := parenBalanceDelta(trimmed, isRust)
			for bal > 0 && endIdx+1 < len(lines) && endIdx-idx < 6 {
				endIdx++
				nextTrim := strings.TrimSpace(strings.TrimRight(lines[endIdx], "\r"))
				if nextTrim != "" {
					header += " " + nextTrim
					bal += parenBalanceDelta(nextTrim, isRust)
				}
			}
			if idx != endIdx {
				// Collapse continuation whitespace while keeping leading indent on first line.
				leadLen := len(line) - len(strings.TrimLeft(line, " \t"))
				header = line[:leadLen] + collapseSingleLine(header[leadLen:])
			}
			decls = append(decls, outlineDecl{
				Line:    idx + 1,
				EndLine: idx + 1,
				Text:    header,
			})
		}

		for j := idx; j <= endIdx; j++ {
			depth, inBlockComment, inBacktick = updateBraceDepth(lines[j], depth, inBlockComment, inBacktick, isRust, isGo)
		}
		idx = endIdx
	}
	return decls
}

func resolveOutlineExt(filePath string, language string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ext != "" {
		return ext
	}
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "go", "golang":
		return ".go"
	case "py", "python":
		return ".py"
	case "rs", "rust":
		return ".rs"
	case "ts", "typescript":
		return ".ts"
	case "js", "javascript":
		return ".js"
	default:
		return ""
	}
}

// extractAstOutline builds a compact outline using Go/Python ASTs or brace-aware structural scanning.
func extractAstOutline(filePath string, language string, withLineNumbers bool, maxSignatures int) (string, string, int, int, int64, int64, error) {
	data, err := readRegularFileBounded(filePath, 8*1024*1024)
	if err != nil {
		return "", "", 0, 0, 0, 0, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "", 0, 0, 0, 0, fmt.Errorf("binary file skipped")
	}

	content := string(data)
	normalized := strings.TrimSuffix(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var lines []string
	totalLines := 0
	if len(data) > 0 {
		lines = strings.Split(normalized, "\n")
		totalLines = len(lines)
	}
	origTokens := int64(len(content) / 4)
	if origTokens <= 0 {
		origTokens = 1
	}

	ext := resolveOutlineExt(filePath, language)
	mode := "Structural"
	var decls []outlineDecl
	var ok bool

	switch ext {
	case ".go":
		decls, ok = extractGoASTOutline(filePath, data)
		if ok {
			mode = "Go AST"
		}
	case ".py":
		decls, ok = extractPythonASTOutline(data)
		if ok {
			mode = "Python AST"
		}
	}
	if !ok {
		decls = extractStructuralOutline(lines, ext)
	}

	var outlineLines []string
	omitted := 0
	for _, d := range decls {
		if maxSignatures > 0 && len(outlineLines) >= maxSignatures {
			omitted++
			continue
		}
		entry := d.Text
		if d.EndLine > d.Line {
			entry += fmt.Sprintf("  [L%d-L%d]", d.Line, d.EndLine)
		}
		if withLineNumbers {
			outlineLines = append(outlineLines, fmt.Sprintf("%5d: %s", d.Line, entry))
		} else {
			outlineLines = append(outlineLines, entry)
		}
	}

	emittedCount := len(outlineLines)
	if omitted > 0 {
		outlineLines = append(outlineLines, fmt.Sprintf("... (%d additional declarations omitted; inspect target range)", omitted))
	}

	outlineText := strings.Join(outlineLines, "\n")
	outTokens := int64(len(outlineText) / 4)
	if outTokens <= 0 {
		outTokens = 1
	}
	return outlineText, mode, totalLines, emittedCount, origTokens, outTokens, nil
}
