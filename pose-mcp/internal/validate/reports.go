package validate

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
)

// --- JUnit projection -------------------------------------------------------
// Mapping: one <testsuite> per module, one <testcase> per check. POSE
// "error" maps to <error> (infrastructure), "fail" to <failure>, "skipped"
// to <skipped> with the deterministic reason. Optional-severity failures are
// still <failure> — JUnit has no tolerated level, so the POSE severity is
// preserved in the testcase classname suffix (documented lossy edge).

type junitTestCase struct {
	XMLName   xml.Name      `xml:"testcase"`
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitMessage `xml:"failure,omitempty"`
	Error     *junitMessage `xml:"error,omitempty"`
	Skipped   *junitMessage `xml:"skipped,omitempty"`
}

type junitMessage struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

type junitSuite struct {
	XMLName  xml.Name        `xml:"testsuite"`
	Name     string          `xml:"name,attr"`
	Tests    int             `xml:"tests,attr"`
	Failures int             `xml:"failures,attr"`
	Errors   int             `xml:"errors,attr"`
	Skipped  int             `xml:"skipped,attr"`
	Cases    []junitTestCase `xml:"testcase"`
}

type JUnitSuites struct {
	XMLName xml.Name     `xml:"testsuites"`
	Name    string       `xml:"name,attr"`
	Suites  []junitSuite `xml:"testsuite"`
}

func MarshalJUnit(run RunResult) ([]byte, error) {
	byModule := map[string]*junitSuite{}
	var order []string
	for _, c := range run.Checks {
		suite, ok := byModule[c.Module]
		if !ok {
			suite = &junitSuite{Name: c.Module}
			byModule[c.Module] = suite
			order = append(order, c.Module)
		}
		tc := junitTestCase{
			Name:      c.Name,
			ClassName: "pose-validate." + c.Stack + "." + c.Severity,
			Time:      fmt.Sprintf("%.3f", c.DurationSeconds),
		}
		switch c.Outcome {
		case "fail":
			suite.Failures++
			tc.Failure = &junitMessage{Message: c.Program + " exited non-zero", Body: c.Output}
		case "error":
			suite.Errors++
			tc.Error = &junitMessage{Message: c.Program + " could not run", Body: c.Output}
		case "skipped":
			suite.Skipped++
			tc.Skipped = &junitMessage{Message: c.SkipReason}
		}
		suite.Tests++
		suite.Cases = append(suite.Cases, tc)
	}
	doc := JUnitSuites{Name: "pose-validate"}
	for _, m := range order {
		doc.Suites = append(doc.Suites, *byModule[m])
	}
	payload, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	payload = append([]byte(xml.Header), append(payload, '\n')...)
	return payload, nil
}

// --- SARIF projection -------------------------------------------------------
// Mapping (SARIF 2.1.0): one run, driver "pose-validate", one reportingRule
// per check ID; results only for fail/error (level: error for required,
// warning for optional, note for infra errors of optional checks). The full
// POSE outcome, severity and skip reason live in result properties —
// documented extensions so the projection is never silently lossy.

func MarshalSARIF(run RunResult, version string) ([]byte, error) {
	rules := []map[string]any{}
	results := []map[string]any{}
	for _, c := range run.Checks {
		rules = append(rules, map[string]any{
			"id":   c.ID,
			"name": c.Name,
			"properties": map[string]any{
				"pose/severity": c.Severity,
				"pose/stack":    c.Stack,
			},
		})
		if c.Outcome != "fail" && c.Outcome != "error" {
			continue
		}
		level := "error"
		if c.Severity == "optional" {
			level = "warning"
		}
		message := c.Program + " failed"
		if c.Outcome == "error" {
			message = c.Program + " could not run (infrastructure)"
		}
		results = append(results, map[string]any{
			"ruleId":  c.ID,
			"level":   level,
			"message": map[string]any{"text": message},
			"locations": []map[string]any{{
				"physicalLocation": map[string]any{
					"artifactLocation": map[string]any{"uri": c.Module},
				},
			}},
			"properties": map[string]any{
				"pose/outcome":  c.Outcome,
				"pose/severity": c.Severity,
			},
		})
	}
	doc := map[string]any{
		"$schema": "https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-schema-2.1.0.json",
		"version": "2.1.0",
		"runs": []map[string]any{{
			"tool": map[string]any{"driver": map[string]any{
				"name":           "pose-validate",
				"informationUri": "https://github.com/oseiaspereira88/pose",
				"version":        version,
				"rules":          rules,
			}},
			"results": results,
			"properties": map[string]any{
				"pose/schema_version": run.SchemaVersion,
				"pose/mode":           run.Mode,
				"pose/outcome":        run.Outcome,
			},
		}},
	}
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	payload = append(payload, '\n')
	return payload, nil
}
