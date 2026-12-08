package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Planckbaka/iroha-code/pkg/agent"
)

// writeHeadlessResult writes the agent result to w.
// text mode writes the final assistant text and a trailing newline when the
// text is non-empty. json mode writes one indented object and nothing else.
func writeHeadlessResult(w io.Writer, format string, res agent.HeadlessResult) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return fmt.Errorf("write json result: %w", err)
		}
		return nil
	case "text", "":
		text := res.Result
		if strings.TrimSpace(text) == "" {
			return nil
		}
		if _, err := io.WriteString(w, text); err != nil {
			return err
		}
		if !strings.HasSuffix(text, "\n") {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("invalid output format %q", format)
	}
}
