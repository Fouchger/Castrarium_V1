// Command fixtures extracts Sonarr's and Radarr's parser test cases into JSON for internal/core/release.
//
// It reads upstream checkouts at the pinned commits and mapping.txt, which names every test method. It fails on a
// method it has no mapping for, on an assertion it does not understand and on a test argument nothing uses, so no
// case can pass later by having no expectation. See docs/design/decision-engine.md, section 4.
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed mapping.txt
var mappingText string

var upstreams = []struct{ name, commit string }{
	{"Sonarr", "f8e9c8e6c363f4d8a225332f772afcff858f1109"},
	{"Radarr", "165227518482f001ed3a18c86175e2a12072b9cb"},
}

const testDir = "src/NzbDrone.Core.Test/ParserTests"

type mapping struct {
	op      string
	reason  string // why it is excluded, when op is "exclude"
	ignored map[string]bool
	noError bool
	used    bool
}

func loadMapping(text string) (map[string]*mapping, error) {
	out := map[string]*mapping{}
	for n, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) < 3 {
			return nil, fmt.Errorf("mapping.txt line %d: want source, Fixture.method, operation", n+1)
		}
		key := f[0] + " " + f[1]
		if out[key] != nil {
			return nil, fmt.Errorf("mapping.txt line %d: %s is mapped twice", n+1, key)
		}
		m := &mapping{op: f[2], ignored: map[string]bool{}}
		if m.op == "exclude" {
			m.reason = strings.Join(f[3:], " ")
			if m.reason == "" {
				return nil, fmt.Errorf("mapping.txt line %d: exclude needs a reason", n+1)
			}
		} else {
			for _, opt := range f[3:] {
				if opt == "noError" {
					m.noError = true
				} else if names, ok := strings.CutPrefix(opt, "ignore="); ok {
					for _, name := range strings.Split(names, ",") {
						m.ignored[name] = true
					}
				} else {
					return nil, fmt.Errorf("mapping.txt line %d: unknown option %q", n+1, opt)
				}
			}
		}
		out[key] = m
	}
	return out, nil
}

type methodOut struct {
	Name  string `json:"name"`
	Op    string `json:"op"`
	Cases []Case `json:"cases"`
}

type fixtureOut struct {
	Source  string      `json:"source"`
	Commit  string      `json:"commit"`
	File    string      `json:"file"`
	Methods []methodOut `json:"methods"`
}

type excluded struct {
	Method    string `json:"method"`
	Reason    string `json:"reason"`
	TestCases int    `json:"testCases"`
}

type summary struct {
	Source            string     `json:"source"`
	File              string     `json:"file"`
	TestCaseLines     int        `json:"testCaseLines"`
	ExtractedCases    int        `json:"extractedCases"`
	ExcludedTestCases int        `json:"excludedTestCases"`
	Excluded          []excluded `json:"excluded,omitempty"`
}

func main() {
	log.SetFlags(0)
	sonarr := flag.String("sonarr", "", "Sonarr checkout at the pinned commit")
	radarr := flag.String("radarr", "", "Radarr checkout at the pinned commit")
	regex := flag.String("regex", "", "also write the parser expressions as Go into this folder")
	out := flag.String("out", "internal/core/release/testdata", "output folder")
	flag.Parse()
	if *regex != "" {
		if err := writeRegexes(map[string]string{"Sonarr": *sonarr, "Radarr": *radarr}, *regex); err != nil {
			log.Fatal(err)
		}
	}
	if err := run(map[string]string{"Sonarr": *sonarr, "Radarr": *radarr}, *out); err != nil {
		log.Fatal(err)
	}
}

