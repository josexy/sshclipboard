package locales

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
)

func TestPlurals(t *testing.T) {
	for _, tc := range []struct {
		lang                   string
		uploaded, failed, quit [3]string
	}{
		{"en", [3]string{"0 files uploaded", "1 file uploaded", "2 files uploaded"}, [3]string{"No failures", "1 failure", "2 failures"}, [3]string{"0 uploads are", "1 upload is", "2 uploads are"}},
		{"zh-Hans", [3]string{"已上传 0 个文件", "已上传 1 个文件", "已上传 2 个文件"}, [3]string{"无失败记录", "1 次失败", "2 次失败"}, [3]string{"还有 0 项", "还有 1 项", "还有 2 项"}},
	} {
		m := In(tc.lang)
		for n := range 3 {
			if got := m.SummaryUploaded(n); got != tc.uploaded[n] {
				t.Errorf("%s uploaded %d: %q", tc.lang, n, got)
			}
			if got := m.SummaryFailed(n); got != tc.failed[n] {
				t.Errorf("%s failed %d: %q", tc.lang, n, got)
			}
			if got := m.QuitMessage(n); !strings.HasPrefix(got, tc.quit[n]) {
				t.Errorf("%s quit %d: %q", tc.lang, n, got)
			}
		}
	}
}

func TestLiteralBracesAndArguments(t *testing.T) {
	at := time.Date(2026, 11, 12, 15, 30, 45, 0, time.Local)
	for _, tc := range []struct{ lang, invalid, speed, clock string }{
		{"en", "{nmae} is an unknown token (position 1)", "30% · 2.1 MB/s", "3:30"},
		{"zh-Hans", "无法识别变量 {nmae}（位置 1）", "30% · 2.1 MB/秒", "15:30"},
	} {
		m := In(tc.lang)
		for _, key := range []string{"{path}", "{dir}", "{name}", "{user}", "{host}", "{port}", "{profile}"} {
			if s := m.CopyTemplateHint(); !strings.Contains(s, key) {
				t.Errorf("%s missing %s: %q", tc.lang, key, s)
			}
		}
		for _, key := range []string{"{name}", "{date:FORMAT}", "{counter:N}", "{{", "}}"} {
			if s := m.TokensHelp(); !strings.Contains(s, key) {
				t.Errorf("%s missing %s: %q", tc.lang, key, s)
			}
		}
		if got := m.ErrUnknownToken("{nmae}", 1); got != tc.invalid {
			t.Error(got)
		}
		if got := m.Progress(30, "2.1 MB"); got != tc.speed {
			t.Error(got)
		}
		if today, earlier := m.TimeToday(at), m.TimeEarlier(at); !strings.Contains(today, tc.clock) || !strings.Contains(earlier, today) || !strings.Contains(earlier, "11") || !strings.Contains(earlier, "12") {
			t.Errorf("%s date/time: %q, %q", tc.lang, today, earlier)
		}
	}
}

// MyGo only warns about missing messages and unused parameters.
func catalogArgs(data []byte) (map[string][]string, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	keys := make(map[string][]string)
	for key, value := range raw {
		if strings.HasPrefix(key, "@") {
			continue
		}
		var s string
		if err := json.Unmarshal(value, &s); err != nil || strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("empty or invalid message %q", key)
		}
		m, err := i18n.ParseMessage(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		var names []string
		for _, arg := range m.Args() {
			names = append(names, arg.Name)
		}
		slices.Sort(names)
		keys[key] = names
	}
	return keys, nil
}

func compareCatalogs(src, dst []byte) error {
	want, err := catalogArgs(src)
	if err != nil {
		return err
	}
	got, err := catalogArgs(dst)
	if err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		args, ok := got[key]
		if !ok {
			return fmt.Errorf("missing message %q", key)
		}
		if !slices.Equal(args, want[key]) {
			return fmt.Errorf("%s has arguments %v, want %v", key, args, want[key])
		}
	}
	if len(got) != len(want) {
		return fmt.Errorf("got %d messages, want %d", len(got), len(want))
	}
	return nil
}

func TestCatalogCoverage(t *testing.T) {
	read := func(path string) []byte {
		data, err := files.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if err := compareCatalogs(read("en.json"), read("zh-Hans.json")); err != nil {
		t.Fatal(err)
	}
	src := []byte(`{"verify":"{host} {fingerprint}","@verify":{"description":"Check identity"}}`)
	for _, bad := range []string{`{}`, `{"verify":"{host}"}`, `{"verify":" "}`} {
		if compareCatalogs(src, []byte(bad)) == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if err := compareCatalogs(src, []byte(`{"verify":"{fingerprint} {host}"}`)); err != nil {
		t.Fatal(err)
	}
}
