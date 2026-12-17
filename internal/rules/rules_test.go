package rules

import (
	"errors"
	"os"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/josexy/sshclipboard/internal/naming"
	"github.com/josexy/sshclipboard/internal/store"
)

func i64(v int64) *int64 { return &v }
func ip(v int) *int      { return &v }

func rule(id int64, name string, action store.Action, c store.Conditions) store.Rule {
	return store.Rule{ID: id, Position: int(id), Name: name, Enabled: true, Action: action, Conditions: c}
}

func kinds(k ...store.Kind) []store.Kind { return k }

func TestValidateRejects(t *testing.T) {
	for _, c := range []struct {
		name  string
		rule  store.Rule
		field string
	}{
		// Spec "Invalid regex rejected".
		{"bad regex", rule(1, "r", store.ActionUpload, store.Conditions{TextRegex: "([a-z"}), FieldRegex},
		{"size min > max", rule(1, "r", store.ActionSkip, store.Conditions{MinSize: i64(10), MaxSize: i64(5)}), FieldSize},
		{"width min > max", rule(1, "r", store.ActionSkip, store.Conditions{MinWidth: ip(100), MaxWidth: ip(10)}), FieldWidth},
		{"height min > max", rule(1, "r", store.ActionSkip, store.Conditions{MinHeight: ip(2), MaxHeight: ip(1)}), FieldHeight},
		{"negative size", rule(1, "r", store.ActionSkip, store.Conditions{MaxSize: i64(-1)}), FieldSize},
		{"bad glob", rule(1, "r", store.ActionSkip, store.Conditions{Glob: "[a-"}), FieldGlob},
		{"bad template", store.Rule{ID: 1, Name: "r", Action: store.ActionUpload, TemplateOverride: "{nmae}.{ext}"}, FieldTemplate},
		{"bad dir", store.Rule{ID: 1, Name: "r", Action: store.ActionUpload, DirOverride: "~/../etc"}, FieldDir},
		{"no name", store.Rule{ID: 1, Name: " ", Action: store.ActionUpload}, FieldName},
		{"bad action", store.Rule{ID: 1, Name: "r", Action: "delete"}, FieldAction},
	} {
		err := Validate(c.rule)
		if err == nil || err.Field(c.field) == nil {
			t.Errorf("%s: got %v, want an error on %s", c.name, err, c.field)
		}
	}
	err := Validate(rule(1, "r", store.ActionUpload, store.Conditions{TextRegex: "([a-z"}))
	// The field shows the parser's own message.
	var se *syntax.Error
	if !errors.As(err.Field(FieldRegex), &se) {
		t.Errorf("regex error %v is not the parse error", err.Field(FieldRegex))
	}
	if err := Validate(rule(1, "ok", store.ActionUpload, store.Conditions{
		Kinds: kinds(store.KindText), TextRegex: `^https?://`, MinSize: i64(1), MaxSize: i64(1),
	})); err != nil {
		t.Errorf("valid rule: %v", err)
	}
}

func TestCompileReportsPerRuleErrors(t *testing.T) {
	set, errs := Compile([]store.Rule{
		rule(1, "good", store.ActionSkip, store.Conditions{Kinds: kinds(store.KindText)}),
		rule(2, "bad regex", store.ActionSkip, store.Conditions{TextRegex: "([a-z"}),
		rule(3, "bad size", store.ActionSkip, store.Conditions{MinSize: i64(9), MaxSize: i64(1)}),
	}, store.ActionUpload)
	if len(errs) != 2 {
		t.Fatalf("errors %v", errs)
	}
	var re *RuleError
	if !errors.As(errs[0], &re) || re.RuleID != 2 || !errors.As(errs[1], &re) || re.RuleID != 3 {
		t.Errorf("errors %v", errs)
	}
	if d := set.Evaluate(Entry{Kind: store.KindText, FileName: "text.txt", Text: "x"}); d.RuleName != "good" {
		t.Errorf("valid rules still evaluate: %+v", d)
	}
}

func file(name string, size int64) Entry {
	return Entry{Kind: store.KindFile, FileName: name, Size: size}
}
func image(w, h int) Entry {
	return Entry{Kind: store.KindImage, FileName: PseudoName(store.KindImage), Width: w, Height: h, Size: 1000}
}
func text(s string) Entry {
	return Entry{Kind: store.KindText, FileName: PseudoName(store.KindText), Text: s, Size: int64(len(s))}
}

func compileOK(t *testing.T, def store.Action, rs ...store.Rule) *Set {
	t.Helper()
	set, errs := Compile(rs, def)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return set
}

