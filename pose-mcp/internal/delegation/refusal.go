package delegation

const (
	DelegationReasonContainment = "containment-incompatible"
)

// DelegationRefusal is a refusal with its reason code.
type DelegationRefusal struct {
	Code string
	Err  error
}

func (r *DelegationRefusal) Error() string { return r.Err.Error() }

func (r *DelegationRefusal) Unwrap() error { return r.Err }

func Refusal(code string, err error) error {
	if err == nil {
		return nil
	}
	return &DelegationRefusal{Code: code, Err: err}
}
