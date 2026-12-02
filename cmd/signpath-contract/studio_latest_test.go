package main

import (
	"gopkg.in/yaml.v3"
	"strings"
	"testing"
)

func stepNamed(t *testing.T, job *yaml.Node, name string) *yaml.Node {
	t.Helper()
	steps := mappingValue(job, "steps")
	for _, step := range steps.Content {
		if mappingScalar(step, "name") == name {
			return step
		}
	}
	t.Fatalf("no step %q", name)
	return nil
}

func TestStudioReleaseDecidesLatestFromTheFlagsScript(t *testing.T) {
	root := parseWorkflowFile(t, "../../.github/workflows/build-release-windows.yml")
	publish := mappingValue(jobsOf(t, root), "publish")
	step := stepNamed(t, publish, "Publish GitHub release")
	run := mappingScalar(step, "run")
	env := mappingValue(step, "env")
	if got := mappingScalar(env, "CANDIDATE"); got != "${{ needs.resolve.outputs.candidate }}" {
		t.Fatalf("CANDIDATE = %q, want the resolve job's grammar-derived output", got)
	}
	if !strings.Contains(run, `scripts/studio-release-flags.sh "$TAG" "$CANDIDATE"`) {
		t.Fatal("the release flags do not come from scripts/studio-release-flags.sh")
	}
	for _, flag := range []string{"--prerelease", "--latest"} {
		if strings.Contains(run, flag) {
			t.Errorf("the publish step spells %s itself; the decision belongs to the flags script", flag)
		}
	}
	if strings.Contains(run, "gh release edit") && strings.Contains(run[strings.Index(run, "gh release edit"):], "--latest") {
		t.Error("an existing release must not have its latest flag edited")
	}
}

func TestStudioReleasePublishesTheManifest(t *testing.T) {
	root := parseWorkflowFile(t, "../../.github/workflows/build-release-windows.yml")
	publish := mappingValue(jobsOf(t, root), "publish")
	run := mappingScalar(stepNamed(t, publish, "Publish GitHub release"), "run")
	if strings.Contains(run, `= latest.json ]`) {
		t.Fatal("the publish step still filters latest.json out of the uploaded assets")
	}
	if !strings.Contains(run, `for f in dist/*; do`) {
		t.Fatal("the publish step does not upload the whole dist directory")
	}
	if !strings.Contains(run, `"${assets[@]}"`) {
		t.Fatal("the release is not created from the asset list")
	}
}
