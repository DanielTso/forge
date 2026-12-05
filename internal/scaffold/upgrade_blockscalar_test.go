package scaffold

import (
	"strings"
	"testing"
)

// runUpgradeWorkflow runs upgradeWorkflow with forge's real action and tool pins.
func runUpgradeWorkflow(t *testing.T, body string) (string, []ActionChange, []string) {
	t.Helper()
	pins, err := ActionPins()
	if err != nil {
		t.Fatal(err)
	}
	tools, err := ToolPins()
	if err != nil {
		t.Fatal(err)
	}
	out, changes, advice := upgradeWorkflow("ci.yml", []byte(body), pins, tools)
	return string(out), changes, advice
}

func TestUpgradeSkipsBlockScalars(t *testing.T) {
	// Every body here holds text inside a block scalar that looks like a pin. Nothing may change.
	headers := map[string]string{
		"literal":     "run: |",
		"strip":       "run: |-",
		"keep folded": "run: >+",
		"indicator":   "run: |2",
		"comment":     "run: | # note",
		"folded":      "run: >-",
	}
	for name, header := range headers {
		t.Run(name, func(t *testing.T) {
			body := "jobs:\n  t:\n    steps:\n      - " + header + "\n" +
				"          cat <<EOF > wf.yml\n" +
				"          - uses: actions/setup-go@v3\n" +
				"\n" +
				"            go-version: 1.20\n" +
				"          EOF\n"
			out, changes, advice := runUpgradeWorkflow(t, body)
			if out != body || len(changes) != 0 || len(advice) != 0 {
				t.Errorf("want no change; got changes=%+v advice=%v\n%s", changes, advice, out)
			}
		})
	}
}

func TestUpgradeSkipsBareDashBlockScalarAndCRLF(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		body := strings.ReplaceAll("jobs:\n  t:\n    steps:\n      - |\n        - uses: actions/checkout@v3\n        go-version: 1.20\n", "\n", nl)
		out, changes, advice := runUpgradeWorkflow(t, body)
		if out != body || len(changes) != 0 || len(advice) != 0 {
			t.Errorf("newline %q: want no change; got changes=%+v advice=%v", nl, changes, advice)
		}
	}
}

func TestUpgradeBlockScalarDoesNotShieldRealPins(t *testing.T) {
	body := `jobs:
  t:
    steps:
      - uses: denoland/setup-deno@v2
        env:
          X: |
            deno-version: 1.0.0
        with:
          deno-version: 2.1.0
      - name: Show
        run: |
          echo hi
          - uses: actions/checkout@v3
      - uses: actions/checkout@v3
      - name: >-
          a folded name
        uses: actions/setup-node@v3
`
	want := `jobs:
  t:
    steps:
      - uses: denoland/setup-deno@v2
        env:
          X: |
            deno-version: 1.0.0
        with:
          deno-version: 2.9.8
      - name: Show
        run: |
          echo hi
          - uses: actions/checkout@v3
      - uses: actions/checkout@v7
      - name: >-
          a folded name
        uses: actions/setup-node@v7
`
	out, changes, _ := runUpgradeWorkflow(t, body)
	if out != want {
		t.Errorf("unexpected output:\n%s\nwant:\n%s", out, want)
	}
	if len(changes) != 3 {
		t.Errorf("want 3 changes (deno-version, checkout, setup-node), got %+v", changes)
	}
}

func TestUpgradeNotBlockScalarHeaders(t *testing.T) {
	body := `jobs:
  t:
    steps:
      - run: echo a | grep b
      - name: "a | b"
        uses: actions/checkout@v3
      - run: echo x >
      - uses: actions/setup-node@v3
`
	out, changes, _ := runUpgradeWorkflow(t, body)
	if len(changes) != 2 || strings.Contains(out, "@v3") {
		t.Errorf("want both v3 pins upgraded; got changes=%+v\n%s", changes, out)
	}
}
