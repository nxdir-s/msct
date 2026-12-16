package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// manifestInfo is what a manifest says that msct cares about.
type manifestInfo struct {
	// dpiAwareness is the text of the dpiAwareness element, empty when
	// there is none.
	dpiAwareness string
}

// readManifest checks that data is well-formed XML whose root element is an
// <assembly>, as an application manifest's is, and returns its DPI
// awareness. A malformed manifest stops Windows from starting the exe
// ("the side-by-side configuration is incorrect"), so both the writer and
// -check refuse one.
func readManifest(data []byte) (*manifestInfo, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	info := &manifestInfo{}
	depth := 0
	inDPI := false
	rooted := false

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, &ErrBadManifest{"not well-formed XML: " + err.Error()}
		}

		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 && t.Name.Local != "assembly" {
				return nil, &ErrBadManifest{"the root element is <" + t.Name.Local + ">, not <assembly>"}
			}

			rooted = true

			depth++
			inDPI = t.Name.Local == "dpiAwareness"
		case xml.EndElement:
			depth--
			inDPI = false
		case xml.CharData:
			if inDPI {
				info.dpiAwareness += strings.TrimSpace(string(t))
			}
		}
	}

	if !rooted {
		return nil, &ErrBadManifest{"there is no <assembly> element"}
	}

	return info, nil
}