func run(dirs map[string]string, out string) error {
	maps, err := loadMapping(mappingText)
	if err != nil {
		return err
	}
	var manifest []summary
	var problems []string
	written := map[string][]byte{}
	for _, up := range upstreams {
		dir := dirs[up.name]
		if dir == "" {
			return fmt.Errorf("the -%s folder is required", strings.ToLower(up.name))
		}
		head, err := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(head)) != up.commit {
			return fmt.Errorf("%s must be checked out at %s (detached)", up.name, up.commit)
		}
		qualities, err := qualityNames(dir)
		if err != nil {
			return err
		}
		files, err := fixtureFiles(filepath.Join(dir, filepath.FromSlash(testDir)))
		if err != nil {
			return err
		}
		for _, rel := range files {
			src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(testDir), filepath.FromSlash(rel)))
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(filepath.Base(rel), ".cs")
			fo := fixtureOut{Source: up.name, Commit: up.commit, File: testDir + "/" + rel}
			sum := summary{Source: up.name, File: rel}
			if m := maps[up.name+" "+name+".*"]; m != nil && m.op == "exclude" {
				// The whole file is out of scope; it is not read further, only counted.
				m.used = true
				sum.TestCaseLines = len(testCaseLine.FindAll(src, -1))
				sum.ExcludedTestCases = sum.TestCaseLines
				sum.Excluded = []excluded{{"*", m.reason, sum.TestCaseLines}}
				manifest = append(manifest, sum)
				continue
			}
			fx, err := parseFixture(string(src))
			if err != nil {
				return fmt.Errorf("%s %s: %w", up.name, rel, err)
			}
			total, err := countTestCases(string(src))
			if err != nil {
				return err
			}
			sum.TestCaseLines = total
			seen := 0
			for _, meth := range fx.methods {
				if !meth.test {
					continue // a helper or set-up method
				}
				seen += len(meth.cases)
				key := up.name + " " + name + "." + meth.name
				m := maps[key]
				if m == nil {
					problems = append(problems, key+": no mapping")
					continue
				}
				m.used = true
				if m.op == "exclude" {
					sum.ExcludedTestCases += len(meth.cases)
					sum.Excluded = append(sum.Excluded, excluded{meth.name, m.reason, len(meth.cases)})
					continue
				}
				cases, err := extract(fx, meth, m, qualities)
				if err != nil {
					problems = append(problems, key+": "+err.Error())
					continue
				}
				sum.ExtractedCases += len(cases)
				fo.Methods = append(fo.Methods, methodOut{meth.name, m.op, cases})
			}
			if seen != total {
				problems = append(problems, fmt.Sprintf("%s %s: %d [TestCase] lines but %d attached to methods", up.name, rel, total, seen))
			}
			manifest = append(manifest, sum)
			if len(fo.Methods) > 0 {
				b, err := encode(fo)
				if err != nil {
					return err
				}
				written[strings.ToLower(up.name)+"/"+strings.ReplaceAll(strings.TrimSuffix(rel, ".cs"), "/", "_")+".json"] = b
			}
		}
	}
	for key, m := range maps {
		if !m.used {
			problems = append(problems, key+": mapped but not found upstream")
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("%d problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
	b, err := encode(manifest)
	if err != nil {
		return err
	}
	written["manifest.json"] = b
	for _, up := range upstreams {
		if err := os.RemoveAll(filepath.Join(out, strings.ToLower(up.name))); err != nil {
			return err
		}
	}
	for rel, b := range written {
		path := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			return err
		}
	}
	cases, skipped := 0, 0
	for _, s := range manifest {
		cases += s.ExtractedCases
		skipped += s.ExcludedTestCases
	}
	fmt.Printf("%d cases extracted, %d [TestCase] lines excluded, %d files\n", cases, skipped, len(written))
	return nil
}

func encode(v any) ([]byte, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	err := enc.Encode(v)
	return []byte(b.String()), err
}

var testCaseLine = regexp.MustCompile(`(?m)^\s*\[TestCase\(`)

func countTestCases(src string) (int, error) {
	t, err := lex(src)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := 1; i+1 < len(t); i++ {
		if t[i].kind == tIdent && t[i].text == "TestCase" && (t[i-1].is("[") || t[i-1].is(",")) && t[i+1].is("(") {
			n++
		}
	}
	return n, nil
}

func fixtureFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".cs") {
			return err
		}
		rel, err := filepath.Rel(root, path)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	sort.Strings(out)
	return out, err
}

// qualityNames maps a member of Quality to its display name, such as WEBDL720p to WEBDL-720p.
func qualityNames(dir string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "src", "NzbDrone.Core", "Qualities", "Quality.cs"))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	re := regexp.MustCompile(`public static Quality (\w+)(?:\s*=>\s*|\s*\{\s*get\s*\{\s*return\s+)new Quality(?:\(\s*\d+\s*,\s*"([^"]*)"|[\s\S]*?Name\s*=\s*"([^"]*)")`)
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = m[2] + m[3]
	}
	return out, nil
}

