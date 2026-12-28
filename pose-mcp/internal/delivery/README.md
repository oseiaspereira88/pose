# Delivery integrity

ParseGitNameStatusNUL and ParseGitTrackedPaths decode bounded Git output supplied
by the caller. ClaimMatchesObserved compares changes with declared artifacts.
SelectPath projects a validated path without overwriting shared findings.
The package does no I/O. The adapters authorize paths, collect evidence and
publish the graph. See pose-delivery-and-index-leave-the-cli.

Run `go test ./internal/delivery` from the module root. TestDeliveryChangeFraming
covers malformed records and TestDeliverySelectionPreservesGraph checks repeated reads.
