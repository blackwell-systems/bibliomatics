package evidence

import "encoding/json"

// BoundFindings preserves status and identity while explicitly accounting for
// omitted findings. Whole messages are kept or omitted, never cut mid-message.
func BoundFindings(r Result) Result {
	const maxFindings = 100
	const maxFindingBytes = 4096
	const maxTotalBytes = 64 << 10
	out := make([]string, 0, min(len(r.Findings), maxFindings))
	total := 0
	for _, finding := range r.Findings {
		b, _ := json.Marshal(finding)
		if len(out) >= maxFindings || len(b) > maxFindingBytes || total+len(b)+1 > maxTotalBytes {
			r.FindingsOmitted++
			continue
		}
		out = append(out, finding)
		total += len(b) + 1
	}
	r.Findings = out
	return r
}
