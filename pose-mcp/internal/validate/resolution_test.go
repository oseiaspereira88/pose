package validate

import "testing"

func TestResolveJobsSampling(t *testing.T) {
	t.Parallel()
	noSample := func() Resources { t.Fatal("unexpected sampling"); return Resources{} }
	if n, source := ResolveJobs(5, false, nil, noSample); n != 5 || source != "flag" {
		t.Fatal(n, source)
	}
	if n, source := ResolveJobs(0, false, func() JobChoice { return JobChoice{Mode: "fixed", N: 3} }, noSample); n != 3 || source != "setting machine.jobs" {
		t.Fatal(n, source)
	}
	if n, source := ResolveJobs(0, false, func() JobChoice { return JobChoice{Mode: "all"} }, func() Resources { return Resources{CPUs: 16} }); n != 4 || source != "setting machine.jobs=all, memory budget not established: at most 4" {
		t.Fatal(n, source)
	}
	if n, source := ResolveJobs(5, true, nil, noSample); n != 1 || source != "--verbose" {
		t.Fatal(n, source)
	}
}

func TestRunMaterialWitness(t *testing.T) {
	t.Parallel()
	run := RunResult{GitHead: "a"}
	run.BindMaterial(true, true, "a", "one", "one", func(string) bool { return true })
	if !run.MaterialClean {
		t.Fatal("stable material refused")
	}
	run.BindMaterial(true, true, "a", "one", "two", func(string) bool { return true })
	if run.MaterialClean {
		t.Fatal("movement accepted")
	}
	run.BindMaterial(true, true, "b", "one", "one", nil)
	if run.MaterialClean {
		t.Fatal("different revision accepted")
	}
}