// Cases beyond the examples of docs/rules.md, which TestDocsRulesExamples
// checks.
func TestEvaluate(t *testing.T) {
	skipExe := rule(1, "No executables", store.ActionSkip, store.Conditions{Extensions: []string{"exe"}})
	logs := rule(1, "Logs", store.ActionUpload, store.Conditions{Kinds: kinds(store.KindFile),
		Extensions: []string{"log", " .TXT"}, MaxSize: i64(10 * store.MB)})
	tiny := rule(1, "Tiny images", store.ActionSkip, store.Conditions{Kinds: kinds(store.KindImage), MaxWidth: ip(31)})
	urls := rule(1, "URLs", store.ActionUpload, store.Conditions{Kinds: kinds(store.KindText), TextRegex: `^https?://`})
	glob := rule(1, "Glob", store.ActionSkip, store.Conditions{Glob: "IMAGE.*"})
	disabled := rule(1, "Off", store.ActionSkip, store.Conditions{})
	disabled.Enabled = false
	defaults := store.DefaultRules()
	defaults[0].ID, defaults[1].ID = 1, 2

	for _, c := range []struct {
		name     string
		set      *Set
		entry    Entry
		rule     string
		action   store.Action
		override string
	}{
		{"extension ignores case", compileOK(t, store.ActionUpload, skipExe), file("setup.EXE", 10), "No executables", store.ActionSkip, ""},
		{"extension list trimmed", compileOK(t, store.ActionSkip, logs), file("notes.txt", 1), "Logs", store.ActionUpload, ""},
		{"too big", compileOK(t, store.ActionSkip, logs), file("server.log", 11*store.MB), store.RuleDefault, store.ActionSkip, ""},
		{"wrong kind", compileOK(t, store.ActionSkip, logs), text("x"), store.RuleDefault, store.ActionSkip, ""},
		{"normal image", compileOK(t, store.ActionUpload, tiny), image(32, 16), store.RuleDefault, store.ActionUpload, ""},
		{"text regex miss", compileOK(t, store.ActionSkip, urls), text("see https://x"), store.RuleDefault, store.ActionSkip, ""},
		// "Condition does not apply to kind".
		{"dims vs file", compileOK(t, store.ActionUpload, tiny), file("a.png", 1), store.RuleDefault, store.ActionUpload, ""},
		// "Glob on an image entry", case-insensitive.
		{"glob pattern ignores case", compileOK(t, store.ActionUpload, glob), image(10, 10), "Glob", store.ActionSkip, ""},
		{"glob ?", compileOK(t, store.ActionUpload, rule(1, "Q", store.ActionSkip, store.Conditions{Glob: "a?c.txt"})), file("ABC.txt", 1), "Q", store.ActionSkip, ""},
		{"text has an extension", compileOK(t, store.ActionUpload, rule(1, "T", store.ActionSkip, store.Conditions{Extensions: []string{"txt"}})), text("hi"), "T", store.ActionSkip, ""},
		// Disabled rules are ignored.
		{"disabled", compileOK(t, store.ActionUpload, disabled), file("a", 1), store.RuleDefault, store.ActionUpload, ""},
		{"fresh small file", compileOK(t, store.ActionUpload, defaults...), file("a.pdf", 99*store.MB), store.RuleDefault, store.ActionUpload, ""},
	} {
		d := c.set.Evaluate(c.entry)
		if d.RuleName != c.rule || d.Action != c.action || d.DirOverride != c.override {
			t.Errorf("%s: got %+v, want rule %q action %s override %q", c.name, d, c.rule, c.action, c.override)
		}
		if d.Default() != (c.rule == store.RuleDefault) {
			t.Errorf("%s: Default() %v", c.name, d.Default())
		}
	}
}

func TestSkipRuleCarriesNoOverrides(t *testing.T) {
	r := rule(1, "S", store.ActionSkip, store.Conditions{})
	r.DirOverride, r.TemplateOverride = "x", "{name}"
	if d := compileOK(t, store.ActionUpload, r).Evaluate(file("a", 1)); d.DirOverride != "" || d.TemplateOverride != "" {
		t.Errorf("%+v", d)
	}
}

func TestResolveDir(t *testing.T) {
	v := naming.Vars{Now: time.Date(2026, 11, 12, 15, 30, 45, 0, time.Local), Kind: "image"}
	r := rule(1, "Shots", store.ActionUpload, store.Conditions{Kinds: kinds(store.KindImage)})
	r.DirOverride = "screenshots/{date}"
	d := compileOK(t, store.ActionUpload, r).Evaluate(image(10, 10))
	// Spec "Relative directory override".
	if got, err := d.Dir("~/clipboard", v); err != nil || got != "~/clipboard/screenshots/2026-11-12" {
		t.Errorf("relative: %q %v", got, err)
	}
	for _, c := range []struct{ profile, override, want string }{
		{"~/clipboard", "/srv/{kind}", "/srv/image"},
		{"~/clipboard", "~/shots", "~/shots"},
		{"~/clipboard/{date:YYYY-MM}", "", "~/clipboard/2026-11"},
		{"/data", "in", "/data/in"},
	} {
		if got, err := ResolveDir(c.profile, c.override, v); err != nil || got != c.want {
			t.Errorf("ResolveDir(%q, %q) = %q %v, want %q", c.profile, c.override, got, err, c.want)
		}
	}
	if _, err := ResolveDir("~/clipboard", "../x", v); err == nil {
		t.Error("a traversing override was resolved")
	}
}

