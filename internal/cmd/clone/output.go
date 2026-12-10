package clone

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
)

// field is one line of clone's table.
type field struct {
	name, value string
}

// write prints the result: one JSON object, or a line per field for people.
func write(w io.Writer, format cmdutil.Format, r Result) error {
	if format == cmdutil.FormatJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")

		err := enc.Encode(r) //nolint:gosec // the password is the copy's own, printed on purpose
		if err != nil {
			return fmt.Errorf("writing JSON: %w", err)
		}

		return nil
	}

	fields := []field{
		{"site", r.Site},
		{"env", r.Env},
		{"dir", r.Dir},
		{"start", r.Start},
		{"url", r.URL},
		{"uploads", strconv.Itoa(r.Uploads) + " files, " + size(r.Bytes)},
	}

	if r.Anonymized {
		fields = append(fields, field{"password", r.Password + " (every user's, in this copy only)"})
	} else {
		fields = append(fields, field{"personal data", "kept as the environment has it"})
	}

	return cmdutil.Write(w, format, fields,
		cmdutil.Column[field]{Header: "field", Value: func(f field) string { return f.name }},
		cmdutil.Column[field]{Header: "value", Value: func(f field) string { return f.value }},
	)
}
