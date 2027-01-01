package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// A show/3 patch holds the compressed content of a binary file, and its bytes
// depend on the library that compressed it. This file finds those files, so
// that only a set holding one may stand unverified (ADR
// binary-patches-named-by-blob, decision 3).

// gitBinaryProbe is how much of a blob Git reads to tell binary from text.
const gitBinaryProbe = 8000

// binaryPatch is one compressed block of a patch stream.
type binaryPatch struct{ path, old, new string }

// binaryPatchScanner reads a patch stream line by line and keeps the files
// whose patch is a compressed block. A line of a file's own text starts with
// a space, "+", "-" or "\", so the text of a patch never reads as a block.
type binaryPatchScanner struct {
	line    []byte
	current binaryPatch
	found   []binaryPatch
}

// A longer line is a file's content: no header Git writes reaches this.
const binaryPatchLineLimit = 64 << 10

func (s *binaryPatchScanner) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		piece := p
		if end >= 0 {
			piece = p[:end]
		}
		if room := binaryPatchLineLimit - len(s.line); room > 0 {
			s.line = append(s.line, piece[:min(room, len(piece))]...)
		}
		if end < 0 {
			break
		}
		s.endLine(string(s.line))
		s.line = s.line[:0]
		p = p[end+1:]
	}
	return n, nil
}

func (s *binaryPatchScanner) endLine(line string) {
	if header, ok := strings.CutPrefix(line, "diff --git "); ok {
		s.current = binaryPatch{path: patchHeaderPath(header)}
	} else if index, ok := strings.CutPrefix(line, "index "); ok {
		index, _, _ = strings.Cut(index, " ")
		s.current.old, s.current.new, _ = strings.Cut(index, "..")
	} else if line == "GIT binary patch" {
		s.found = append(s.found, s.current)
	}
}

// patchHeaderPath is the path a "diff --git" header names, when both sides
// name the same one; the header itself otherwise.
func patchHeaderPath(header string) string {
	half := len(header) / 2
	if len(header)%2 == 1 && header[half] == ' ' {
		before, okA := strings.CutPrefix(header[:half], "a/")
		after, okB := strings.CutPrefix(header[half+1:], "b/")
		if okA && okB && before == after {
			return before
		}
	}
	return header
}

// blobHead keeps the first bytes of a blob and lets the rest pass.
type blobHead struct{ head []byte }

func (b *blobHead) Write(p []byte) (int, error) {
	if room := gitBinaryProbe - len(b.head); room > 0 {
		b.head = append(b.head, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// binaryFilesOfTrailerSet returns the files whose compressed content is part
// of spec's show/3 rendering. Each is binary by its content, as Git judges it
// without attributes: an attribute outside the commit can render text as a
// compressed block, and never makes a text set an exception.
func binaryFilesOfTrailerSet(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, spec string) ([]string, error) {
	stream := changeSetGitStream(files, root)
	var paths []string
	for _, entry := range order {
		if !containsString(entry.Specs, spec) {
			continue
		}
		var scan binaryPatchScanner
		if err := stream(trailerPatchStreamLimit, &scan, patchShowArgsFor(patchRenderingCompressed, "--format=", entry.SHA, "--")...); err != nil {
			return nil, err
		}
		for _, patch := range scan.found {
			binary, err := blobIsBinary(stream, patch.old, patch.new)
			if err != nil {
				return nil, err
			}
			if binary {
				paths = append(paths, patch.path)
			}
		}
	}
	return uniqueStrings(paths), nil
}

// blobIsBinary reports whether any of the blobs holds a NUL where Git looks
// for one. The null name, of a created or deleted file, is no blob.
func blobIsBinary(stream func(limit int, sink io.Writer, args ...string) error, names ...string) (bool, error) {
	for _, name := range names {
		if strings.Trim(name, "0") == "" {
			continue
		}
		var blob blobHead
		if err := stream(trailerPatchStreamLimit, &blob, "cat-file", "blob", name); err != nil && len(blob.head) < gitBinaryProbe {
			// A failure past the probe, such as a blob over the read
			// limit, changes nothing Git looks at.
			return false, err
		}
		if bytes.IndexByte(blob.head, 0) >= 0 {
			return true, nil
		}
	}
	return false, nil
}

// unverifiedBinaryEntry is the warning entry of a show/3 set kept without
// being verified; patchRenderingDriftMessage words it.
func unverifiedBinaryEntry(spec string, paths []string) string {
	const shown = 5
	list := strings.Join(paths[:min(shown, len(paths))], ", ")
	if more := len(paths) - shown; more > 0 {
		list += fmt.Sprintf(", +%d", more)
	}
	return spec + "\x00\x00" + list
}

// warnUnverifiedPatch says on stderr that spec's own set stands unverified,
// for the commands that judge one spec. Without a spec, every set is named.
func warnUnverifiedPatch(stderr io.Writer, entries []string, spec string) {
	for _, entry := range entries {
		if owner, paths, _ := strings.Cut(entry, "\x00"); strings.HasPrefix(paths, "\x00") && (spec == "" || owner == spec) {
			message, _ := patchRenderingDriftMessage(entry)
			cliout.NewPlain(stderr, stderr).Hint(message)
		}
	}
}

// closeoutDeliveryGraph is the delivery graph a closeout of spec judges, with
// the warning its own unverified set needs.
func closeoutDeliveryGraph(files posemodel.Files, root, spec string, stderr io.Writer) (posemodel.DeliveryIntegrityGraph, error) {
	var op patchRead
	graph, err := op.buildCurrentDeliveryGraphIn(files, root)
	warnUnverifiedPatch(stderr, op.warnings(), spec)
	return graph, err
}
