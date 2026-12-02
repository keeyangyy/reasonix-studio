package main

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func parseWorkflowFile(t *testing.T, path string) *yaml.Node {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if len(document.Content) != 1 {
		t.Fatalf("%s: not a single YAML document", path)
	}
	return document.Content[0]
}

func jobsOf(t *testing.T, root *yaml.Node) *yaml.Node {
	t.Helper()
	jobs := mappingValue(root, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		t.Fatal("workflow has no jobs mapping")
	}
	return jobs
}
