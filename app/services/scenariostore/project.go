package scenariostore

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"gopkg.in/yaml.v3"
)

// maxDescription caps the leading-comment description, in runes.
const maxDescription = 200

// projection is the lint-derived view of one scenario's bytes.
type projection struct {
	valid           bool
	errorCount      int
	warningCount    int
	objectCount     int
	componentCounts map[string]int
	issues          []caddyconfig.Issue
	description     string
}

// lintContent lints scenario bytes already on disk (warnings for doc checks).
func (p Paths) lintContent(data []byte) caddyconfig.LintResult {
	return caddyconfig.Lint(data, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksWarn})
}

// project folds a lint result and the scenario bytes into a projection.
func project(data []byte, lr caddyconfig.LintResult) projection {
	pr := projection{issues: lr.Issues}
	for _, iss := range lr.Issues {
		if iss.Severity == caddyconfig.SeverityError {
			pr.errorCount++
		} else {
			pr.warningCount++
		}
	}
	pr.valid = pr.errorCount == 0
	pr.componentCounts, pr.objectCount = componentCounts(lr.Root)
	pr.description = leadingComment(data)
	return pr
}

// componentCounts counts present singletons, helper map entries and sites from
// the lint result's node tree, and returns the per-section counts plus the total.
func componentCounts(root *yaml.Node) (map[string]int, int) {
	counts := map[string]int{}
	top := topMapping(root)
	if top == nil {
		return counts, 0
	}
	singletons := map[string]string{
		"paths": "paths", "coraza": "coraza", "fingerprints": "fingerprints",
		"honeypot": "honeypot", "Caddyfile": "caddyfile",
	}
	helperSections := map[string]string{
		"headers": "headers", "filters": "filters",
		"matchers": "matchers", "reverse_proxy": "reverse_proxy",
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i].Value
		v := top.Content[i+1]
		switch {
		case k == "helpers" && v.Kind == yaml.MappingNode:
			for j := 0; j+1 < len(v.Content); j += 2 {
				if sec, ok := helperSections[v.Content[j].Value]; ok && v.Content[j+1].Kind == yaml.MappingNode {
					counts[sec] += len(v.Content[j+1].Content) / 2
				}
			}
		case k == "sites" && v.Kind == yaml.SequenceNode:
			counts["sites"] += len(v.Content)
		default:
			if sec, ok := singletons[k]; ok {
				counts[sec]++
			}
		}
	}
	total := 0
	for _, c := range counts {
		total += c
	}
	return counts, total
}

// topMapping returns the top-level mapping node of a lint result Root, or nil.
func topMapping(root *yaml.Node) *yaml.Node {
	if root == nil {
		return nil
	}
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) == 0 {
			return nil
		}
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil
	}
	return root
}

// leadingComment returns the leading comment block of the file, joined on single
// spaces, truncated to maxDescription runes.
func leadingComment(data []byte) string {
	var parts []string
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t == "" && len(parts) == 0 {
			continue // skip blank lines before the block begins
		}
		if !strings.HasPrefix(t, "#") {
			break
		}
		parts = append(parts, strings.TrimSpace(strings.TrimPrefix(t, "#")))
	}
	desc := strings.TrimSpace(strings.Join(parts, " "))
	if r := []rune(desc); len(r) > maxDescription {
		desc = string(r[:maxDescription])
	}
	return desc
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func boolPtr(b bool) *bool { return &b }
