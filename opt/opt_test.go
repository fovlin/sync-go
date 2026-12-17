package opt

import (
	"os"
	"reflect"
	"testing"
)

func TestParserParsesShortAndLongOptions(t *testing.T) {
	parser := New()
	var output, name string
	var verbose bool
	parser.StringVar(&output, "o", "output", "out.bin")
	parser.StringVar(&name, "", "name", "")
	parser.BoolSwitch(&verbose, "v", "verbose")

	if err := parser.Parse([]string{"-v", "-o", "dist", "--name=demo", "a.txt", "b.txt"}); err != nil {
		t.Fatal(err)
	}
	if !verbose || output != "dist" || name != "demo" {
		t.Fatalf("verbose=%v output=%q name=%q", verbose, output, name)
	}
	if got := parser.Args(); !reflect.DeepEqual(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("args = %v", got)
	}
}

func TestParserKeepsOptionsAfterArguments(t *testing.T) {
	parser := New()
	var force bool
	parser.BoolSwitch(&force, "f", "force")

	if err := parser.Parse([]string{"file.txt", "--force"}); err != nil {
		t.Fatal(err)
	}
	if !force {
		t.Fatal("force was not set")
	}
	if got := parser.Args(); !reflect.DeepEqual(got, []string{"file.txt"}) {
		t.Fatalf("args = %v", got)
	}
}

func TestParsersShareNoState(t *testing.T) {
	first := New()
	second := New()
	var firstValue, secondValue string
	first.StringVar(&firstValue, "", "value", "first")
	second.StringVar(&secondValue, "", "value", "second")

	if err := first.Parse([]string{"--value", "one"}); err != nil {
		t.Fatal(err)
	}
	if err := second.Parse([]string{"--value", "two"}); err != nil {
		t.Fatal(err)
	}
	if firstValue != "one" || secondValue != "two" {
		t.Fatalf("first=%q second=%q", firstValue, secondValue)
	}
}

func TestParserCanBeReused(t *testing.T) {
	parser := New()
	var port string
	parser.StringVar(&port, "p", "port", "80")

	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--port", "8080"}, "8080"},
		{[]string{"--port=8081", "rest"}, "8081"},
	} {
		if err := parser.Parse(test.args); err != nil {
			t.Fatal(err)
		}
		if port != test.want {
			t.Fatalf("port = %q, want %q", port, test.want)
		}
	}
}

func TestParserReportsErrors(t *testing.T) {
	parser := New()
	var value string
	parser.StringVar(&value, "", "value", "")

	for _, args := range [][]string{
		{"--unknown"},
		{"-x"},
		{"--value"},
	} {
		if err := parser.Parse(args); err == nil {
			t.Fatalf("Parse(%v) succeeded", args)
		}
	}
}

func TestBoolFuncRunsAfterScan(t *testing.T) {
	parser := New()
	var called bool
	parser.BoolFunc("", "help", func() { called = true })
	if err := parser.Parse([]string{"--help"}); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("callback did not run")
	}
}

