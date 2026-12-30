package pyramidize

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The regression guard is shell, but what it decides is not cosmetic: it is the
// rule for when a number counts as evidence. These run it against recorded runs,
// so the maths is covered without an API call.
//
// No eval build tag on purpose — this must run in the normal suite.

// fakeRun writes one eval-run directory with the given averages.
func fakeRun(t *testing.T, dir, model string, det, judge float64) string {
	t.Helper()
	return fakeRunWith(t, dir, model, det, judge, "")
}

// fakeRunWith is fakeRun with a recorded prompt hash. An empty hash writes the
// field as null, which is what a pyramidize run still does.
func fakeRunWith(t *testing.T, dir, model string, det, judge float64, promptHash string) string {
	t.Helper()
	return fakeRunFull(t, dir, model, det, judge, promptHash, 0)
}

// fakeRunWithChecks is a run scored by a named version of the checks.
func fakeRunWithChecks(t *testing.T, dir, model string, det, judge float64, checksVersion int) string {
	t.Helper()
	return fakeRunFull(t, dir, model, det, judge, "", checksVersion)
}

// fakeRunWithSplit is a run that measured one half of a split suite.
func fakeRunWithSplit(t *testing.T, dir, model string, det, judge float64, split string) string {
	t.Helper()
	return fakeRunFull(t, dir, model, det, judge, "", 0, split)
}

// split is variadic so the three wrappers above stay as they are; an omitted
// split is a run that did not record one, which reads as "all".
func fakeRunFull(t *testing.T, dir, model string, det, judge float64, promptHash string, checksVersion int, split ...string) string {
	t.Helper()
	return fakeRunEdited(t, dir, model, det, judge, func(summary map[string]any) {
		if promptHash != "" {
			summary["promptHash"] = promptHash
		}
		if checksVersion > 0 {
			summary["checksVersion"] = checksVersion
		}
		if len(split) > 0 && split[0] != "" {
			summary["split"] = split[0]
		}
	})
}

// fakeRunCLI is a run as the Claude Code era writes it: pipeline and judge
// through the CLI, the judge's temperature null, and the resolved IDs recorded.
func fakeRunCLI(t *testing.T, dir, alias, resolved string, det, judge float64) string {
	t.Helper()
	return fakeRunCLIWith(t, dir, alias, resolved, det, judge, "on", "2.1.289")
}

// fakeRunCLIWith is fakeRunCLI with a chosen thinking setting and CLI version.
func fakeRunCLIWith(t *testing.T, dir, alias, resolved string, det, judge float64, thinking, cliVersion string) string {
	t.Helper()
	return fakeRunEdited(t, dir, alias, det, judge, func(summary map[string]any) {
		summary["provider"] = "claude-code"
		summary["resolvedModel"] = resolved
		summary["thinking"] = thinking
		summary["claudeCodeVersion"] = cliVersion
		summary["judge"] = map[string]any{
			"provider":        "claude-code",
			"model":           "claude-sonnet-4-5-20250929",
			"temperature":     nil,
			"temperatureNote": "not pinned",
			"resolvedModel":   "claude-sonnet-4-5-20250929",
		}
	})
}

// fakeRunEdited writes an API-era run and lets edit change its summary first.
func fakeRunEdited(t *testing.T, dir, model string, det, judge float64, edit func(map[string]any)) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	summary := map[string]any{
		"timestamp":         filepath.Base(dir),
		"gitSHA":            "abc1234",
		"provider":          "claude",
		"model":             model,
		"promptVariant":     2,
		"judge":             map[string]any{"provider": "claude", "model": "claude-sonnet-4-5-20250929", "temperature": 0},
		"schemaEnforcement": false,
		"qualityThreshold":  0.65,
		"sampleCount":       2,
		"avgDeterministic":  det,
		"avgJudge":          judge,
		"judgeCount":        2,
	}
	if edit != nil {
		edit(summary)
	}
	data, _ := json.MarshalIndent(summary, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	// allPassed drives samplesPassing; sample-a passes, sample-b does not, so a
	// count of exactly 1 is the only right answer.
	lines := fmt.Sprintf(
		`{"name":"sample-a","deterministic":{"overallScore":%.2f,"allPassed":true},"judge":{"overall":%.2f}}`+"\n"+
			`{"name":"sample-b","deterministic":{"overallScore":%.2f,"allPassed":false},"judge":{"overall":%.2f}}`+"\n",
		det, judge, det, judge)
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func aggregate(t *testing.T, args ...string) (map[string]any, int) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "..", "scripts", "eval-aggregate.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// A .sh file exists on Windows and jq.exe is a common install, so the
		// guards below both pass there — and exec then fails with something
		// that is not an ExitError, which used to be a hard failure.
		t.Skip("the aggregate script is bash; Windows runs it in CI on Linux")
	}
	if _, err := os.Stat(script); err != nil {
		t.Skipf("aggregate script not found: %v", err)
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}

	cmd := exec.Command(script, args...)
	out, err := cmd.Output()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("running %s: %v", script, err)
	}
	var parsed map[string]any
	if len(out) > 0 {
		if err := json.Unmarshal(out, &parsed); err != nil {
			t.Fatalf("output is not JSON: %v\n%s", err, out)
		}
	}
	return parsed, code
}

