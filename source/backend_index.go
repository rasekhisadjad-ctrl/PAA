package main

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
)

var evidenceLine = regexp.MustCompile(`(?i)^(?:export\s+(?:default\s+)?|async\s+)?(?:func|function|def|class|interface|record|struct|CREATE\s+(?:OR\s+REPLACE\s+)?(?:PROCEDURE|FUNCTION|VIEW|TABLE))\s+|@(GetMapping|PostMapping|PatchMapping|DeleteMapping|PutMapping|RequestMapping|.*Listener|NotNull|NotBlank|Size|Pattern|JsonProperty)\b|\b(enum|throw|validate|router\.(get|post|put|delete|patch)|Map(Get|Post|Delete|Put|Patch))\b`)
var sensitiveLine = regexp.MustCompile(`(?i)password\s*[:=]|secret\s*[:=]|api.?key\s*[:=]|bearer\s+|private key`)

func excludedCodeDirectory(name string) bool {
	switch strings.ToLower(name) {
	case ".git", "node_modules", "vendor", "target", "build", "bin", "obj", "dist", ".idea", ".gradle", ".next", "coverage", "__pycache__", "generated", "generated-sources":
		return true
	}
	return false
}

func sourceFile(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if excludedCodeDirectory(part) {
			return false
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".java", ".kt", ".kts", ".cs", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".go", ".py", ".rb", ".php", ".rs", ".scala", ".groovy", ".swift", ".c", ".h", ".cpp", ".hpp", ".sql", ".vue", ".svelte", ".fs", ".vb":
		return true
	}
	return false
}

var errCodeIndexEmpty = errors.New("No supported code evidence found")
var errCodeIndexLimit = errors.New("Select a smaller project module")

const (
	maxCodeTransfer = 512 << 20
	maxCodeFile     = 2 << 20
	maxCodeEntries  = 150000
	maxCodeIndex    = 16 << 20
)

type codeIndexBuilder struct {
	ctx   context.Context
	text  strings.Builder
	bytes uint64
}

func (b *codeIndexBuilder) add(name string, r io.Reader) error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	limited := &io.LimitedReader{R: r, N: maxCodeFile + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 4096), maxCodeFile+1)
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(scanner.Text())
		if len(line) <= 420 && evidenceLine.MatchString(line) && !sensitiveLine.MatchString(line) {
			if b.text.Len()+len(name)+len(line)+32 > maxCodeIndex {
				return errCodeIndexLimit
			}
			fmt.Fprintf(&b.text, "%s:%d %s\n", name, lineNo, line)
		}
	}
	b.bytes += uint64(maxCodeFile + 1 - limited.N)
	if limited.N == 0 || b.bytes > maxCodeTransfer {
		return errCodeIndexLimit
	}
	return scanner.Err()
}

func (b *codeIndexBuilder) result() (string, error) {
	if b.text.Len() == 0 {
		return "", errCodeIndexEmpty
	}
	return b.text.String(), nil
}

func collectCodeIndex(filename string) (string, error) {
	return collectCodeIndexContext(context.Background(), filename)
}

func collectCodeIndexContext(ctx context.Context, filename string) (string, error) {
	return indexSourceAsset(ctx, filename, "source.zip")
}

func (index *codeIndexBuilder) addZIP(filename string) error {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) > maxCodeEntries {
		return errCodeIndexLimit
	}
	for _, f := range z.File {
		if !sourceFile(f.Name) || !f.Mode().IsRegular() || !validCodePath(f.Name) || f.UncompressedSize64 > maxCodeFile {
			continue
		}
		if f.UncompressedSize64 > maxCodeTransfer-index.bytes {
			return errCodeIndexLimit
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		err = index.add(f.Name, r)
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func validCodePath(name string) bool {
	return len(name) <= 2048 && fs.ValidPath(name) && !strings.ContainsAny(name, "\\\r\n\x00")
}
func collectHostCodeFolder(ctx context.Context, directory string) (string, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	index := codeIndexBuilder{ctx: ctx}
	count := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		count++
		if count > maxCodeEntries {
			return errCodeIndexLimit
		}
		if entry.IsDir() {
			if excludedCodeDirectory(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !validCodePath(name) || !sourceFile(name) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxCodeFile {
			return nil
		}
		file, err := root.Open(name)
		if err != nil {
			return err
		}
		defer file.Close()
		return index.add(name, file)
	})
	if err != nil {
		return "", err
	}
	return index.result()
}

func scopedCodeIndex(index, scope string) string {
	terms := strings.FieldsFunc(strings.ToLower(scope), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
	var out strings.Builder
	for _, line := range strings.Split(index, "\n") {
		match := scope == ""
		for _, term := range terms {
			if len(term) >= 4 && strings.Contains(strings.ToLower(line), term) {
				match = true
				break
			}
		}
		if match && out.Len()+len(line) < 10000 {
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return out.String()
}

var codeMapping = regexp.MustCompile(`@(Get|Post|Put|Delete|Patch)Mapping\s*\(\s*(?:(?:path|value)\s*=\s*)?"([^"]*)"`)
var codePrefix = regexp.MustCompile(`@RequestMapping\s*\(\s*(?:(?:path|value)\s*=\s*)?"([^"]*)"`)
var routerMapping = regexp.MustCompile(`(?i)(?:router\.(get|post|put|delete|patch)|\.Map(Get|Post|Put|Delete|Patch))\s*\(\s*["']([^"']+)["']`)

func codeEndpoints(index string) []Endpoint {
	out := []Endpoint{}
	prefix := map[string]string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(index, "\n") {
		loc, body, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		file, _, _ := strings.Cut(loc, ":")
		if p := codePrefix.FindStringSubmatch(body); p != nil {
			prefix[file] = p[1]
			continue
		}
		var method, route string
		if m := codeMapping.FindStringSubmatch(body); m != nil {
			method = m[1]
			route = path.Join("/", prefix[file], m[2])
		} else if m := routerMapping.FindStringSubmatch(body); m != nil {
			method = m[1] + m[2]
			route = m[3]
		} else {
			continue
		}
		method = strings.ToUpper(method)
		key := serviceKey(method, route)
		if !seen[key] {
			seen[key] = true
			out = append(out, Endpoint{Method: method, Path: route, Description: loc})
		}
	}
	return out
}
