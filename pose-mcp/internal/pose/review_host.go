package pose

// ReviewHost is the machine the engine runs on, as the containment resolution
// of delegated adapters asks about it.
func ReviewHost() Host {
	return Host{ProcessGroup: reviewProcessGroupAvailable, Shim: ReviewShimAvailable}
}
