package pose

import (
	"github.com/harne8/pose-mcp/internal/core/jsoncheck"
)

func DecodeStrictJSON(raw []byte, v any) error { return jsoncheck.DecodeStrictJSON(raw, v) }