func docSize(t *testing.T, s string) int64 {
	t.Helper()
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	mult := int64(1)
	if strings.HasSuffix(s, "MB") {
		s, mult = strings.TrimSuffix(s, "MB"), store.MB
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("size %q", s)
	}
	return n * mult
}

// docRule parses "skip kind=image maxwidth=31" and the like.
func docRule(t *testing.T, id int64, s string) store.Rule {
	t.Helper()
	fields := strings.Fields(s)
	r := store.Rule{ID: id, Name: "rule " + strconv.FormatInt(id, 10), Enabled: true, Action: store.Action(fields[0])}
	for _, f := range fields[1:] {
		k, v, _ := strings.Cut(f, "=")
		c := &r.Conditions
		switch k {
		case "kind":
			c.Kinds = append(c.Kinds, store.Kind(v))
		case "ext":
			c.Extensions = strings.Split(v, ",")
		case "glob":
			c.Glob = v
		case "min":
			n := docSize(t, v)
			c.MinSize = &n
		case "max":
			n := docSize(t, v)
			c.MaxSize = &n
		case "maxwidth":
			n, _ := strconv.Atoi(v)
			c.MaxWidth = &n
		case "regex":
			c.TextRegex = v
		case "dir":
			r.DirOverride = v
		default:
			t.Fatalf("unknown condition %q", f)
		}
	}
	return r
}

var (
	docCode  = regexp.MustCompile("`([^`]*)`")
	docImage = regexp.MustCompile(`^image (\d+)×(\d+)$`)
)

func docEntry(t *testing.T, cell string) Entry {
	t.Helper()
	if m := docImage.FindStringSubmatch(cell); m != nil {
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		return image(w, h)
	}
	code := docCode.FindStringSubmatch(cell)
	if code == nil {
		t.Fatalf("entry %q", cell)
	}
	rest := strings.TrimSpace(docCode.ReplaceAllString(cell, ""))
	switch {
	case strings.HasPrefix(cell, "text "):
		return text(code[1])
	case strings.HasPrefix(cell, "file "):
		size := int64(1000)
		if r := strings.TrimSpace(strings.TrimPrefix(rest, "file")); r != "" {
			size = docSize(t, r)
		}
		return file(code[1], size)
	}
	t.Fatalf("entry %q", cell)
	return Entry{}
}

// The examples in docs/rules.md are test cases.
func TestDocsRulesExamples(t *testing.T) {
	b, err := os.ReadFile("../../docs/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	_, examples, ok := strings.Cut(string(b), "## Examples")
	if !ok {
		t.Fatal("no Examples section")
	}
	v := naming.Vars{Now: time.Date(2026, 11, 12, 15, 30, 45, 0, time.Local)}
	checked := 0
	for _, line := range strings.Split(examples, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		var list []store.Rule
		for i, rs := range strings.Split(docCode.FindStringSubmatch(cells[0])[1], ";") {
			list = append(list, docRule(t, int64(i+1), strings.TrimSpace(rs)))
		}
		set, errs := Compile(list, store.Action(cells[1]))
		if len(errs) > 0 {
			t.Fatalf("%s: %v", cells[0], errs)
		}
		entry := docEntry(t, cells[2])
		d := set.Evaluate(entry)

		parts := strings.Split(cells[3], ", ")
		wantAction, wantRule := store.Action(parts[0]), parts[1]
		got := "default action"
		if !d.Default() {
			got = "rule " + strconv.FormatInt(d.RuleID, 10)
		}
		if d.Action != wantAction || got != wantRule {
			t.Errorf("%s with %s: got %s by %s, want %s by %s", cells[0], cells[2], d.Action, got, wantAction, wantRule)
		}
		if len(parts) > 2 {
			v.Kind = string(entry.Kind)
			dir, err := d.Dir("~/clipboard", v)
			if want := docCode.FindStringSubmatch(parts[2])[1]; err != nil || dir != want {
				t.Errorf("%s: folder %q %v, want %q", cells[0], dir, err, want)
			}
		}
		checked++
	}
	if checked < 10 {
		t.Errorf("checked %d examples", checked)
	}
}
