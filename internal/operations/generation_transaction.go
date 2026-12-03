package operations

// generationIdentity binds an exact canonical generation, not just its
// revision. The zero value is the explicit absent-store precondition.
type generationIdentity struct {
	revision uint64
	config   string
	digest   string
}

type commitOutcome uint8

const (
	commitUnknown commitOutcome = iota
	commitRefused
	commitCommitted
)

func identifyGeneration(raw []byte) (generationIdentity, error) {
	state, err := decodeState(raw)
	if err != nil || state.Revision == 0 || !digestPattern.MatchString(state.ConfigSHA256) {
		return generationIdentity{}, ErrInvalid
	}
	return generationIdentity{revision: state.Revision, config: state.ConfigSHA256, digest: bytesDigest(raw)}, nil
}

func validateGenerationSuccessor(expected, next generationIdentity) error {
	if next.revision == 0 || !digestPattern.MatchString(next.config) || !digestPattern.MatchString(next.digest) {
		return ErrInvalid
	}
	if expected == (generationIdentity{}) {
		if next.revision != 1 {
			return ErrConflict
		}
		return nil
	}
	if expected.revision == 0 || !digestPattern.MatchString(expected.config) || !digestPattern.MatchString(expected.digest) {
		return ErrInvalid
	}
	if expected.revision == ^uint64(0) {
		return ErrCapacity
	}
	if next.revision != expected.revision+1 || next.config != expected.config {
		return ErrConflict
	}
	return nil
}

// resolveGeneration classifies an authoritative observation only after the
// adapter has established exclusive ownership and a durable read boundary.
// A missing, foreign or advanced generation is not guessed to be a success.
// This classification never authorizes automatic execution replay.
func resolveGeneration(expected, next, observed generationIdentity) commitOutcome {
	if validateGenerationSuccessor(expected, next) != nil {
		return commitUnknown
	}
	if observed == next {
		return commitCommitted
	}
	if observed == expected {
		return commitRefused
	}
	return commitUnknown
}
