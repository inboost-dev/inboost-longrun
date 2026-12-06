package main

import (
	"fmt"
	"strings"
	"testing"
)

func makeLines(n int, prefix string) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("%s line %d", prefix, i+1)
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestBashFilterSkipsTargetedReadsAndHonorsEnv(t *testing.T) {
	readOut := makeLines(200, "code")
	if got := compressPassedTestOutput("sed -n '1,200p' app.py", readOut, 0.05); got != readOut {
		t.Fatalf("expected targeted read under 800 lines to pass through untouched")
	}

	generic200 := makeLines(200, "install")
	if got := compressPassedTestOutput("pip install foo", generic200, 0.10); got != generic200 {
		t.Fatalf("expected generic output under 400 lines to pass through untouched")
	}

	generic500 := makeLines(500, "install")
	got := compressPassedTestOutput("pip install foo", generic500, 0.25)
	if !strings.Contains(got, "[InBoost L0 Bash Filter: 420 verbose lines compressed") {
		t.Fatalf("expected default Bash Filter compression at 500 lines, got: %s", got[:120])
	}

	t.Setenv("INBOOST_BASH_FILTER_ENABLED", "0")
	if gotDisabled := compressPassedTestOutput("pip install foo", generic500, 0.25); gotDisabled != generic500 {
		t.Fatalf("expected INBOOST_BASH_FILTER_ENABLED=0 to disable compression")
	}
}

func TestTestCrusherConfiguration(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		if i%5 == 0 {
			fmt.Fprintf(&b, "app/mod_%d.py:%d: in test_fn\n", i, i+10)
		} else {
			fmt.Fprintf(&b, "verbose trace line %d\n", i)
		}
	}
	b.WriteString("FAILED tests/test_app.py::test_fn\n")
	b.WriteString("E   assert 1 == 2\n")
	raw := b.String()

	resDefault := toolCleanTestLog(raw)
	if resDefault.IsError || len(resDefault.Content) == 0 {
		t.Fatalf("expected toolCleanTestLog to succeed, got: %+v", resDefault)
	}
	gotDefault := resDefault.Content[0].Text
	if !strings.Contains(gotDefault, "Test Failure Summary") {
		t.Fatalf("expected Test Failure Summary header, got:\n%s", gotDefault)
	}
	if !strings.Contains(gotDefault, "**Call Stack (User Code):**") || !strings.Contains(gotDefault, "**Failing Assertions:**") {
		t.Fatalf("expected frames and assertions by default, got:\n%s", gotDefault)
	}

	t.Setenv("INBOOST_TEST_CRUSHER_MAX_FRAMES", "0")
	t.Setenv("INBOOST_TEST_CRUSHER_TAIL_LINES", "0")
	resCustom := toolCleanTestLog(raw)
	gotCustom := resCustom.Content[0].Text
	if strings.Contains(gotCustom, "**Call Stack (User Code):**") || strings.Contains(gotCustom, "--- Filtered output tail ---") {
		t.Fatalf("expected 0 max frames and 0 tail lines to omit those sections, got:\n%s", gotCustom)
	}

	t.Setenv("INBOOST_TEST_CRUSHER_ENABLED", "false")
	resDisabled := toolCleanTestLog(raw)
	if resDisabled.Content[0].Text != raw {
		t.Fatalf("expected INBOOST_TEST_CRUSHER_ENABLED=false to pass raw trace through untouched")
	}
}
