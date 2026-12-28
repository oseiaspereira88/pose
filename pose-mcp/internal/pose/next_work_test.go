package pose

import (
	"strings"
	"sync"
	"testing"
)

func TestNextWorkExclusive(t *testing.T) {
	s, _ := startFixture(t, true, strings.Replace(startSpecBody, "status: draft", "status: draft\npriority: 1", 1))
	item, err := s.NextWork("implementation")
	if err != nil || item.Scope != "spec:work" || item.Action != "start" {
		t.Fatal(item, err)
	}
	var wg sync.WaitGroup
	results := make(chan NextWork, 2)
	for _, agent := range []string{"one", "two"} {
		wg.Add(1)
		go func() { defer wg.Done(); v, _ := s.ClaimNextDraft(item, agent); results <- v }()
	}
	wg.Wait()
	close(results)
	count := 0
	for v := range results {
		if v.Claimed {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d winners", count)
	}
	if _, err := s.ClaimNextDraft(item, "again"); err == nil {
		t.Fatal("replayed claim")
	}
}
func TestNextWorkRead(t *testing.T) {
	s, _ := startFixture(t, true, startSpecBody)
	if item, err := s.NextWork("spec:work"); err != nil || item.Action != "start" || item.Claimed {
		t.Fatal(item, err)
	}
	if _, ok, err := s.GetStartRecord("work"); err != nil || ok {
		t.Fatal(err)
	}
	if _, err := s.NextWork("review:spec:../bad"); err == nil {
		t.Fatal("escaped")
	}
}

func TestNextWorkValidationAndReport(t *testing.T) {
	body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] implement\n\n## 6. Validation\n### Strategy\nRun checks.\n"
	for _, tc := range []struct{ more, action, command string }{
		{"### Execution log\n### Requirement trace\n- R1", "validate", "pose validate --strict"},
		{"```\n### Execution log\nexample\n```", "validate", "pose validate --strict"},
		{"### Execution log\nRan tests.\n## 7. Final Report\n### Delivered scope\nRascunho: nada entregue ainda.", "write-report", "pose specs facts work --json"},
	} {
		s, _ := startFixture(t, true, body+tc.more)
		got, err := s.NextWork("spec:work")
		if err != nil || got.Action != tc.action || got.Command != tc.command || got.Claimed {
			t.Errorf("want %s got %+v err %v", tc.action, got, err)
		}
	}
}

func TestNextWorkRemediation(t *testing.T) {
	e := ReviewEvaluation{Required: true, Current: &ReviewAttempt{Findings: []ReviewFinding{{Disposition: "open"}}}}
	if nextReviewRemediation(e) {
		t.Fatal("stale attempt")
	}
	e.BundleState = "changes-requested"
	if !nextReviewRemediation(e) {
		t.Fatal("negative bundle")
	}
	e.BundleState = ""
	e.Fresh = true
	if !nextReviewRemediation(e) {
		t.Fatal("current finding")
	}
	e.Current.Findings[0].Disposition = "resolved"
	if nextReviewRemediation(e) {
		t.Fatal("resolved finding")
	}
}

func TestNextWorkSections(t *testing.T) {
	log, report := nextWorkSections("## 6. Validation\n### Execution log\n- Test passed\n## 7. Final Report\n### Delivered scope\nImplemented.\n")
	if !log || !report {
		t.Fatal(log, report)
	}
}
