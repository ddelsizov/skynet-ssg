// Package strictyaml decodes YAML and reports the fields that nothing reads.
package strictyaml

import (
	"bytes"
	"errors"
	"io"
	"regexp"

	"gopkg.in/yaml.v3"
)

// unknownField matches how yaml.v3 reports a field that the target type lacks.
var unknownField = regexp.MustCompile(`^(line \d+): field (.+) not found in type .+$`)

// Unmarshal works like yaml.Unmarshal. Fields that out does not have are not an
// error; it returns a description of each, such as `line 3: unknown field "tag"`.
func Unmarshal(data []byte, out any) (unknown []string, err error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	err = dec.Decode(out)
	if errors.Is(err, io.EOF) {
		return nil, nil // empty file
	}
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return nil, err
	}
	// The decoder carries on after these errors, so out holds everything else.
	var real []string
	for _, e := range te.Errors {
		if m := unknownField.FindStringSubmatch(e); m != nil {
			unknown = append(unknown, m[1]+`: unknown field "`+m[2]+`"`)
		} else {
			real = append(real, e)
		}
	}
	if len(real) > 0 {
		return nil, &yaml.TypeError{Errors: real}
	}
	return unknown, nil
}
