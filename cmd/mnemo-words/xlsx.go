package main

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// readSheet reads the first worksheet of an xlsx file into rows keyed by
// the header row's names. Only shared strings and plain values are read:
// the norm files are a single table of words and numbers.
func readSheet(path string) ([]map[string]string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var shared []string
	if f := findZip(z, "xl/sharedStrings.xml"); f != nil {
		if shared, err = readShared(f); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	f := findZip(z, "xl/worksheets/sheet1.xml")
	if f == nil {
		return nil, fmt.Errorf("%s: no sheet1", path)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	d := xml.NewDecoder(rc)
	var (
		header []string
		rows   []map[string]string
		cells  map[int]string
		col    int
		typ    string
		inV    bool
		val    strings.Builder
	)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				cells = map[int]string{}
			case "c":
				col, typ = -1, ""
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "r":
						col = colIndex(a.Value)
					case "t":
						typ = a.Value
					}
				}
			case "v", "t":
				inV = true
				val.Reset()
			}
		case xml.CharData:
			if inV {
				val.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t":
				inV = false
				v := val.String()
				if typ == "s" {
					i, err := strconv.Atoi(v)
					if err != nil || i < 0 || i >= len(shared) {
						return nil, fmt.Errorf("%s: bad shared string %q", path, v)
					}
					v = shared[i]
				}
				if col >= 0 {
					cells[col] = v
				}
			case "row":
				if header == nil {
					header = make([]string, 0, len(cells))
					for i := 0; i < len(cells); i++ {
						header = append(header, cells[i])
					}
					continue
				}
				row := map[string]string{}
				for i, h := range header {
					row[h] = cells[i]
				}
				rows = append(rows, row)
			}
		}
	}
	return rows, nil
}

func findZip(z *zip.ReadCloser, name string) *zip.File {
	for _, f := range z.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func readShared(f *zip.File) ([]string, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	d := xml.NewDecoder(rc)
	var (
		out []string
		cur strings.Builder
		inT bool
	)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				cur.Reset()
			case "t":
				inT = true
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "si":
				out = append(out, cur.String())
			}
		}
	}
}

// colIndex turns a cell reference such as "C12" into its 0-based column.
func colIndex(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A'+1)
	}
	return n - 1
}
