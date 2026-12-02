package federation

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// AfterPoll looks at the queue's active downloads after each poll: the
// peer staging folder must not lie inside a folder another client saves
// to.
func (s *Service) AfterPoll(ctx context.Context, active []store.StoredDownload) {
	if _, ok := s.Downloader(); !ok {
		return
	}
	s.warnErr("peer staging", s.peerDownloader().CheckSavePaths(savePaths(active)))
}

// savePaths are the folders other download clients save to.
func savePaths(active []store.StoredDownload) []string {
	var out []string
	for _, d := range active {
		if d.Protocol != domain.ProtoPeer && d.SavePath != "" {
			out = append(out, d.SavePath)
		}
	}
	return out
}
