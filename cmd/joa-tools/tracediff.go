package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// runTraceDiff is `joa-tools tracediff [-ignore k1,k2] [-max N] A B`
// (docs/09 §3.3: traces are compared event by event). One event is one
// line: a JSON object or logfmt key=value pairs (the -ai-trace format);
// events are compared by their fields, minus the ignored keys, in order.
func runTraceDiff(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("tracediff", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ignore := fs.String("ignore", "", "comma-separated keys to ignore (e.g. time,clock)")
	maxDiffs := fs.Int("max", 10, "differing events printed (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: joa-tools tracediff [-ignore k1,k2] [-max N] A B")
	}
	skip := map[string]bool{}
	for _, k := range strings.Split(*ignore, ",") {
		if k = strings.TrimSpace(k); k != "" {
			skip[k] = true
		}
	}
	var ev [2][]traceEvent
	for i := range ev {
		var err error
		if ev[i], err = readTrace(fs.Arg(i)); err != nil {
			return err
		}
	}
	n := 0
	for i := 0; i < max(len(ev[0]), len(ev[1])); i++ {
		if i >= len(ev[0]) || i >= len(ev[1]) {
			only := fs.Arg(0)
			if i >= len(ev[0]) {
				only = fs.Arg(1)
			}
			fmt.Fprintf(stdout, "event %d: only in %s\n", i+1, only)
			n++
			break
		}
		keys := diffKeys(ev[0][i].fields, ev[1][i].fields, skip)
		if len(keys) == 0 {
			continue
		}
		n++
		if *maxDiffs == 0 || n <= *maxDiffs {
			fmt.Fprintf(stdout, "event %d (lines %d / %d):\n", i+1, ev[0][i].line, ev[1][i].line)
			for _, k := range keys {
				fmt.Fprintf(stdout, "  %s: %q -> %q\n", k, ev[0][i].fields[k], ev[1][i].fields[k])
			}
		}
	}
	if n > 0 {
		return fmt.Errorf("%d differing event(s) (%d vs %d events)", n, len(ev[0]), len(ev[1]))
	}
	fmt.Fprintf(stdout, "traces match (%d events)\n", len(ev[0]))
	return nil
}

type traceEvent struct {
	line   int
	fields map[string]string
}

func readTrace(path string) ([]traceEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []traceEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<24)
	for n := 1; sc.Scan(); n++ {
		t := strings.TrimSpace(sc.Text())
		if t == "" {
			continue
		}
		m, err := parseTraceLine(t)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, n, err)
		}
		out = append(out, traceEvent{line: n, fields: m})
	}
	return out, sc.Err()
}

// parseTraceLine reads a JSON object (values rendered as JSON) or logfmt.
func parseTraceLine(t string) (map[string]string, error) {
	m := map[string]string{}
	if strings.HasPrefix(t, "{") {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(t), &raw); err != nil {
			return nil, err
		}
		for k, v := range raw {
			m[k] = string(v)
		}
		return m, nil
	}
	for i := 0; i < len(t); {
		for i < len(t) && t[i] == ' ' {
			i++
		}
		if i >= len(t) {
			break
		}
		j := i
		for j < len(t) && t[j] != '=' && t[j] != ' ' {
			j++
		}
		key := t[i:j]
		if j >= len(t) || t[j] == ' ' {
			m[key] = "" // a bare word
			i = j
			continue
		}
		j++ // '='
		if j < len(t) && t[j] == '"' {
			k := j + 1
			for k < len(t) && t[k] != '"' {
				if t[k] == '\\' {
					k++
				}
				k++
			}
			if k >= len(t) {
				return nil, fmt.Errorf("unterminated quote in %q", key)
			}
			m[key] = t[j+1 : k]
			i = k + 1
			continue
		}
		k := j
		for k < len(t) && t[k] != ' ' {
			k++
		}
		m[key] = t[j:k]
		i = k
	}
	return m, nil
}

func diffKeys(a, b map[string]string, skip map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range []map[string]string{a, b} {
		for k := range m {
			if seen[k] || skip[k] {
				continue
			}
			seen[k] = true
			va, oka := a[k]
			vb, okb := b[k]
			if va != vb || oka != okb {
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}
