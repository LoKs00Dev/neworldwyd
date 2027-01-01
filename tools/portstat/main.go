// Command portstat estimates how much of the legacy C++ server (Source/Code)
// has already been ported to Go.
//
// How it measures: it splits every C++ file into top-level units (functions,
// structs, classes, enums) and collects every "File.cpp:N" / "File.h:N-M"
// citation written in the Go comments. A unit counts as ported when at least
// one citation points inside its line range. The percentage is weighted by
// lines of C++, so porting a 600-line function weighs more than a getter.
//
// It is an estimate, not a proof: code ported without a citation is missed,
// and a cited unit may be only partially ported. Cite the legacy source in
// your Go comments (e.g. "// Server.cpp:3640-3647") to keep it accurate.
//
// Usage:
//
//	go run ./tools/portstat                 # summary per module
//	go run ./tools/portstat -files          # also per file
//	go run ./tools/portstat -missing        # list units not ported yet
//
// Units that have nothing to port are listed, each with its reason, in the
// -exclude file and leave the total. The summary says how many lines left.
//
//	go run ./tools/portstat -all            # include tools and client patch
//	go run ./tools/portstat -json           # machine-readable output
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// serverModules are the legacy folders that the Go servers replace. Everything
// else under Source/Code (editors, tools, client patch) is shown only with -all.
var serverModules = map[string]bool{"TMSrv": true, "DBSrv": true, "BISrv": true, "(root)": true}

// goPkgModule maps a Go service folder to the legacy module it ports, so a bare
// "Server.cpp:120" cited from dbserver/ resolves to DBSrv/Server.cpp.
var goPkgModule = map[string]string{"tmserver": "TMSrv", "dbserver": "DBSrv", "binserver": "BISrv"}