// TestTheSpreadIsTheNoiseFloor: three runs of the same commit differ, and the
// distance between the best and the worst is what a later delta has to beat.
func TestTheSpreadIsTheNoiseFloor(t *testing.T) {
	root := t.TempDir()
	runs := []string{
		fakeRun(t, filepath.Join(root, "r1"), "claude-sonnet-4-6", 0.80, 0.88),
		fakeRun(t, filepath.Join(root, "r2"), "claude-sonnet-4-6", 0.76, 0.90),
		fakeRun(t, filepath.Join(root, "r3"), "claude-sonnet-4-6", 0.78, 0.86),
	}

	got, code := aggregate(t, runs...)
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got["runCount"].(float64) != 3 {
		t.Errorf("runCount = %v, want 3", got["runCount"])
	}
	if consistent, _ := got["configConsistent"].(bool); !consistent {
		t.Error("three identical configurations were reported as inconsistent")
	}
	det := got["deterministic"].(map[string]any)
	if det["mean"].(float64) != 0.78 {
		t.Errorf("mean = %v, want 0.78", det["mean"])
	}
	if det["spread"].(float64) != 0.04 {
		t.Errorf("spread = %v, want 0.04 (0.80 - 0.76)", det["spread"])
	}
}

// TestARegressionIsAnAbsenceOfOverlap: three runs of the new code all scoring
// below every run of the baseline is a difference the old code never produced.
//
// Comparing the new mean against the baseline's spread would miss exactly this:
// a tight cluster 0.023 below the baseline mean sits "inside the noise floor"
// by that test, while none of its runs overlaps the baseline's range at all.
func TestARegressionIsAnAbsenceOfOverlap(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)

	now := []string{
		fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.7520, 0.88),
		fakeRun(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.7525, 0.88),
		fakeRun(t, filepath.Join(root, "n3"), "claude-sonnet-4-6", 0.7530, 0.88),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if v, _ := got["verdict"].(string); !strings.HasPrefix(v, "regression") {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestAWideSpreadIsNotARegression: a new set that scatters across the
// baseline's range says nothing, however far its mean has moved. Testing a mean
// against someone else's spread would call this a regression.
func TestAWideSpreadIsNotARegression(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)

	now := []string{
		fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.70, 0.88),
		fakeRun(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.78, 0.88),
		fakeRun(t, filepath.Join(root, "n3"), "claude-sonnet-4-6", 0.86, 0.88),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code != 0 {
		t.Errorf("exit = %d, want 0 — these runs overlap the baseline", code)
	}
	if got["verdict"] != "inconclusive: the ranges overlap" {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestOneRunEarnsNoVerdict: a single run has no range, so there is nothing to
// compare. Handing back a confident answer here is the mistake the whole
// baseline machinery exists to prevent.
func TestOneRunEarnsNoVerdict(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)

	now := fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.50, 0.50)
	got, code := aggregate(t, "--compare", base, now)

	if code != 0 {
		t.Errorf("exit = %d, want 0 — an indicative answer is not a failure", code)
	}
	if v, _ := got["verdict"].(string); !strings.HasPrefix(v, "indicative only") {
		t.Errorf("verdict = %v, want an indicative one even though the drop is huge", got["verdict"])
	}
}

