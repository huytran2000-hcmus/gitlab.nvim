package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// Older GitLab versions can store line_range line numbers as JSON strings.
// Normalize only these fields before the typed GitLab client decodes a discussion.
type legacyDiscussionTransport struct {
	base http.RoundTripper
}

func (t legacyDiscussionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.base.RoundTrip(req)
	if err != nil {
		return res, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 ||
		!strings.Contains(req.URL.Path, "/merge_requests/") ||
		!strings.Contains(req.URL.Path, "/discussions") {
		return res, nil
	}

	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		return nil, err
	}
	body = normalizeDiscussionLines(body)
	res.Body = io.NopCloser(bytes.NewReader(body))
	res.ContentLength = int64(len(body))
	res.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return res, nil
}

func normalizeDiscussionLines(body []byte) []byte {
	if !json.Valid(body) {
		return body
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber() // Preserve IDs larger than JavaScript's safe integer range.
	if decoder.Decode(&value) != nil {
		return body
	}
	if !normalizeNotePositions(value) {
		return body
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return body
	}
	return normalized
}

func normalizeNotePositions(value any) bool {
	changed := false
	switch value := value.(type) {
	case []any:
		for _, child := range value {
			changed = normalizeNotePositions(child) || changed
		}
	case map[string]any:
		position, _ := value["position"].(map[string]any)
		lineRange, _ := position["line_range"].(map[string]any)
		for _, boundary := range []string{"start", "end"} {
			line, _ := lineRange[boundary].(map[string]any)
			for _, key := range []string{"old_line", "new_line"} {
				if text, ok := line[key].(string); ok {
					number, err := strconv.ParseInt(text, 10, 64)
					if err == nil {
						line[key] = number
						changed = true
					}
				}
			}
		}
		// A response is either a discussion, a list of discussions, or a note.
		if notes, ok := value["notes"]; ok {
			changed = normalizeNotePositions(notes) || changed
		}
	}
	return changed
}
