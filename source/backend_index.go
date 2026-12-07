package main

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
)

var evidenceLine = regexp.MustCompile(`(?i)@(GetMapping|PostMapping|PatchMapping|DeleteMapping|PutMapping|RequestMapping|.*Listener|NotNull|NotBlank|Size|Pattern|JsonProperty)\b|\b(enum|throw|validate|router\.(get|post|put|delete|patch)|Map(Get|Post|Delete|Put|Patch))\b`)
var sensitiveLine = regexp.MustCompile(`(?i)password\s*[:=]|secret\s*[:=]|api.?key\s*[:=]|bearer\s+|private key`)

func sourceFile(name string) bool {
	for _, part := range strings.Split(name, "/") {
		switch strings.ToLower(part) {
		case ".git", "node_modules", "vendor", "target", "build", "bin", "obj", "dist":
			return false
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".java", ".kt", ".cs", ".ts", ".js", ".go", ".py":
		return true
	}
	return false
}

var errCodeIndexEmpty = errors.New("No supported code evidence found")
var errCodeIndexLimit = errors.New("Select a smaller project module")

func collectCodeIndex(filename string) (string, error) {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return "", err
	}
	defer z.Close()
	var out strings.Builder
	var size uint64
	if len(z.File) > 30000 {
		return "", fmt.Errorf("Too many archive entries: %w", errCodeIndexLimit)
	}
	for _, f := range z.File {
		if !sourceFile(f.Name) || f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > 2<<20 {
			continue
		}
		size += f.UncompressedSize64
		if size > 128<<20 {
			return "", errCodeIndexLimit
		}
		r, err := f.Open()
		if err != nil {
			return "", err
		}
		s := bufio.NewScanner(io.LimitReader(r, 2<<20))
		s.Buffer(make([]byte, 4096), 2<<20)
		for n := 1; s.Scan(); n++ {
			line := strings.TrimSpace(s.Text())
			if len(line) <= 420 && evidenceLine.MatchString(line) && !sensitiveLine.MatchString(line) {
				fmt.Fprintf(&out, "%s:%d %s\n", f.Name, n, line)
			}
		}
		err = s.Err()
		r.Close()
		if err != nil {
			return "", err
		}
		if out.Len() > 4<<20 {
			return "", errCodeIndexLimit
		}
	}
	if out.Len() == 0 {
		return "", errCodeIndexEmpty
	}
	return out.String(), nil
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
