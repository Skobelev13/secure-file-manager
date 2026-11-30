package serialization

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// EncodeJSON сохраняет данные в формате JSON.
func EncodeJSON(w io.Writer, data any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(data); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}

	return nil
}

// DecodeJSON читает данные из JSON.
func DecodeJSON(r io.Reader, dest any) error {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return fmt.Errorf("decode JSON trailing data: %w", err)
	}

	return nil
}

// EncodeXML сохраняет данные в формате XML.
func EncodeXML(w io.Writer, data any) error {
	encoder := xml.NewEncoder(w)
	encoder.Indent("", "  ")

	if err := encoder.Encode(data); err != nil {
		return fmt.Errorf("encode XML: %w", err)
	}

	if err := encoder.Flush(); err != nil {
		return fmt.Errorf("flush XML: %w", err)
	}

	return nil
}

// DecodeXML читает данные из XML.
func DecodeXML(r io.Reader, dest any) error {
	decoder := xml.NewDecoder(r)

	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("decode XML: %w", err)
	}

	for {
		token, err := decoder.Token()

		if err == io.EOF {
			return nil
		}

		if err != nil {
			return fmt.Errorf("decode XML trailing data: %w", err)
		}

		switch value := token.(type) {
		case xml.CharData:
			if strings.TrimSpace(string(value)) != "" {
				return errors.New("unexpected XML data after root element")
			}
		case xml.StartElement:
			return errors.New("multiple XML root elements")
		}
	}
}