func TestParseLine(t *testing.T) {
	for _, test := range []struct {
		line string
		want []string
	}{
		{`create "my world" --version 1.21`, []string{"create", "my world", "--version", "1.21"}},
		{`new 'a b' c`, []string{"new", "a b", "c"}},
		{`run a\ b`, []string{"run", "a b"}},
		{"a\tb", []string{"a", "b"}},
		{``, nil},
	} {
		if got := ParseLine(test.line); !reflect.DeepEqual(got, test.want) {
			t.Fatalf("ParseLine(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestPackageLevelParseCanBeRepeated(t *testing.T) {
	original := os.Args
	defer func() { os.Args = original }()

	for _, want := range []string{"first", "second"} {
		var value string
		StringVar(&value, "", "value", "")
		if _, ok := Options["--value"]; !ok {
			t.Fatal("registration did not reach Options")
		}
		os.Args = []string{"app", "--value", want, "rest"}
		if err := Parse(); err != nil {
			t.Fatal(err)
		}
		if value != want {
			t.Fatalf("value = %q, want %q", value, want)
		}
		if got := Args(); !reflect.DeepEqual(got, []string{"rest"}) {
			t.Fatalf("args = %v", got)
		}
		if len(Options) != 0 {
			t.Fatalf("options were not cleared: %v", Options)
		}
		if !Seen("--value") {
			t.Fatal("seen options were lost")
		}
	}
}

func TestParserTracksSeenOptions(t *testing.T) {
	parser := New()
	var value string
	parser.StringVar(&value, "v", "value", "")
	if err := parser.Parse([]string{"--value", "x"}); err != nil {
		t.Fatal(err)
	}
	if !parser.Seen("--value") || parser.Seen("-v") {
		t.Fatal("seen options are wrong")
	}
	if err := parser.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if parser.Seen("--value") {
		t.Fatal("seen options were not reset")
	}
}

func TestParserStopsAtSeparator(t *testing.T) {
	parser := New()
	var force bool
	parser.BoolSwitch(&force, "", "force")
	if err := parser.Parse([]string{"a", "--", "--force", "b"}); err != nil {
		t.Fatal(err)
	}
	if force || parser.Seen("--force") {
		t.Fatal("option after the separator was parsed")
	}
	if want := []string{"a", "--force", "b"}; !reflect.DeepEqual(parser.Args(), want) {
		t.Fatalf("args = %v, want %v", parser.Args(), want)
	}
}

func TestSwitchAcceptsBooleanValue(t *testing.T) {
	parser := New()
	var enabled bool
	parser.BoolSwitch(&enabled, "", "enabled")
	if err := parser.Parse([]string{"--enabled=false"}); err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Fatal("false did not turn the switch off")
	}
	if err := parser.Parse([]string{"--enabled"}); err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Fatal("bare switch did not turn it on")
	}
	if err := parser.Parse([]string{"--enabled=maybe"}); err == nil {
		t.Fatal("invalid boolean was accepted")
	}
}

func TestTypedOptions(t *testing.T) {
	parser := New()
	var count int
	var ratio float64
	var workers uint
	parser.IntVar(&count, "", "count", 1)
	parser.Float64Var(&ratio, "", "ratio", 0.5)
	parser.UintVar(&workers, "", "workers", 4)

	if err := parser.Parse([]string{"--count", "7", "--ratio=2.5", "--workers", "8"}); err != nil {
		t.Fatal(err)
	}
	if count != 7 || ratio != 2.5 || workers != 8 {
		t.Fatalf("count=%d ratio=%v workers=%d", count, ratio, workers)
	}
	if !parser.Seen("--count") {
		t.Fatal("typed option was not recorded as seen")
	}

	other := New()
	other.IntVar(&count, "", "count", 9)
	if err := other.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if count != 9 {
		t.Fatalf("default was not applied: %d", count)
	}
}

func TestTypedOptionRejectsInvalidText(t *testing.T) {
	parser := New()
	var count int
	parser.IntVar(&count, "", "count", 1)
	err := parser.Parse([]string{"--count", "many"})
	if err == nil {
		t.Fatal("invalid int was accepted")
	}
	if count != 1 {
		t.Fatalf("value changed on error: %d", count)
	}
}

type recordingValue struct {
	text string
}

func (v *recordingValue) TakesValue() bool { return false }

func (v *recordingValue) Set(text string) error {
	v.text = text
	return nil
}

func TestSwitchReceivesTrue(t *testing.T) {
	parser := New()
	value := new(recordingValue)
	parser.register("--flag", value)
	if err := parser.Parse([]string{"--flag"}); err != nil {
		t.Fatal(err)
	}
	if value.text != "true" {
		t.Fatalf("switch text = %q, want true", value.text)
	}
}

func TestShortOptionsAttachValues(t *testing.T) {
	for _, args := range [][]string{
		{"-p8080"},
		{"-p", "8080"},
	} {
		parser := New()
		var port string
		parser.StringVar(&port, "p", "port", "80")
		if err := parser.Parse(args); err != nil {
			t.Fatalf("Parse(%v): %v", args, err)
		}
		if port != "8080" {
			t.Fatalf("Parse(%v) gave port %q", args, port)
		}
	}
}

func TestShortOptionsStopAtValueOption(t *testing.T) {
	parser := New()
	var first string
	var second bool
	parser.StringVar(&first, "a", "", "A")
	parser.BoolSwitch(&second, "b", "")
	if err := parser.Parse([]string{"-ab"}); err != nil {
		t.Fatal(err)
	}
	if first != "b" || second {
		t.Fatalf("first=%q second=%v", first, second)
	}
}
