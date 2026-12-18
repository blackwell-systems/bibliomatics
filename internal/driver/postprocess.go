package driver

import "errors"

// PostProcess is not available in this revision.
func PostProcess(pdf []byte, r *Result) ([]byte, error) {
	return nil, errors.New("driver: PDF post-processing is not available in this revision")
}