// arguments binds one [TestCase] or source row to the method's parameters.
func arguments(meth *method, row [][]token) (map[string]any, error) {
	e := &env{values: map[string]any{}, used: map[string]bool{}}
	var positional [][]token
	for _, a := range row {
		if len(a) > 2 && a[0].kind == tIdent && a[1].is("=") {
			if a[0].text == "Description" {
				continue // a label for the test runner, not an input
			}
			return nil, fmt.Errorf("named test case argument %q is not supported", a[0].text)
		}
		positional = append(positional, a)
	}
	for i, p := range meth.params {
		switch {
		case p.variadic:
			rest := []any{}
			for _, a := range positional[i:] {
				v, err := e.eval(a)
				if err != nil {
					return nil, err
				}
				if l, ok := v.([]any); ok {
					rest = append(rest, l...)
				} else {
					rest = append(rest, v)
				}
			}
			e.values[p.name] = rest
			return e.values, nil
		case i < len(positional):
			v, err := e.eval(positional[i])
			if err != nil {
				return nil, err
			}
			e.values[p.name] = v
		case p.def != nil:
			v, err := e.eval(p.def)
			if err != nil {
				return nil, err
			}
			e.values[p.name] = v
		default:
			return nil, fmt.Errorf("no value for parameter %s", p.name)
		}
	}
	if len(positional) > len(meth.params) {
		return nil, fmt.Errorf("%d arguments for %d parameters", len(positional), len(meth.params))
	}
	return e.values, nil
}

func extract(fx *fixture, meth *method, m *mapping, qualities map[string]string) ([]Case, error) {
	rows := [][][]token{}
	for _, c := range meth.cases {
		rows = append(rows, split(c))
	}
	for _, s := range meth.sources {
		init, ok := fx.sources[s]
		if !ok {
			return nil, fmt.Errorf("test case source %s was not found", s)
		}
		for _, item := range split(init) {
			open := 0
			for open < len(item) && !item[open].is("{") {
				open++
			}
			if open == len(item) {
				return nil, fmt.Errorf("source %s: unsupported row %q", s, render(item))
			}
			rows = append(rows, split(item[open+1:len(item)-1]))
		}
	}
	if len(meth.cases) == 0 && len(meth.sources) == 0 {
		rows = append(rows, nil) // a plain [Test]
	}

	out := []Case{}
	for n, row := range rows {
		values, err := arguments(meth, row)
		if err != nil {
			return nil, fmt.Errorf("case %d: %w", n+1, err)
		}
		e := &env{values: values, used: map[string]bool{}, locals: map[string]any{}}
		if err := checkAssertions(meth.body, m.op); err != nil {
			return nil, err
		}
		cases, err := evaluate(meth, m, e, qualities)
		if err != nil {
			return nil, fmt.Errorf("case %d: %w", n+1, err)
		}
		for _, p := range meth.params {
			if !e.used[p.name] && !m.ignored[p.name] {
				return nil, fmt.Errorf("case %d: parameter %s is not used by any expectation", n+1, p.name)
			}
		}
		out = append(out, cases...)
	}
	return out, nil
}

// fixedAssertions is how many Should() assertions the operations that do not interpret them expect. Any other
// number means upstream added one that the operation would drop.
var fixedAssertions = map[string]int{
	"verifyQuality":        0,
	"verifyQualityFormats": 0,
	"ownQualityName":       1,
	"wordFormats":          1,
	"movieTitles":          2,
}

// checkAssertions fails on any form of assertion the extractor would pass over.
func checkAssertions(body []token, op string) error {
	found := 0
	for _, st := range statements(body) {
		for _, x := range st {
			if x.kind == tIdent && (x.text == "Assert" || strings.HasSuffix(x.text, "Assert")) {
				return fmt.Errorf("%s assertions are not supported", x.text)
			}
		}
		should := 0
		for _, x := range st {
			if x.kind == tIdent && strings.HasPrefix(x.text, "Should") {
				should++
			}
		}
		if should == 0 {
			continue
		}
		if _, _, _, ok, err := assertion(st); err != nil {
			return err
		} else if !ok || should > 1 {
			return fmt.Errorf("unsupported assertion %q", render(st))
		}
		found++
	}
	if want, fixed := fixedAssertions[op]; fixed && found != want {
		return fmt.Errorf("%s expects %d assertions, the method has %d", op, want, found)
	}
	return nil
}

