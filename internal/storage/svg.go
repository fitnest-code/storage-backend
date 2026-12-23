package storage

import (
	"encoding/xml"
	"io"
	"os"
	"strings"
)

// isSafeSVG reports whether the file is an SVG document that cannot run code. "<svg" somewhere near the start is
// not enough: an HTML page with a script contains it too.
func isSafeSVG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	dec := xml.NewDecoder(f)
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	rootSeen := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return rootSeen
		}
		if err != nil {
			return false
		}
		switch t := tok.(type) {
		case xml.Directive:
			// A DOCTYPE may define entities that hide markup; the plain SVG doctype has none.
			if strings.Contains(strings.ToUpper(string(t)), "ENTITY") {
				return false
			}
		case xml.ProcInst:
			if t.Target != "xml" {
				return false
			}
		case xml.StartElement:
			if !rootSeen && !strings.EqualFold(t.Name.Local, "svg") {
				return false
			}
			rootSeen = true
			if !isSafeSVGElement(t) {
				return false
			}
		}
	}
}

func isSafeSVGElement(el xml.StartElement) bool {
	switch strings.ToLower(el.Name.Local) {
	case "script", "foreignobject", "iframe", "object", "embed", "handler", "listener":
		return false
	}
	for _, a := range el.Attr {
		name := strings.ToLower(a.Name.Local)
		// Browsers ignore white space and control characters inside "java script:".
		value := strings.ToLower(strings.Map(func(r rune) rune {
			if r <= ' ' {
				return -1
			}
			return r
		}, a.Value))
		if strings.HasPrefix(name, "on") || strings.Contains(value, "javascript:") || strings.Contains(value, "data:text/") {
			return false
		}
	}
	return true
}
