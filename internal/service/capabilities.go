package service

import (
	"errors"
	"fmt"
)

// Capability is an operator-selected permission for a read operation.
// No execution, write, approval or release permissions are represented here.
type Capability uint32

const (
	ReadEvidence Capability = 1 << iota
	ReadQuality
	ReadSections
	ReadDiagnostics
	ReadConcepts
	ReadCoverage
	ReadOverview
	ReadContent
	ReadSearch
	ReadDependencies
	ReadConceptGraph
	ReadEditorial
	ReadRendered
	ReadRasterPreview
)

const AllReadCapabilities = ReadEvidence | ReadQuality | ReadSections | ReadDiagnostics | ReadConcepts | ReadCoverage | ReadOverview | ReadContent | ReadSearch | ReadDependencies | ReadConceptGraph | ReadEditorial | ReadRendered | ReadRasterPreview

var ErrCapabilityDenied = errors.New("inspection capability denied")

func validateCapabilities(allowed Capability) error {
	if allowed&^AllReadCapabilities != 0 {
		return fmt.Errorf("unknown inspection capability")
	}
	if allowed != 0 && allowed&ReadEvidence == 0 {
		return fmt.Errorf("read evidence permission required for receipt-bound operations")
	}
	return nil
}

func (s *Inspection) require(capability Capability) error {
	if s == nil || s.allowed&capability != capability {
		return ErrCapabilityDenied
	}
	return nil
}
