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
