// Command test_summary reads `go test -json` output on stdin and prints a
// human-readable report: every package result, the full output of every
// failing test, every skipped test grouped by its skip reason, and a final
// pass/fail/skip count line. It exits non-zero when any test or package failed.
//
// `go test` without -v prints only per-package "ok" lines, so this is how the
// per-test counts reach the build log.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

type event struct {
	Action  string
	Package string
	Test    string
	Output  string
	Elapsed float64
}

func main() {
	outputs := map[string][]string{}
	var passed, failed, skipped int
	var failedTests []string
	skipReasons := map[string][]string{}
	var pkgLines []string
	pkgFailed := false

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		var ev event
		if err := json.Unmarshal(line, &ev); err != nil {
			// Build errors etc. are printed as plain text.
			fmt.Println(string(line))
			continue
		}
		key := ev.Package + " " + ev.Test
		switch ev.Action {
		case "output":
			if ev.Test != "" {
				outputs[key] = append(outputs[key], ev.Output)
			} else if strings.HasPrefix(ev.Output, "FAIL") || strings.Contains(ev.Output, "build failed") || strings.HasPrefix(ev.Output, "#") {
				fmt.Print(ev.Output)
			}
		case "pass", "fail", "skip":
			if ev.Test == "" {
				pkgLines = append(pkgLines, fmt.Sprintf("%-4s %s (%.2fs)", strings.ToUpper(ev.Action), ev.Package, ev.Elapsed))
				if ev.Action == "fail" {
					pkgFailed = true
				}
				continue
			}
			switch ev.Action {
			case "pass":
				passed++
			case "fail":
				failed++
				failedTests = append(failedTests, key)
				fmt.Printf("=== FAILED %s\n%s", key, strings.Join(outputs[key], ""))
			case "skip":
				skipped++
				skipReasons[reason(outputs[key])] = append(skipReasons[reason(outputs[key])], ev.Package+"."+ev.Test)
			}
			delete(outputs, key)
		}
	}

	fmt.Println("\n===== Package results =====")
	for _, l := range pkgLines {
		fmt.Println(l)
	}

	fmt.Printf("\n===== Skipped tests (%d), grouped by reason =====\n", skipped)
	reasons := make([]string, 0, len(skipReasons))
	for r := range skipReasons {
		reasons = append(reasons, r)
	}
	sort.Strings(reasons)
	for _, r := range reasons {
		names := skipReasons[r]
		list := strings.Join(names, ", ")
		if len(list) > 300 {
			list = list[:300] + " ..."
		}
		fmt.Printf("SKIP x%d reason=%q tests: %s\n", len(names), r, list)
	}

	if len(failedTests) > 0 {
		fmt.Println("\n===== Failed tests =====")
		for _, t := range failedTests {
			fmt.Println("FAIL", t)
		}
	}
	fmt.Printf("\nTEST SUMMARY: %d passed, %d failed, %d skipped, %d total\n", passed, failed, skipped, passed+failed+skipped)
	if failed > 0 || pkgFailed {
		os.Exit(1)
	}
}

// reason returns the skip message logged by t.Skip: the last output line of
// the test that is not one of the runner's own status lines.
func reason(lines []string) string {
	r := "no reason logged"
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "=== ") || strings.HasPrefix(t, "--- ") {
			continue
		}
		r = t
	}
	if len(r) > 160 {
		r = r[:160] + "..."
	}
	return r
}
