package extra

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/jsoncheck"
)

func viewerDocument(raw []byte) bool { return jsoncheck.Valid(raw) }

// Some public chat identifiers arrive as either a string or an unsigned integer.
func stringOrUint(raw json.RawMessage) string {
	var s string
	if len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	if len(raw) > 0 && len(raw) <= 20 && raw[0] >= '0' && raw[0] <= '9' {
		if _, err := strconv.ParseUint(string(raw), 10, 64); err == nil {
			return string(raw)
		}
	}
	return ""
}

// Unknown privacy flag values are treated as set.
func viewerFlag(raw json.RawMessage) bool {
	switch string(raw) {
	case "", "false", "0", "null", `""`, `"false"`, `"0"`:
		return false
	}
	return true
}
