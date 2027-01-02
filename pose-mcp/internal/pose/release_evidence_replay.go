package pose

import (
	relcap "github.com/harne8/pose-mcp/internal/release"
)

type ReleaseAssetObservation = relcap.ReleaseAssetObservation
type ReleaseAssurance = relcap.ReleaseAssurance

// releaseKeys verifies signatures with the SSH keys a release policy names.
var releaseKeys = relcap.Keys{
	Fingerprint: func(line string) (string, error) {
		key, err := ParseAuthorizedKey(line)
		if err != nil {
			return "", err
		}
		return key.Fingerprint(), nil
	},
	Signer: func(signature, namespace string, message []byte) (string, error) {
		checked, err := VerifySSHSignature(signature, namespace, message)
		if err != nil {
			return "", err
		}
		return checked.Key.Fingerprint(), nil
	},
}

// ReplayRelease evaluates the tagged contract without consulting today's policy.
func ReplayRelease(manifest *ReleaseManifest, events []ReleaseEvent, policy ReleasePolicy, commit string) ReleaseProjection {
	return releaseKeys.Replay(manifest, events, policy, commit)
}

func ValidateReleaseEvidence(event, target string, e ReleaseEvidence) error {
	return relcap.ValidateReleaseEvidence(event, target, e)
}

func ProjectRelease(manifest *ReleaseManifest, events []ReleaseEvent) ReleaseProjection {
	return ReplayRelease(manifest, events, ReleasePolicy{}, "")
}

func ProjectReleaseAtTag(root string, m *ReleaseManifest, events []ReleaseEvent, commit string) ReleaseProjection {
	policy, _, err := releasePolicyAt(root, commit)
	p := ReplayRelease(m, events, policy, commit)
	if err != nil && len(events) > 0 {
		p.Gaps = append(p.Gaps, "tagged release policy unavailable")
	}
	return p
}
