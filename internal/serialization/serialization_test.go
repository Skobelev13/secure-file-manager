package serialization

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
)

type testDocument struct {
	XMLName xml.Name `xml:"document" json:"-"`
	Name    string   `json:"name" xml:"name"`
	Count   int      `json:"count" xml:"count"`
}

func TestJSONRoundTrip(t *testing.T) {
	original := testDocument{
		Name:  "report",
		Count: 3,
	}

	var buf bytes.Buffer

	if err := EncodeJSON(&buf, original); err != nil {
		t.Fatal(err)
	}

	var result testDocument

	if err := DecodeJSON(&buf, &result); err != nil {
		t.Fatal(err)
	}

	if original.Name != result.Name || original.Count != result.Count {
		t.Fatalf("expected %+v, got %+v", original, result)
	}
}

func TestJSONRejectsUnknownFields(t *testing.T) {
	input := `{"name":"test","count":1,"extra":true}`

	var result testDocument

	if err := DecodeJSON(strings.NewReader(input), &result); err == nil {
		t.Fatal("expected error for unknown field")
	}
}

func TestJSONRejectsMultipleValues(t *testing.T) {
	input := `{"name":"first"} {"name":"second"}`

	var result testDocument

	if err := DecodeJSON(strings.NewReader(input), &result); err == nil {
		t.Fatal("expected error for multiple JSON values")
	}
}

func TestXMLRoundTrip(t *testing.T) {
	original := testDocument{
		Name:  "report",
		Count: 3,
	}

	var buf bytes.Buffer

	if err := EncodeXML(&buf, original); err != nil {
		t.Fatal(err)
	}

	var result testDocument

	if err := DecodeXML(&buf, &result); err != nil {
		t.Fatal(err)
	}

	if original.Name != result.Name {
		t.Errorf("expected name %q, got %q", original.Name, result.Name)
	}

	if original.Count != result.Count {
		t.Errorf("expected count %d, got %d", original.Count, result.Count)
	}
}

func TestXMLRejectsMultipleRoots(t *testing.T) {
	input := `<document></document><document></document>`

	var result testDocument

	if err := DecodeXML(strings.NewReader(input), &result); err == nil {
		t.Fatal("expected error for multiple XML roots")
	}
}

func TestXMLRejectsInvalidData(t *testing.T) {
	input := `<document>`

	var result testDocument

	if err := DecodeXML(strings.NewReader(input), &result); err == nil {
		t.Fatal("expected error for invalid XML")
	}
}
