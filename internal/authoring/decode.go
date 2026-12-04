package authoring

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"
)

// object reads an exact JSON object vocabulary and rejects nulls,
// duplicate keys, alternate spellings and trailing values.
func object(raw []byte, required ...string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil, ErrInvalid
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] != nil {
			return nil, ErrInvalid
		}
		known := false
		for _, k := range required {
			known = known || k == key
		}
		if !known {
			return nil, ErrInvalid
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return nil, ErrInvalid
		}
		fields[key] = value
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return nil, ErrInvalid
	}
	if err := d.Decode(new(any)); err != io.EOF || len(fields) != len(required) {
		return nil, ErrInvalid
	}
	return fields, nil
}

func DecodeRequest(raw []byte) (Request, error) {
	if len(raw) > MaxRequestBytes {
		return Request{}, ErrLimit
	}
	if !utf8.Valid(raw) {
		return Request{}, ErrInvalid
	}
	fields, err := object(raw, "schema_version", "base_receipt_sha256", "edits")
	if err != nil {
		return Request{}, err
	}
	var req Request
	var edits []json.RawMessage
	if json.Unmarshal(fields["schema_version"], &req.SchemaVersion) != nil ||
		json.Unmarshal(fields["base_receipt_sha256"], &req.BaseReceipt) != nil ||
		json.Unmarshal(fields["edits"], &edits) != nil {
		return Request{}, ErrInvalid
	}
	if len(edits) > MaxEdits {
		return Request{}, ErrLimit
	}
	for _, rawEdit := range edits {
		if _, err := object(rawEdit, "path", "before_sha256", "replacement"); err != nil {
			return Request{}, err
		}
		var e Edit
		if err := json.Unmarshal(rawEdit, &e); err != nil {
			return Request{}, ErrInvalid
		}
		req.Edits = append(req.Edits, e)
	}
	if err := validateRequest(req); err != nil {
		return Request{}, err
	}
	return req, nil
}