func str(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("want a string, got %v", v)
	}
	return s, nil
}

func (e *env) param(name string) (any, error) {
	v, ok := e.lookup(name)
	if !ok {
		return nil, fmt.Errorf("parameter %s is missing", name)
	}
	return v, nil
}

func evaluate(meth *method, m *mapping, e *env, qualities map[string]string) ([]Case, error) {
	sts := statements(meth.body)
	if err := locals(sts, e); err != nil {
		return nil, err
	}
	switch m.op {
	case "verifyQuality":
		return verifyQuality(meth, e)
	case "verifyQualityFormats":
		return qualityFormats(meth, e)
	case "ownQualityName":
		v, err := e.param("quality")
		if err != nil {
			return nil, err
		}
		name, ok := qualities[fmt.Sprint(v)]
		if !ok {
			return nil, fmt.Errorf("unknown quality %v", v)
		}
		return []Case{{Input: "My series S01E01 [" + name + "]", Expect: map[string]any{"quality": v}}}, nil
	case "wordFormats":
		return wordFormats(sts, e)
	case "relativeDate":
		return relativeDate(sts, e)
	case "movieTitles":
		title, err := e.param("postTitle")
		if err != nil {
			return nil, err
		}
		titles, err := e.param("parsedTitles")
		if err != nil {
			return nil, err
		}
		input, err := str(title)
		if err != nil {
			return nil, err
		}
		full, err := via(meth, "movieTitles")
		if err != nil {
			return nil, err
		}
		return []Case{{Input: input, Via: full, Expect: map[string]any{"titles": titles}}}, nil
	}

	op, sameTitle := strings.CutSuffix(m.op, ":titleEqualsTitleWithoutYear")
	names, ok := calls[op]
	if !ok {
		return nil, fmt.Errorf("unknown operation %q", m.op)
	}
	receiver, args, found, err := findCall(meth.body, names)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("the method never calls %s", strings.Join(names, " or "))
	}
	target := receiver
	if receiver == nil {
		target = split(args)[0]
	}
	v, err := e.eval(target)
	if err != nil {
		return nil, err
	}
	input, err := str(v)
	if err != nil {
		return nil, err
	}

	expect := map[string]any{}
	if sameTitle {
		expect["titleEqualsTitleWithoutYear"] = true
	} else {
		for _, st := range sts {
			subject, verb, args, ok, err := assertion(st)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			// Both sides are cleaned upstream: record the raw title and let the harness clean it too.
			if n := len(args); n == 5 && args[1].is(".") && strings.HasPrefix(args[2].text, "Clean") {
				v, err := e.eval(args[:1])
				if err != nil {
					return nil, err
				}
				expect["cleanTitleOf"] = v
				continue
			}
			if err := e.expectation(expect, subject, verb, args); err != nil {
				return nil, err
			}
		}
	}
	rename(expect, op)
	if len(expect) == 0 && !m.noError {
		return nil, fmt.Errorf("no expectation was found")
	}
	full, err := via(meth, op)
	if err != nil {
		return nil, err
	}
	return []Case{{Input: input, Via: full, Expect: expect}}, nil
}

// rename gives an assertion on the bare result the field that the operation returns.
func rename(expect map[string]any, op string) {
	move := func(from, to string) {
		if v, ok := expect[from]; ok {
			delete(expect, from)
			expect[to] = v
		}
	}
	switch op {
	case "language":
		move("value", "languages")
	case "subtitleLang":
		move("value", "language")
	case "releaseGroup":
		move("value", "releaseGroup")
		if expect["rejected"] == true {
			delete(expect, "rejected")
			expect["releaseGroup"] = nil
		}
	case "cleanTitle":
		move("value", "cleanTitle")
	case "seriesName":
		delete(expect, "value")
	case "isoLanguage":
		if v, ok := expect["value"]; ok && v == nil {
			delete(expect, "value")
			expect["rejected"] = true
		}
	}
}

