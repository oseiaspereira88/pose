package core

import "io/fs"

// AuditBudget accounts for one serial pass across all roots. A failed
// reservation leaves every balance unchanged. Reserve input before I/O.
type AuditBudget struct {
	RecordsLeft             int
	MetadataLeft, BytesLeft int64
}

func (b *AuditBudget) Reserve(metadata int64) bool {
	if b == nil || b.RecordsLeft <= 0 || metadata < 0 || metadata > b.MetadataLeft {
		return false
	}
	b.RecordsLeft--
	b.MetadataLeft -= metadata
	return true
}

func (b *AuditBudget) ReserveInput(size int64) bool {
	if b == nil || size < 0 || size > b.BytesLeft {
		return false
	}
	b.BytesLeft -= size
	return true
}

func (b *AuditBudget) ReserveDirectory(entries []fs.DirEntry) bool {
	if b == nil || len(entries) > b.RecordsLeft {
		return false
	}
	cost := DirectoryMetadataBytes(entries)
	if cost > b.MetadataLeft {
		return false
	}
	b.RecordsLeft -= len(entries)
	b.MetadataLeft -= cost
	return true
}
