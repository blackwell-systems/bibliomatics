package server

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestResourceLabels(t *testing.T) {
	prefix := "booktool://workspace/receipts/" + strings.Repeat("a", 64)
	req, err := resourceQuery(prefix+"/sections/2", "section")
	if err != nil || req.NodeIndex == nil || *req.NodeIndex != 2 || req.Snapshot != strings.Repeat("a", 64) {
		t.Fatal(req, err)
	}
	id := "error/value"
	req, err = resourceQuery(prefix+"/concepts/"+base64.RawURLEncoding.EncodeToString([]byte(id)), "concepts")
	if err != nil || req.Filter != id {
		t.Fatal(req, err)
	}
	for _, suffix := range []string{"/sections/-1", "/sections/01", "/sections/1?root=foo", "/sections/%30", "/sections/../2", "/concepts/a"} {
		if _, err := resourceQuery(prefix+suffix, "section"); err == nil {
			t.Fatal("accepted noncanonical label", suffix)
		}
	}
	if _, err := resourceQuery(prefix+"/concepts/YQ==", "concepts"); err == nil {
		t.Fatal("accepted padded label")
	}
}