// via names the whole parse a movie or language test reads from: Radarr's takes a flag for folder names.
func via(meth *method, op string) (string, error) {
	if op != "movie" && op != "movieTitles" && op != "language" {
		return "", nil
	}
	_, args, found, err := findCall(meth.body, []string{"Parser.ParseMovieTitle"})
	if err != nil {
		return "", err
	}
	if found {
		if parts := split(args); len(parts) == 2 && parts[1][0].is("true") {
			return "movieFolder", nil
		}
		if op == "language" {
			return "movie", nil
		}
		return "", nil
	}
	if op == "language" {
		if _, _, found, err = findCall(meth.body, []string{"Parser.ParseTitle"}); found {
			return "series", err
		}
	}
	return "", err
}

// locals records the variables a method builds before asserting.
func locals(sts [][]token, e *env) error {
	for _, st := range sts {
		eq := -1
		for i, x := range st {
			if x.is("=") {
				eq = i
				break
			}
		}
		if eq < 1 {
			continue
		}
		name, rhs := st[eq-1].text, st[eq+1:]
		s := render(rhs)
		switch {
		case name == "postTitle" && strings.HasPrefix(s, "XmlCleaner.ReplaceUnicode("):
			e.locals["replaceUnicode"] = true
		case (name == "title" || name == "path") && len(rhs) == 1 && rhs[0].kind == tString:
			e.locals[name] = rhs[0].text
		case strings.HasPrefix(s, "newDateTime(year,month,day)"):
			var ymd [3]int
			for i, p := range []string{"year", "month", "day"} {
				v, err := e.param(p)
				if err != nil {
					return err
				}
				if ymd[i], err = strconv.Atoi(fmt.Sprint(v)); err != nil {
					return err
				}
			}
			e.locals["airDate"] = fmt.Sprintf("%04d-%02d-%02d", ymd[0], ymd[1], ymd[2])
		case strings.HasPrefix(s, "Enumerable.Range(firstAbsoluteEpisodeNumber,"):
			var bounds [2]int
			for i, p := range []string{"firstAbsoluteEpisodeNumber", "lastAbsoluteEpisodeNumber"} {
				v, err := e.param(p)
				if err != nil {
					return err
				}
				if bounds[i], err = strconv.Atoi(fmt.Sprint(v)); err != nil {
					return err
				}
			}
			all := []any{}
			for i := bounds[0]; i <= bounds[1]; i++ {
				all = append(all, i)
			}
			e.locals["absoluteEpisodeNumbers"] = all
		case name == "yearTooLow":
			// title.Expand(new { year = 1950, month = 10, day = 14 })
			v, err := e.param("title")
			if err != nil {
				return err
			}
			out := fmt.Sprint(v)
			for i := 0; i+2 < len(rhs); i++ {
				if rhs[i+1].is("=") && rhs[i+2].kind == tNumber {
					out = strings.ReplaceAll(out, "{"+rhs[i].text+"}", rhs[i+2].text)
				}
			}
			e.locals[name] = out
		}
	}
	return nil
}

// verifyQuality follows the fixtures' ParseAndVerifyQuality helper.
func verifyQuality(meth *method, e *env) ([]Case, error) {
	_, args, found, err := findHelper(meth.body, "ParseAndVerifyQuality")
	if err != nil || !found {
		return nil, fmt.Errorf("ParseAndVerifyQuality is not called: %v", err)
	}
	var v []any
	for _, a := range split(args) {
		x, err := e.eval(a)
		if err != nil {
			return nil, err
		}
		v = append(v, x)
	}
	input, err := str(v[0])
	if err != nil {
		return nil, err
	}
	expect := map[string]any{}
	proper := false
	switch {
	case len(v) == 3: // Sonarr: title, quality, proper
		expect["quality"], proper = v[1], v[2] == true
	default: // Radarr: title, source, proper, resolution, modifier
		expect["source"], proper = v[1], v[2] == true
		if v[3] != "Unknown" {
			expect["resolution"] = v[3]
		}
		if len(v) > 4 && v[4] != "NONE" {
			expect["modifier"] = v[4]
		}
	}
	expect["revisionVersion"] = 1
	if proper {
		expect["revisionVersion"] = 2
	}
	return []Case{{Input: input, Expect: expect}}, nil
}

func findHelper(body []token, name string) (receiver, args []token, found bool, err error) {
	for i := 1; i < len(body); i++ {
		if body[i].is("(") && body[i-1].text == name {
			end, err := closing(body, i)
			if err != nil {
				return nil, nil, false, err
			}
			return nil, body[i+1 : end], true, nil
		}
	}
	return nil, nil, false, nil
}