type unit struct {
	Name   string `json:"name"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Ported bool   `json:"ported"`
}

type cppFile struct {
	Module string
	Path   string
	Units  []*unit
}

type citation struct {
	module string // legacy module of the citing Go service, "" if unknown
	dir    string // explicit legacy folder ("DBSrv/CFileDB.cpp:10"), if any
	base   string
	from   int
	to     int
}

func main() {
	src := flag.String("source", "Source/Code", "legacy C++ source tree")
	goRoot := flag.String("go", ".", "Go source tree to scan for citations")
	all := flag.Bool("all", false, "include non-server modules (tools, client patch)")
	perFile := flag.Bool("files", false, "print the percentage of every file")
	missing := flag.Bool("missing", false, "list units with no citation yet")
	asJSON := flag.Bool("json", false, "print JSON instead of a table")
	chunk := flag.Int("chunk", 100, "split units longer than this many lines into blocks (0 = off)")
	names := flag.Bool("names", true, "also count legacy C-style functions (name with '_') mentioned in Go")
	docs := flag.String("readme", "", "comma-separated markdown files whose port-status block is rewritten")
	excl := flag.String("exclude", "tools/portstat/excluded.txt", "units with nothing to port, one \"File.cpp Unit # reason\" per line (\"\" = count everything)")
	flag.Parse()

	files, err := loadCpp(*src, *all, *chunk)
	if err != nil {
		fmt.Fprintln(os.Stderr, "portstat:", err)
		os.Exit(1)
	}
	cites, idents, err := loadCitations(*goRoot, *src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "portstat:", err)
		os.Exit(1)
	}
	markPorted(files, cites)
	if *names {
		markNamed(files, idents)
	}

	var out stat
	if *excl != "" {
		b, err := os.ReadFile(*excl)
		if err != nil {
			fmt.Fprintln(os.Stderr, "portstat:", err)
			os.Exit(1)
		}
		list, err := parseExclusions(string(b))
		if err != nil {
			fmt.Fprintln(os.Stderr, "portstat:", err)
			os.Exit(1)
		}
		var stale []exclusion
		out, stale = exclude(files, list)
		for _, e := range stale {
			fmt.Fprintf(os.Stderr, "portstat: exclusion matches nothing missing: %s %s\n", e.file, e.unit)
		}
		if len(stale) > 0 && !*all {
			os.Exit(1)
		}
	}

	r := report(files)
	r.Excluded = out
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(r)
		return
	}
	if *docs != "" {
		for _, path := range strings.Split(*docs, ",") {
			if err := updateDoc(path, markdownTable(r)); err != nil {
				fmt.Fprintln(os.Stderr, "portstat:", err)
				os.Exit(1)
			}
			fmt.Println("atualizado:", path)
		}
		return
	}
	printTable(r, *perFile, *missing)
}

const (
	blockStart = "<!-- port-status:start -->"
	blockEnd   = "<!-- port-status:end -->"
)

// markdownTable renders the per-module progress for the README / STATUS page.
func markdownTable(r fullReport) string {
	var b strings.Builder
	b.WriteString("| Módulo legado | Progresso | % | Linhas portadas |\n|---|---|---:|---:|\n")
	row := func(s stat, bold bool) {
		name, pct := strings.Replace(s.Name, "(root)", "Raiz (Basedef, CPSock)", 1), fmt.Sprintf("%.1f%%", s.Percent)
		if bold {
			name, pct = "**"+name+"**", "**"+pct+"**"
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s | %d / %d |\n", name, bar(s.Percent), pct, s.LinesPorted, s.Lines)
	}
	for _, m := range r.Modules {
		row(m, false)
	}
	row(r.Total, true)
	if r.Excluded.Lines > 0 {
		fmt.Fprintf(&b, "\nFora da conta: %d linhas do legado sem nada a portar (janela do Windows, logs, ferramentas, código morto, substituído pelo desenho novo). Motivo de cada item em `tools/portstat/excluded.txt`.\n", r.Excluded.Lines)
	}
	return b.String()
}

// updateDoc replaces the text between the port-status markers of a markdown
// file, leaving the rest untouched. Missing markers are an error, so a typo
// never silently skips the update.
func updateDoc(path, table string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s := string(b)
	i, j := strings.Index(s, blockStart), strings.Index(s, blockEnd)
	if i < 0 || j < i {
		return fmt.Errorf("%s: markers %s / %s not found", path, blockStart, blockEnd)
	}
	s = s[:i+len(blockStart)] + "\n" + table + s[j:]
	return os.WriteFile(path, []byte(s), 0o644)
}

// loadCpp parses every .cpp/.h file under root into units.
func loadCpp(root string, all bool, chunk int) ([]*cppFile, error) {
	var out []*cppFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".cpp" && ext != ".h" {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		module := "(root)"
		if i := strings.IndexByte(rel, '/'); i >= 0 {
			module = rel[:i]
		}
		if !all && !serverModules[module] {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, &cppFile{Module: module, Path: rel, Units: split(parseUnits(string(b)), chunk)})
		return nil
	})
	return out, err
}

var (
	funcNameRe  = regexp.MustCompile(`([A-Za-z_~][\w:~]*)\s*\(`)
	typeNameRe  = regexp.MustCompile(`^(?:typedef\s+)?(struct|class|enum|union)\s+([A-Za-z_]\w*)`)
	containerRe = regexp.MustCompile(`^(namespace\b|extern\s+"C")`)
)

// parseUnits finds the top-level brace blocks of a C++ file: function bodies
// and struct/class/enum/union definitions. Comments, string/char literals and
// preprocessor lines are skipped so braces inside them do not count.
// shortcut: not a real C++ parser; macros that open/close braces are not seen,
// upgrade to a clang-based tool if a file's numbers look off.
func parseUnits(text string) []*unit {
	var (
		units       []*unit
		cur         *unit
		depth       int    // brace depth, not counting namespace / extern "C"
		containers  int    // open namespace / extern "C" blocks
		header      []byte // code since the last ';' or '}' at depth 0
		headerStart int    // line of the header's first token
		line        = 1
		atLineStart = true
	)
	resetHeader := func() { header, headerStart = header[:0], 0 }
	n := len(text)
	for i := 0; i < n; i++ {
		c := text[i]
		switch {
		case c == '\n':
			line++
			atLineStart = true
			if depth == 0 && len(header) > 0 {
				header = append(header, ' ')
			}
			continue
		case atLineStart && c == '#': // preprocessor line, honour '\' continuations
			for i < n && text[i] != '\n' {
				if text[i] == '\\' && i+1 < n && text[i+1] == '\n' {
					i++
					line++
				}
				i++
			}
			i--
			continue
		case c == '/' && i+1 < n && text[i+1] == '/':
			for i < n && text[i] != '\n' {
				i++
			}
			i--
			continue
		case c == '/' && i+1 < n && text[i+1] == '*':
			for i += 2; i+1 < n && (text[i] != '*' || text[i+1] != '/'); i++ {
				if text[i] == '\n' {
					line++
				}
			}
			i++
			continue
		case c == '"' || c == '\'':
			q := c
			for i++; i < n && text[i] != q && text[i] != '\n'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			if i < n && text[i] == '\n' {
				i-- // unterminated literal: let the newline be counted
			}
			if depth == 0 {
				header = append(header, q, q)
			}
			continue
		}
		if c != ' ' && c != '\t' && c != '\r' {
			atLineStart = false
		}

		switch c {
		case '{':
			if depth == 0 {
				h := strings.TrimSpace(string(header))
				if containerRe.MatchString(h) {
					containers++
					resetHeader()
					continue
				}
				if name := unitName(h); name != "" {
					start := headerStart
					if start == 0 {
						start = line
					}
					cur = &unit{Name: name, Start: start}
				}
			}
			depth++
		case '}':
			if depth == 0 {
				if containers > 0 {
					containers--
				}
				resetHeader()
				continue
			}
			depth--
			if depth == 0 {
				if cur != nil {
					cur.End = line
					units = append(units, cur)
					cur = nil
				}
				resetHeader()
			}
		case ';':
			if depth == 0 {
				resetHeader()
			}
		default:
			if depth != 0 {
				continue
			}
			if len(header) == 0 {
				if c == ' ' || c == '\t' || c == '\r' {
					continue
				}
				headerStart = line
			}
			header = append(header, c)
		}
	}
	return units
}

// split cuts units longer than size lines into size-line blocks named
// "Name#k". Legacy handlers are often one huge function (_MSG_UseItem is
// ~6600 lines); without this a single citation would mark all of it ported.
func split(units []*unit, size int) []*unit {
	if size <= 0 {
		return units
	}
	var out []*unit
	for _, u := range units {
		if u.End-u.Start+1 <= size {
			out = append(out, u)
			continue
		}
		for k, s := 1, u.Start; s <= u.End; k, s = k+1, s+size {
			out = append(out, &unit{Name: fmt.Sprintf("%s#%d", u.Name, k), Start: s, End: min(s+size-1, u.End)})
		}
	}
	return out
}

// unitName returns the name of the block a header opens, or "" when the block
// is not a unit we track (an array initializer, for example).
func unitName(h string) string {
	if m := typeNameRe.FindStringSubmatch(h); m != nil {
		return m[1] + " " + m[2]
	}
	if strings.Contains(h, "=") && !strings.Contains(h, "operator") {
		return "" // `int table[] = { ... }` style data initializer
	}
	if m := funcNameRe.FindStringSubmatch(h); m != nil {
		return m[1]
	}
	return ""
}

var citeRe = regexp.MustCompile(`\b((?:[A-Za-z_0-9]+/)?)([A-Za-z_0-9]+\.(?:cpp|h)):(\d+(?:-\d+)?(?:,\s*\d+(?:-\d+)?)*)`)

// loadCitations collects every legacy-source citation in the Go tree, plus the
// set of identifiers the Go files mention (used by markNamed). tools/ is
// skipped so this command's own docs and tests do not count.
func loadCitations(root, skip string) ([]citation, map[string]bool, error) {
	skipAbs, _ := filepath.Abs(skip)
	var out []citation
	idents := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if abs, _ := filepath.Abs(path); abs == skipAbs || d.Name() == ".git" || d.Name() == "Release" || d.Name() == "tools" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, id := range identRe.FindAllString(string(b), -1) {
			idents[id] = true
		}
		module := goPkgModule[strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]]
		for _, m := range citeRe.FindAllStringSubmatch(string(b), -1) {
			for _, r := range strings.Split(m[3], ",") {
				from, to := parseRange(strings.TrimSpace(r))
				out = append(out, citation{module: module, dir: strings.TrimSuffix(m[1], "/"), base: m[2], from: from, to: to})
			}
		}
		return nil
	})
	return out, idents, err
}

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// markNamed flags C-style legacy functions whose name the Go code mentions,
// e.g. Exec_MSG_Trade is ported by the handler that cites "_MSG_Trade".
// Only names containing '_' are used: Go identifiers never do, so a hit is a
// deliberate reference, while names like GetLevel would collide with Go code.
// For a function split into blocks only the first block is marked, so a bare
// mention cannot claim a whole 600-line function.
func markNamed(files []*cppFile, idents map[string]bool) {
	for _, f := range files {
		for _, u := range f.Units {
			name, block, split := strings.Cut(u.Name, "#")
			if u.Ported || (split && block != "1") || !strings.Contains(name, "_") {
				continue
			}
			if i := strings.LastIndex(name, "::"); i >= 0 {
				name = name[i+2:]
			}
			u.Ported = idents[name] || idents[strings.TrimPrefix(name, "Exec")]
		}
	}
}

func parseRange(s string) (int, int) {
	a, b, ok := strings.Cut(s, "-")
	from, _ := strconv.Atoi(a)
	if !ok {
		return from, from
	}
	to, _ := strconv.Atoi(b)
	if to < from {
		to = from
	}
	return from, to
}

// markPorted flags every unit that a citation overlaps.
func markPorted(files []*cppFile, cites []citation) {
	byBase := map[string][]*cppFile{}
	for _, f := range files {
		base := strings.ToLower(filepath.Base(f.Path))
		byBase[base] = append(byBase[base], f)
	}
	for _, c := range cites {
		for _, f := range resolve(byBase[strings.ToLower(c.base)], c) {
			for _, u := range f.Units {
				if c.from <= u.End && c.to >= u.Start {
					u.Ported = true
				}
			}
		}
	}
}

// resolve picks which legacy file a citation means when several share a name:
// an explicit folder wins, then the module of the citing Go service, else all.
func resolve(cands []*cppFile, c citation) []*cppFile {
	if len(cands) <= 1 {
		return cands
	}
	for _, want := range []string{c.dir, c.module} {
		if want == "" {
			continue
		}
		var hit []*cppFile
		for _, f := range cands {
			if strings.EqualFold(f.Module, want) {
				hit = append(hit, f)
			}
		}
		if len(hit) > 0 {
			return hit
		}
	}
	return cands
}

type stat struct {
	Name        string  `json:"name"`
	Units       int     `json:"units"`
	UnitsPorted int     `json:"units_ported"`
	Lines       int     `json:"lines"`
	LinesPorted int     `json:"lines_ported"`
	Percent     float64 `json:"percent"`
}

func (s *stat) add(u *unit) {
	n := u.End - u.Start + 1
	s.Units++
	s.Lines += n
	if u.Ported {
		s.UnitsPorted++
		s.LinesPorted += n
	}
}

func (s *stat) done() {
	if s.Lines > 0 {
		s.Percent = 100 * float64(s.LinesPorted) / float64(s.Lines)
	}
}

type fullReport struct {
	Total    stat     `json:"total"`
	Modules  []stat   `json:"modules"`
	Files    []stat   `json:"files"`
	Missing  []string `json:"missing"`
	Excluded stat     `json:"excluded"`
}

type exclusion struct{ file, unit, reason string }

// parseExclusions reads "File.cpp Unit # reason" lines; blank lines and lines
// starting with '#' are comments. Unit "*" means every unit of the file.
func parseExclusions(text string) ([]exclusion, error) {
	var out []exclusion
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// " # " and not "#": split units are named "Name#2".
		entry, reason, ok := strings.Cut(line, " # ")
		file, name, ok2 := strings.Cut(strings.TrimSpace(entry), " ")
		if !ok || !ok2 || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("exclusion line %d: want \"File.cpp Unit # reason\"", i+1)
		}
		out = append(out, exclusion{file, strings.TrimSpace(name), strings.TrimSpace(reason)})
	}
	return out, nil
}

// exclude drops the listed units from the files and returns what left, plus the
// entries that matched nothing. A ported unit is never dropped, so excluding
// can not inflate the ported lines and a rotten entry is reported.
func exclude(files []*cppFile, list []exclusion) (stat, []exclusion) {
	out := stat{Name: "EXCLUDED"}
	used := make([]bool, len(list))
	for _, f := range files {
		kept := f.Units[:0]
		for _, u := range f.Units {
			hit := false
			for i, e := range list {
				if !u.Ported && e.file == f.Path && (e.unit == "*" || e.unit == u.Name) {
					used[i], hit = true, true
				}
			}
			if hit {
				out.add(u)
				continue
			}
			kept = append(kept, u)
		}
		f.Units = kept
	}
	var stale []exclusion
	for i, e := range list {
		if !used[i] {
			stale = append(stale, e)
		}
	}
	return out, stale
}

func report(files []*cppFile) fullReport {
	r := fullReport{Total: stat{Name: "TOTAL"}}
	mods := map[string]*stat{}
	for _, f := range files {
		fst := stat{Name: f.Path}
		m := mods[f.Module]
		if m == nil {
			m = &stat{Name: f.Module}
			mods[f.Module] = m
		}
		for _, u := range f.Units {
			fst.add(u)
			m.add(u)
			r.Total.add(u)
			if !u.Ported {
				r.Missing = append(r.Missing, fmt.Sprintf("%s:%d-%d %s", f.Path, u.Start, u.End, u.Name))
			}
		}
		fst.done()
		if fst.Units > 0 {
			r.Files = append(r.Files, fst)
		}
	}
	for _, m := range mods {
		m.done()
		r.Modules = append(r.Modules, *m)
	}
	sort.Slice(r.Modules, func(i, j int) bool { return r.Modules[i].Lines > r.Modules[j].Lines })
	sort.Slice(r.Files, func(i, j int) bool { return r.Files[i].Name < r.Files[j].Name })
	r.Total.done()
	return r
}

func printTable(r fullReport, perFile, missing bool) {
	row := func(s stat) {
		fmt.Printf("%-40s %6.1f%%  %s  %4d/%-4d unidades  %6d/%-6d linhas\n",
			s.Name, s.Percent, bar(s.Percent), s.UnitsPorted, s.Units, s.LinesPorted, s.Lines)
	}
	sep := strings.Repeat("-", 108)
	fmt.Println("Port do C++ legado (Source/Code) para Go - estimativa por citacoes")
	fmt.Println(sep)
	for _, m := range r.Modules {
		row(m)
	}
	fmt.Println(sep)
	row(r.Total)
	if r.Excluded.Lines > 0 {
		fmt.Printf("Fora da conta (ver excluded.txt): %d unidades, %d linhas\n", r.Excluded.Units, r.Excluded.Lines)
	}
	if perFile {
		fmt.Println("\nPor arquivo:")
		for _, f := range r.Files {
			row(f)
		}
	}
	if missing {
		fmt.Println("\nAinda sem citacao em Go:")
		for _, m := range r.Missing {
			fmt.Println("  " + m)
		}
	}
}

func bar(p float64) string {
	const w = 20
	n := int(p/100*w + 0.5)
	return "[" + strings.Repeat("#", n) + strings.Repeat(".", w-n) + "]"
}
