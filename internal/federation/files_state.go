package federation

// fileState is the service's file-transfer state: the checksum cache, the
// uploads in flight and the peer downloader.
type fileState struct {
	sums sumCache
}