// qualityFormats follows the loop that joins a quality string with each separator.
func qualityFormats(meth *method, e *env) ([]Case, error) {
	get := func(name string) any { v, _ := e.lookup(name); return v }
	q, err := str(get("qualityString"))
	if err != nil {
		return nil, err
	}
	expect := map[string]any{"revisionVersion": 1}
	if v := get("quality"); v != nil {
		expect["quality"] = v
	} else {
		expect["source"] = get("source")
		if r := get("resolution"); r != "Unknown" {
			expect["resolution"] = r
		}
		if mod := get("modifier"); mod != "NONE" {
			expect["modifier"] = mod
		}
	}
	var out []Case
	for _, sep := range []string{"-", ".", " ", "_"} {
		out = append(out, Case{Input: "My series S01E01 " + strings.ReplaceAll(q, " ", sep), Expect: expect})
	}
	return out, nil
}

// wordFormats follows the title cleaning loops: string.Format each dirty format with a word.
func wordFormats(sts [][]token, e *env) ([]Case, error) {
	var formats []string
	var word string
	var want []token
	for _, st := range sts {
		for i, x := range st {
			if x.is("dirtyFormat") && i+1 < len(st) && st[i+1].is("=") {
				for _, y := range st[i+2:] {
					if y.kind == tString {
						formats = append(formats, y.text)
					}
				}
			}
			if x.is("Format") && i+1 < len(st) && st[i+1].is("(") {
				end, err := closing(st, i+1)
				if err != nil {
					return nil, err
				}
				v, err := e.eval(split(st[i+2 : end])[1])
				if err != nil {
					return nil, err
				}
				word = fmt.Sprint(v)
			}
		}
		_, verb, args, ok, err := assertion(st)
		if err != nil {
			return nil, err
		}
		if ok {
			if verb != "Be" || want != nil {
				return nil, fmt.Errorf("want one Be assertion")
			}
			want = args
		}
	}
	if len(formats) == 0 || word == "" || want == nil {
		return nil, fmt.Errorf("could not read the format loop")
	}
	// The expectation is literals and word, optionally word.ToLower(), joined with +.
	var expected strings.Builder
	for i := 0; i < len(want); i++ {
		switch x := want[i]; {
		case x.kind == tString:
			expected.WriteString(x.text)
		case x.is("+"):
		case x.is("word") && i+2 < len(want) && want[i+2].is("ToLower"):
			e.lookup("word")
			expected.WriteString(strings.ToLower(word))
			i += 4
		case x.is("word"):
			e.lookup("word")
			expected.WriteString(word)
		default:
			return nil, fmt.Errorf("unknown term %q", x.text)
		}
	}
	var out []Case
	for _, f := range formats {
		out = append(out, Case{Input: strings.ReplaceAll(f, "{0}", word), Expect: map[string]any{"cleanTitle": expected.String()}})
	}
	return out, nil
}

// relativeDate covers the daily episode tests that build their input from today's date.
func relativeDate(sts [][]token, e *env) ([]Case, error) {
	var input string
	offset := 2
	if v, ok := e.lookup("days"); ok {
		n, err := strconv.Atoi(fmt.Sprint(v))
		if err != nil {
			return nil, err
		}
		offset = n
		for _, st := range sts {
			for _, x := range st {
				if x.kind == tString && strings.Contains(x.text, "{0:yyyy.MM.dd}") {
					input = strings.ReplaceAll(x.text, "{0:yyyy.MM.dd}", "{year}.{month}.{day}")
				}
			}
		}
	} else if v, ok := e.lookup("title"); ok {
		input = fmt.Sprint(v)
	}
	if input == "" {
		return nil, fmt.Errorf("no input template")
	}
	expect := map[string]any{}
	for _, st := range sts {
		_, verb, _, ok, err := assertion(st)
		if err != nil {
			return nil, err
		}
		switch {
		case !ok:
		case verb == "Be":
			expect["airDate"] = "{year}-{month}-{day}"
		case verb == "BeNull":
			expect["rejected"] = true
		case verb != "NotBeNull":
			return nil, fmt.Errorf("unexpected assertion %s", verb)
		}
	}
	if len(expect) == 0 {
		return nil, fmt.Errorf("no expectation was found")
	}
	return []Case{{Input: input, InputOffsetDays: &offset, Expect: expect}}, nil
}
