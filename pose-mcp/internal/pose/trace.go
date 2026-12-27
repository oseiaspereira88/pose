package pose

import specapi "github.com/harne8/pose-mcp/internal/specs"

type TraceRequirement = specapi.TraceRequirement
type TraceEntry = specapi.TraceEntry
type RequirementTrace = specapi.RequirementTrace

var traceReqLineRE = specapi.RequirementLineRE

func ParseRequirementTrace(body string) RequirementTrace { return specapi.ParseRequirementTrace(body) }