// TestAnImprovementIsNamedRatherThanDismissed: reporting a real gain as noise
// teaches people to ignore the tool.
func TestAnImprovementIsNamedRatherThanDismissed(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)

	now := []string{
		fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.95, 0.95),
		fakeRun(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.96, 0.96),
		fakeRun(t, filepath.Join(root, "n3"), "claude-sonnet-4-6", 0.97, 0.97),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code != 0 {
		t.Errorf("exit = %d, want 0 — going up is not a failure", code)
	}
	if v, _ := got["verdict"].(string); !strings.HasPrefix(v, "improvement") {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestMixedConfigurationsAreRefusedRatherThanAveraged: averaging a Sonnet run
// with a Haiku run produces a number describing neither — and it used to slip
// past the model guard, because the guard only read run one's configuration.
func TestMixedConfigurationsAreRefusedRatherThanAveraged(t *testing.T) {
	root := t.TempDir()
	mixed := []string{
		fakeRun(t, filepath.Join(root, "a"), "claude-sonnet-4-6", 0.80, 0.88),
		fakeRun(t, filepath.Join(root, "b"), "claude-haiku-4-5-20251001", 0.40, 0.50),
	}

	_, code := aggregate(t, mixed...)
	if code != 2 {
		t.Errorf("exit = %d, want 2 — these runs measured different things", code)
	}
}

// TestADifferentModelIsNotAComparison: two models are two measurements, and
// subtracting one from the other is meaningless however tempting the number is.
func TestADifferentModelIsNotAComparison(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)

	now := []string{
		fakeRun(t, filepath.Join(root, "n1"), "claude-opus-4-6", 0.60, 0.70),
		fakeRun(t, filepath.Join(root, "n2"), "claude-opus-4-6", 0.61, 0.71),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if got["verdict"] != "not comparable: different configuration" {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestTheSameRunTwiceIsRefused: it would report three runs with a spread of
// zero, which is the most misleading document this script can produce.
func TestTheSameRunTwiceIsRefused(t *testing.T) {
	root := t.TempDir()
	one := fakeRun(t, filepath.Join(root, "one"), "claude-sonnet-4-6", 0.80, 0.88)

	if _, code := aggregate(t, one, one); code != 3 {
		t.Errorf("exit = %d, want 3", code)
	}
}

// TestAnUnusableBaselineIsRefused: an empty or truncated file reaches jq as
// null and comes back as a confident-looking regression.
func TestAnUnusableBaselineIsRefused(t *testing.T) {
	root := t.TempDir()
	empty := filepath.Join(root, "empty.json")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	now := fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.80, 0.88)

	if _, code := aggregate(t, "--compare", empty, now); code != 3 {
		t.Errorf("exit = %d, want 3", code)
	}
}

// TestThePassCountIsRecorded: quality-status.md warns that the pass count moves
// by two on identical code, and nothing used to compute it, so the warning
// could not be checked.
func TestThePassCountIsRecorded(t *testing.T) {
	root := t.TempDir()
	runs := []string{
		fakeRun(t, filepath.Join(root, "r1"), "claude-sonnet-4-6", 0.80, 0.88),
		fakeRun(t, filepath.Join(root, "r2"), "claude-sonnet-4-6", 0.76, 0.90),
	}
	got, code := aggregate(t, runs...)
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	passing, ok := got["samplesPassing"].(map[string]any)
	if !ok {
		t.Fatal("no samplesPassing in the aggregate")
	}
	// One of the two samples passes in every fake run.
	for _, field := range []string{"mean", "min", "max"} {
		if passing[field] != float64(1) {
			t.Errorf("samplesPassing.%s = %v, want 1", field, passing[field])
		}
	}
	if passing["spread"] != float64(0) {
		t.Errorf("samplesPassing.spread = %v, want 0", passing["spread"])
	}
}

// writeBaseline records three runs spreading 0.04 on the deterministic score.
func writeBaseline(t *testing.T, root, out string) {
	t.Helper()
	runs := []string{
		fakeRun(t, filepath.Join(root, "b1"), "claude-sonnet-4-6", 0.80, 0.88),
		fakeRun(t, filepath.Join(root, "b2"), "claude-sonnet-4-6", 0.76, 0.90),
		fakeRun(t, filepath.Join(root, "b3"), "claude-sonnet-4-6", 0.78, 0.86),
	}
	doc, code := aggregate(t, runs...)
	if code != 0 {
		t.Fatalf("building the baseline exited %d", code)
	}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestARunRecordedBeforeTheSuiteFieldStillKeys: summary.json gained `suite` when
// the Fix suite arrived, then `checksVersion`, then `split`. Runs recorded
// before those have none of them, and the key has to name them anyway — as
// `pyramidize`, which is what they were, checks version 1, which is what scored
// them, and `all`, because nothing was held back from them.
func TestARunRecordedBeforeTheSuiteFieldStillKeys(t *testing.T) {
	root := t.TempDir()
	runs := []string{
		fakeRun(t, filepath.Join(root, "r1"), "claude-sonnet-4-6", 0.80, 0.88),
		fakeRun(t, filepath.Join(root, "r2"), "claude-sonnet-4-6", 0.76, 0.90),
	}
	got, code := aggregate(t, runs...)
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	const want = "pyramidize|claude|claude-sonnet-4-6|claude|claude-sonnet-4-5-20250929|2|false|0.65|2|1|all|0|n/a|unrecorded"
	if got["configKey"] != want {
		t.Errorf("configKey = %v\nwant       %v", got["configKey"], want)
	}
}

// TestAnOldBaselineIsStillComparable: the three pyramidize baselines in
// test-data were written when the key had eight fields. Adding `suite` and
// `promptHash` to it made every one of them "not comparable" against anything
// measured afterwards — which would have thrown away the only recorded history
// this project has, for a key format change that says nothing about the runs.
func TestAnOldBaselineIsStillComparable(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)
	downgradeKey(t, base)

	now := []string{
		fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88),
		fakeRun(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code == 2 {
		t.Fatalf("exit = 2: %v", got["verdict"])
	}
	if v, _ := got["verdict"].(string); strings.HasPrefix(v, "not comparable") {
		t.Errorf("verdict = %v", v)
	}
	// And the comparison must report the upgraded key, not the stored one: a
	// reader comparing the two `config` lines should see the same string on
	// both sides when the configuration really is the same.
	baseline := got["baseline"].(map[string]any)
	if baseline["config"] != got["now"].(map[string]any)["config"] {
		t.Errorf("baseline config %v != now config %v", baseline["config"], got["now"].(map[string]any)["config"])
	}
}

// downgradeKey rewrites a baseline the way the script wrote them before `suite`
// and `promptHash` joined the key: eight fields, and a config block with
// neither of the two new names in it.
func downgradeKey(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(doc["configKey"].(string), "|")
	if len(parts) != 14 {
		t.Fatalf("configKey has %d fields, expected the current 14: %v", len(parts), doc["configKey"])
	}
	doc["configKey"] = strings.Join(parts[1:len(parts)-5], "|")
	cfg := doc["config"].(map[string]any)
	delete(cfg, "suite")
	delete(cfg, "promptHash")
	delete(cfg, "checksVersion")
	delete(cfg, "split")
	delete(cfg, "judgePromptHash")

	out, _ := json.Marshal(doc)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAPromptChangeIsReportedNotRefused: the hash was in configKey for one
// revision, which made every prompt change read "not comparable" — the suite
// refusing the only comparison it exists to make. It belongs next to the
// verdict, where it tells the reader what else moved.
func TestAPromptChangeIsReportedNotRefused(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)
	setPromptHash(t, base, "aaaa1111")

	now := []string{
		fakeRunWith(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88, "bbbb2222"),
		fakeRunWith(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89, "bbbb2222"),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code == 2 {
		t.Fatalf("a prompt change was refused as a different configuration: %v", got["verdict"])
	}
	hash, ok := got["promptHash"].(map[string]any)
	if !ok {
		t.Fatal("the comparison does not report the prompt hash")
	}
	if hash["changed"] != true {
		t.Errorf("promptHash.changed = %v, want true (%v -> %v)", hash["changed"], hash["baseline"], hash["now"])
	}
}

// setPromptHash rewrites a baseline's recorded prompt hash.
func setPromptHash(t *testing.T, path, hash string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["config"].(map[string]any)["promptHash"] = hash
	out, _ := json.Marshal(doc)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAChangedInstrumentIsNotComparable: the checks themselves are part of the
// measurement. When a round of review changed what the Fix suite's checks
// accept, the recorded baseline kept a configKey that said "same configuration"
// — so the next comparison would have reported the instrument's move as the
// model's, in the exact voice of a regression.
func TestAChangedInstrumentIsNotComparable(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base) // checks version 1, by omission

	now := []string{
		fakeRunWithChecks(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88, 2),
		fakeRunWithChecks(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89, 2),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code != 2 {
		t.Errorf("exit = %d, want 2 — these runs were scored by different checks", code)
	}
	if got["verdict"] != "not comparable: different configuration" {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestTheTwoHalvesAreNotComparable: the Fix samples are split into a tuning half
// and a held-out half, and the whole point is that a number from one is not a
// number from the other. Ten samples against fifteen is a different measurement
// however similar the score looks, and comparing them is the mistake the split
// exists to prevent.
func TestTheTwoHalvesAreNotComparable(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base) // no split recorded, so it keys as "all"

	now := []string{
		fakeRunWithSplit(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88, "tune"),
		fakeRunWithSplit(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89, "tune"),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)

	if code != 2 {
		t.Errorf("exit = %d, want 2 — a tune-half run is not comparable with an all-samples baseline", code)
	}
	if got["verdict"] != "not comparable: different configuration" {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestTheKeyNamesTheResolvedModel: a CLI run asks for "sonnet" and the key must
// carry what answered, not the alias — and the aggregate's config must keep
// both, plus the judge's honest null temperature. A run from before the judge
// set wrote a single "judge"; the aggregate lists it as a set of one.
func TestTheKeyNamesTheResolvedModel(t *testing.T) {
	root := t.TempDir()
	runs := []string{
		fakeRunCLI(t, filepath.Join(root, "r1"), "sonnet", "claude-sonnet-4-6", 0.80, 0.88),
		fakeRunCLI(t, filepath.Join(root, "r2"), "sonnet", "claude-sonnet-4-6", 0.76, 0.90),
	}
	got, code := aggregate(t, runs...)
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	const want = "pyramidize|claude-code|claude-sonnet-4-6|claude-code|claude-sonnet-4-5-20250929|2|false|0.65|2|1|all|null|on|unrecorded"
	if got["configKey"] != want {
		t.Errorf("configKey = %v\nwant       %v", got["configKey"], want)
	}
	cfg := got["config"].(map[string]any)
	if cfg["model"] != "sonnet" || cfg["resolvedModel"] != "claude-sonnet-4-6" {
		t.Errorf("config model/resolvedModel = %v/%v, want sonnet/claude-sonnet-4-6", cfg["model"], cfg["resolvedModel"])
	}
	judges, _ := cfg["judges"].([]any)
	if len(judges) != 1 {
		t.Fatalf("config.judges = %v, want the run's one judge", cfg["judges"])
	}
	judge := judges[0].(map[string]any)
	if v, ok := judge["temperature"]; !ok || v != nil {
		t.Errorf("judge.temperature = %v (present=%v), want null", v, ok)
	}
	if judge["resolvedModel"] != "claude-sonnet-4-5-20250929" {
		t.Errorf("judge.resolvedModel = %v", judge["resolvedModel"])
	}
}

// TestASilentGenerationChangeIsNotComparable: same alias, same everything — but
// the provider moved "sonnet" to a new model. That is not a prompt effect, and
// the comparison must say so rather than hand down a verdict.
func TestASilentGenerationChangeIsNotComparable(t *testing.T) {
	root := t.TempDir()
	baseRuns := []string{
		fakeRunCLI(t, filepath.Join(root, "b1"), "sonnet", "claude-sonnet-4-6", 0.80, 0.88),
		fakeRunCLI(t, filepath.Join(root, "b2"), "sonnet", "claude-sonnet-4-6", 0.76, 0.90),
	}
	doc, code := aggregate(t, baseRuns...)
	if code != 0 {
		t.Fatalf("building the baseline exited %d", code)
	}
	base := filepath.Join(root, "baseline.json")
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(base, data, 0o644); err != nil {
		t.Fatal(err)
	}

	now := []string{
		fakeRunCLI(t, filepath.Join(root, "n1"), "sonnet", "claude-sonnet-5-0", 0.79, 0.88),
		fakeRunCLI(t, filepath.Join(root, "n2"), "sonnet", "claude-sonnet-5-0", 0.77, 0.89),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)
	if code != 2 {
		t.Errorf("exit = %d, want 2 — the alias resolved to a different model", code)
	}
	if got["verdict"] != "not comparable: different configuration" {
		t.Errorf("verdict = %v", got["verdict"])
	}
}

// TestRunsThatStraddleAGenerationDoNotAverage: three runs whose alias resolved
// to two different models measured two different things, and their mean
// describes neither.
func TestRunsThatStraddleAGenerationDoNotAverage(t *testing.T) {
	root := t.TempDir()
	_, code := aggregate(t,
		fakeRunCLI(t, filepath.Join(root, "r1"), "sonnet", "claude-sonnet-4-6", 0.80, 0.88),
		fakeRunCLI(t, filepath.Join(root, "r2"), "sonnet", "claude-sonnet-5-0", 0.76, 0.90),
	)
	if code != 2 {
		t.Errorf("exit = %d, want 2 — runs on two models must not be averaged", code)
	}
}

// TestTheAPIJudgeAndTheCLIJudgeNeverCompare: the API-era baselines were judged
// at a pinned temperature 0, the CLI cannot pin one. Even with the pipeline,
// model and judge model identical, the two are different instruments.
func TestTheAPIJudgeAndTheCLIJudgeNeverCompare(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base) // API era: claude judge at temperature 0

	// Same provider names as the API era on purpose: only the judge's
	// temperature differs, and that alone must keep them apart.
	now := []string{
		fakeRunEdited(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88, func(s map[string]any) {
			s["judge"] = map[string]any{"provider": "claude", "model": "claude-sonnet-4-5-20250929", "temperature": nil}
		}),
		fakeRunEdited(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89, func(s map[string]any) {
			s["judge"] = map[string]any{"provider": "claude", "model": "claude-sonnet-4-5-20250929", "temperature": nil}
		}),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)
	if code != 2 {
		t.Errorf("exit = %d, want 2 — an unpinned judge is not the pinned one", code)
	}
	if got["verdict"] != "not comparable: different configuration" {
		t.Errorf("verdict = %v", got["verdict"])
	}

	// And the realistic case: an API-era baseline against a CLI-era run.
	cli := []string{
		fakeRunCLI(t, filepath.Join(root, "c1"), "sonnet", "claude-sonnet-4-6", 0.79, 0.88),
		fakeRunCLI(t, filepath.Join(root, "c2"), "sonnet", "claude-sonnet-4-6", 0.77, 0.89),
	}
	if _, code := aggregate(t, append([]string{"--compare", base}, cli...)...); code != 2 {
		t.Errorf("API-era baseline vs CLI-era runs: exit = %d, want 2", code)
	}
}

// TestAnElevenFieldKeyUpgradesToAPinnedJudge: baselines stored as a bare
// string before the temperature field joined the key were all judged at 0.
func TestAnElevenFieldKeyUpgradesToAPinnedJudge(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)

	data, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(doc["configKey"].(string), "|")
	doc["configKey"] = strings.Join(parts[:11], "|")
	// Without a config object, baselineKey has only the stored string to go on
	// — which is the path under test.
	delete(doc, "config")
	out, _ := json.Marshal(doc)
	if err := os.WriteFile(base, out, 0o644); err != nil {
		t.Fatal(err)
	}

	now := []string{
		fakeRun(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88),
		fakeRun(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89),
	}
	got, code := aggregate(t, append([]string{"--compare", base}, now...)...)
	// 0, not merely "not 2": a jq error exits 5 and must not pass as an upgrade.
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — an eleven-field API-era key should upgrade: %v", code, got["verdict"])
	}
}

// TestAJudgeTemperatureWrittenAsAFloatKeysAsZero: jq 1.7 keeps number literals
// as written, so 0.0 would otherwise key as "0.0" and refuse a pinned judge.
func TestAJudgeTemperatureWrittenAsAFloatKeysAsZero(t *testing.T) {
	root := t.TempDir()
	dir := fakeRun(t, filepath.Join(root, "r1"), "claude-sonnet-4-6", 0.80, 0.88)
	path := filepath.Join(dir, "summary.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), `"temperature": 0`, `"temperature": 0.0`, 1))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, code := aggregate(t, dir, fakeRun(t, filepath.Join(root, "r2"), "claude-sonnet-4-6", 0.76, 0.90))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — 0.0 and 0 are the same pin", code)
	}
	if key, _ := got["configKey"].(string); !strings.HasSuffix(key, "|0|n/a|unrecorded") {
		t.Errorf("configKey = %v, want the judge temperature to key as 0", key)
	}
}

// TestThinkingIsPartOfTheInstrument: the same CLI, model and prompt with
// thinking on and off produced different numbers, so the two must not compare.
func TestThinkingIsPartOfTheInstrument(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	doc, code := aggregate(t,
		fakeRunCLIWith(t, filepath.Join(root, "b1"), "haiku", "claude-haiku-4-5-20251001", 0.92, 0.85, "on", "2.1.289"),
		fakeRunCLIWith(t, filepath.Join(root, "b2"), "haiku", "claude-haiku-4-5-20251001", 0.93, 0.86, "on", "2.1.289"))
	if code != 0 {
		t.Fatalf("baseline exit = %d", code)
	}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(base, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, code := aggregate(t, "--compare", base,
		fakeRunCLIWith(t, filepath.Join(root, "n1"), "haiku", "claude-haiku-4-5-20251001", 0.95, 0.93, "off", "2.1.289"),
		fakeRunCLIWith(t, filepath.Join(root, "n2"), "haiku", "claude-haiku-4-5-20251001", 0.96, 0.94, "off", "2.1.289"))
	if code != 2 || got["verdict"] != "not comparable: different configuration" {
		t.Errorf("thinking on vs off: exit %d, verdict %v — want not comparable", code, got["verdict"])
	}
}

// TestACLIUpgradeIsReportedNotKeyed: the CLI auto-updates, so a version in
// the key would make every baseline incomparable within days. Runs across an
// upgrade aggregate, the baseline lists every version it saw, and a comparison
// names the change next to the verdict — like a prompt change.
func TestACLIUpgradeIsReportedNotKeyed(t *testing.T) {
	root := t.TempDir()
	doc, code := aggregate(t,
		fakeRunCLIWith(t, filepath.Join(root, "r1"), "haiku", "claude-haiku-4-5-20251001", 0.92, 0.85, "off", "2.1.289"),
		fakeRunCLIWith(t, filepath.Join(root, "r2"), "haiku", "claude-haiku-4-5-20251001", 0.93, 0.86, "off", "2.1.290"))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — a CLI upgrade is not a configuration change", code)
	}
	if v := doc["config"].(map[string]any)["claudeCodeVersion"]; v != "2.1.289,2.1.290" {
		t.Errorf("config.claudeCodeVersion = %v, want both versions", v)
	}
	base := filepath.Join(root, "baseline.json")
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(base, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, code := aggregate(t, "--compare", base,
		fakeRunCLIWith(t, filepath.Join(root, "n1"), "haiku", "claude-haiku-4-5-20251001", 0.92, 0.85, "off", "2.1.296"),
		fakeRunCLIWith(t, filepath.Join(root, "n2"), "haiku", "claude-haiku-4-5-20251001", 0.93, 0.86, "off", "2.1.296"))
	if code == 2 {
		t.Fatalf("a CLI upgrade was refused: %v", got["verdict"])
	}
	if cv, _ := got["claudeCodeVersion"].(map[string]any); cv == nil || cv["changed"] != true {
		t.Errorf("claudeCodeVersion = %v, want the change reported", got["claudeCodeVersion"])
	}
}

// TestAFirstGenerationCLIBaselineIsUnrecordedNotNone: the first CLI baselines
// carry neither thinking nor version. They key as "unrecorded", so they stay
// apart from new CLI runs without pretending no CLI was involved.
func TestAFirstGenerationCLIBaselineIsUnrecordedNotNone(t *testing.T) {
	root := t.TempDir()
	strip := func(s map[string]any) {
		delete(s, "thinking")
		delete(s, "claudeCodeVersion")
	}
	dir1 := fakeRunCLI(t, filepath.Join(root, "r1"), "sonnet", "claude-sonnet-5-5", 0.88, 0.77)
	dir2 := fakeRunCLI(t, filepath.Join(root, "r2"), "sonnet", "claude-sonnet-5-5", 0.87, 0.76)
	for _, dir := range []string{dir1, dir2} {
		path := filepath.Join(dir, "summary.json")
		data, _ := os.ReadFile(path)
		var s map[string]any
		_ = json.Unmarshal(data, &s)
		strip(s)
		data, _ = json.Marshal(s)
		_ = os.WriteFile(path, data, 0o644)
	}
	got, code := aggregate(t, dir1, dir2)
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	// Thinking is the thirteenth field; the fourteenth, the judge prompt hash,
	// reads "unrecorded" for these runs too and must not pass for it.
	key, _ := got["configKey"].(string)
	if parts := strings.Split(key, "|"); len(parts) != 14 || parts[12] != "unrecorded" {
		t.Errorf("configKey = %v, want unrecorded thinking", key)
	}
}

// TestAPipelineFailureIsNotBlamedOnTheJudge: a sample the pipeline never
// produced has no judge score either; the reason must name the pipeline.
func TestAPipelineFailureIsNotBlamedOnTheJudge(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "baseline.json")
	writeBaseline(t, root, base)
	failed := func(s map[string]any) {
		s["scoredCount"] = 1
		s["judgeCount"] = 1
	}
	got, code := aggregate(t, "--compare", base,
		fakeRunEdited(t, filepath.Join(root, "n1"), "claude-sonnet-4-6", 0.79, 0.88, failed),
		fakeRunEdited(t, filepath.Join(root, "n2"), "claude-sonnet-4-6", 0.77, 0.89, failed))
	if code != 2 || got["verdict"] != "not comparable: a run failed to score every sample" {
		t.Errorf("exit %d, verdict %v — want the pipeline named", code, got["verdict"])
	}
}

// TestTheOutputLimitIsReportedNotKeyed: a limit of 4096 zeroed samples that
// 16000 does not (#96). The gain is real, but it is the limit's, so the reader
// has to see it next to the verdict. null means that no limit was sent, which
// is not the same as a run that did not record it.
func TestTheOutputLimitIsReportedNotKeyed(t *testing.T) {
	root := t.TempDir()
	run := func(name string, limit any) string {
		return fakeRunEdited(t, filepath.Join(root, name), "claude-sonnet-4-6", 0.80, 0.88, func(s map[string]any) {
			if limit != "absent" {
				s["maxTokens"] = limit
			}
		})
	}
	limitOf := func(doc map[string]any) any { return doc["config"].(map[string]any)["maxTokens"] }

	base := filepath.Join(root, "baseline.json")
	doc, code := aggregate(t, run("b1", 4096), run("b2", 4096))
	if code != 0 || limitOf(doc) != float64(4096) {
		t.Fatalf("exit = %d, config.maxTokens = %v, want 4096", code, limitOf(doc))
	}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(base, data, 0o644); err != nil {
		t.Fatal(err)
	}

	got, code := aggregate(t, "--compare", base, run("n1", 16000), run("n2", 16000))
	if code == 2 {
		t.Fatalf("another output limit was refused: %v", got["verdict"])
	}
	if m, _ := got["maxTokens"].(map[string]any); m == nil || m["baseline"] != float64(4096) || m["now"] != float64(16000) || m["changed"] != true {
		t.Errorf("maxTokens = %v, want the change from 4096 to 16000", got["maxTokens"])
	}

	if doc, _ := aggregate(t, run("none1", nil), run("none2", nil)); limitOf(doc) != nil {
		t.Errorf("config.maxTokens = %v, want null where no limit was sent", limitOf(doc))
	}
	if doc, _ := aggregate(t, run("old1", "absent"), run("old2", "absent")); limitOf(doc) != "unrecorded" {
		t.Errorf("config.maxTokens = %v, want unrecorded", limitOf(doc))
	}
	if doc, _ := aggregate(t, run("mix1", 4096), run("mix2", 16000)); fmt.Sprint(limitOf(doc)) != "[4096 16000]" {
		t.Errorf("config.maxTokens = %v, want both limits", limitOf(doc))
	}

	// A baseline written before the field existed says so.
	delete(doc["config"].(map[string]any), "maxTokens")
	data, _ = json.Marshal(doc)
	if err := os.WriteFile(base, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ = aggregate(t, "--compare", base, run("n3", 16000), run("n4", 16000))
	if m, _ := got["maxTokens"].(map[string]any); m == nil || m["baseline"] != "unrecorded" {
		t.Errorf("maxTokens = %v, want an unrecorded baseline", got["maxTokens"])
	}
}
