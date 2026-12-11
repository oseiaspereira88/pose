package cli

import (
	"errors"
	"reflect"
	"testing"
)

// Batch round 22, N401: a rollback retracts last first and reports each
// retraction that failed, so an incomplete rollback is not taken as done.
func TestAReleaseRollbackReportsAFailedRetraction(t *testing.T) {
	var order []int
	retract := func(i int, err error) func() error {
		return func() error { order = append(order, i); return err }
	}
	failed := retractRecorded([]func() error{retract(1, nil), retract(2, errors.New("entry b")), retract(3, nil)})
	if !reflect.DeepEqual(order, []int{3, 2, 1}) || !reflect.DeepEqual(failed, []string{"entry b"}) {
		t.Fatalf("N401: order %v, failed %v", order, failed)
	}
}
