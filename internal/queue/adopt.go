// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// ReasonUntracked: the client holds a download lootarr has no record of.
const ReasonUntracked = "untracked"

// OriginAdopted marks a grab lootarr took over from its client instead of sending.
const OriginAdopted = domain.SearchOrigin("adopted")

var (
	// ErrNotInClient: the client does not list the download.
	ErrNotInClient = errors.New("the download client does not list this download")
	// ErrNoMatch: no explicit items and no single library item the name names.
	ErrNoMatch = errors.New("no single library item matches")
)

// Untracked is a download its client holds that lootarr has no record of.
type Untracked struct {
	Client    domain.ObjectKey `json:"client"`
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Category  string           `json:"category,omitempty"`
	State     string           `json:"state"`
	Progress  float64          `json:"progress"`
	Size      int64            `json:"size,omitempty"`
	Kind      domain.MediaKind `json:"kind"` // the likely kind
	Attention Attention        `json:"attention"`
}

// UntrackedList is every client's untracked downloads and the clients that
// could not be listed.
type UntrackedList struct {
	Items       []Untracked        `json:"items"`
	Unreachable []domain.ObjectKey `json:"unreachable,omitempty"`
}

// AdoptRequest adopts one untracked download into a kind, linked to the
// items picked (none: the name decides).
type AdoptRequest struct {
	Kind   domain.MediaKind `json:"kind"`
	Items  []domain.ItemRef `json:"items,omitempty"`
	DryRun bool             `json:"dryRun,omitempty"`
}

// untrackedAttention says why an untracked download is stuck (pure); kind is
// the kind whose category it sits in, if any.
func untrackedAttention(category string, kind domain.MediaKind) Attention {
	msg := "Added outside lootarr; lootarr does not track it"
	switch {
	case kind != "":
		msg = "Added outside lootarr: it sits in “" + category + "”, but lootarr has no record of it, so nothing imports it"
	case category != "":
		msg = "Added outside lootarr in the “" + category + "” category; lootarr does not track it"
	}
	return Attention{Reason: ReasonUntracked, Message: msg, Assignable: true}
}

// kindOfCategory is the kind whose category a client files under cat.
func kindOfCategory(dl plugin.Downloader, cat string) domain.MediaKind {
	for _, k := range assignKinds {
		if cat != "" && CategoryFor(dl, k) == cat {
			return k
		}
	}
	return ""
}

// Untracked lists what the download clients hold that lootarr has no live
// record of. It only reads.
func (s *Service) Untracked(ctx context.Context) (UntrackedList, error) {
	list, err := s.ClientTorrents(ctx)
	if err != nil {
		return UntrackedList{}, err
	}
	out := UntrackedList{Items: []Untracked{}, Unreachable: list.Unreachable}
	for _, t := range list.Torrents {
		if t.Download != 0 || t.Stale {
			continue
		}
		dl, _ := s.downloader(t.Client)
		in := kindOfCategory(dl, t.Category)
		out.Items = append(out.Items, Untracked{Client: t.Client, ID: t.ID, Name: t.Name, Category: t.Category, State: t.State,
			Progress: t.Progress, Size: t.Size, Kind: guessKind(store.StoredDownload{Download: domain.Download{Title: t.Name, Kind: in}}),
			Attention: untrackedAttention(t.Category, in)})
	}
	return out, nil
}

// stray finds an untracked download in its client, as a download record
// that is not stored.
func (s *Service) stray(ctx context.Context, client domain.ObjectKey, id string) (store.StoredDownload, error) {
	dl, ok := s.downloader(client)
	if !ok {
		return store.StoredDownload{}, ErrUnknownClient
	}
	snaps, err := dl.List(ctx, nil)
	if err != nil {
		return store.StoredDownload{}, err
	}
	for _, sn := range snaps {
		if strings.EqualFold(sn.DownloadID, id) {
			return s.untrackedRecord(ctx, client, dl, sn)
		}
	}
	return store.StoredDownload{}, ErrNotInClient
}

func (s *Service) untrackedRecord(ctx context.Context, client domain.ObjectKey, dl plugin.Downloader, sn plugin.Snapshot) (store.StoredDownload, error) {
	live, err := s.d.Repo.Downloads(ctx, domain.StateQueued, domain.StateDownloading, domain.StateStalled, domain.StateCompleted,
		domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked, domain.StateImported, domain.StateFailed)
	if err != nil {
		return store.StoredDownload{}, err
	}
	for _, d := range live {
		if d.Downloader == client && strings.EqualFold(d.DownloadID, sn.DownloadID) {
			return store.StoredDownload{}, fmt.Errorf("%w (download %d)", ErrTracked, d.ID)
		}
	}
	return store.StoredDownload{Download: domain.Download{Downloader: client, DownloadID: sn.DownloadID, Protocol: domain.ProtoTorrent,
		Kind: kindOfCategory(dl, sn.Category), Title: sn.Name, State: domain.StateQueued, Size: sn.Size, Category: sn.Category,
		SavePath: sn.SavePath}}, nil
}

// AdoptOptions reads what the owner chooses from to adopt an untracked
// download, as AssignOptions does for a tracked one. It changes nothing.
func (s *Service) AdoptOptions(ctx context.Context, client domain.ObjectKey, id string, kind domain.MediaKind, query string) (AssignOptions, error) {
	d, err := s.stray(ctx, client, id)
	if err != nil {
		return AssignOptions{}, err
	}
	a := untrackedAttention(d.Category, d.Kind)
	return s.optionsFor(ctx, d, &a, kind, query)
}

// Adopt takes an untracked download over: it is filed under the kind's
// category in its client and recorded as a tracked download linked to the
// items picked, or to the one library item its name names, as the migration
// adopts queue items. The poll follows it and the import runs when it is
// complete. Without a unique match it returns ErrNoMatch with the
// candidates and changes nothing.
func (s *Service) Adopt(ctx context.Context, client domain.ObjectKey, id string, req AdoptRequest) (AssignResult, error) {
	d, links, res, err := s.planAdopt(ctx, client, id, req)
	if err != nil {
		return res, err
	}
	cat := s.targetCategory(d, req.Kind)
	if req.DryRun {
		return AssignResult{Status: Planned, Category: cat, Links: links, Message: summary(cat, len(links), false, true)}, nil
	}
	return s.applyAdopt(ctx, d, req.Kind, cat, links)
}

// planAdopt checks an adoption and decides its links; it changes nothing.
func (s *Service) planAdopt(ctx context.Context, client domain.ObjectKey, id string, req AdoptRequest) (store.StoredDownload, []domain.ItemRef, AssignResult, error) {
	none := AssignResult{Links: []domain.ItemRef{}}
	if err := importableKind(req.Kind); err != nil {
		return store.StoredDownload{}, nil, none, err
	}
	d, err := s.stray(ctx, client, id)
	if err == nil {
		err = s.checkPick(ctx, req.Kind, req.Items, req.DryRun)
	}
	if err != nil {
		return d, nil, none, err
	}
	cands, err := s.candidates(ctx, req.Kind, d.Title, "")
	if err != nil {
		return d, nil, none, err
	}
	links, res, err := adoptVerdict(resolveTarget(req.Items, cands, true))
	return d, links, res, err
}

// importableKind refuses an unknown kind and one that cannot be imported.
func importableKind(kind domain.MediaKind) error {
	if _, err := domain.ParseMediaKind(string(kind)); err != nil {
		return plugin.Errorf(plugin.ClassConfig, "%v", err)
	}
	if why := unavailable[kind]; why != "" {
		return plugin.Errorf(plugin.ClassConfig, "%s", why)
	}
	return nil
}

// adoptVerdict is what an adoption links (pure): an adopted download must be
// linked, so a verdict without links is ErrNoMatch with the candidates.
func adoptVerdict(v verdict) ([]domain.ItemRef, AssignResult, error) {
	if v.ok && len(v.links) > 0 {
		return v.links, AssignResult{Links: []domain.ItemRef{}}, nil
	}
	if v.message == "" {
		v.message = "No library item matches the name; pick one"
	}
	return nil, AssignResult{Status: NeedsConfirmation, Links: []domain.ItemRef{}, Message: v.message, Candidates: v.candidates},
		fmt.Errorf("%w: %s", ErrNoMatch, v.message)
}

// applyAdopt moves the download into cat and records it as tracked.
func (s *Service) applyAdopt(ctx context.Context, d store.StoredDownload, kind domain.MediaKind, cat string, refs []domain.ItemRef) (AssignResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refile(ctx, d, kind, cat); err != nil {
		return AssignResult{Links: []domain.ItemRef{}}, err
	}
	rel := domain.Release{ID: d.DownloadID, Title: d.Title, Protocol: d.Protocol, Size: d.Size, InfoHash: d.DownloadID, PublishedAt: s.d.Now()}
	g := domain.Grab{Kind: kind, ItemRefs: refs, Release: rel, Origin: OriginAdopted, Downloader: d.Downloader, DownloadID: d.DownloadID,
		SentAt: s.d.Now(), Decision: domain.Decision{ReleaseID: d.DownloadID, ItemRefs: refs, Accepted: true, Override: domain.OverrideAllowed}}
	dl := d.Download
	dl.Kind, dl.Category, dl.Links, dl.AddedAt = kind, cat, pending(refs), s.d.Now()
	_, sd, err := s.d.Repo.CreateGrab(ctx, g, dl)
	if err != nil {
		return AssignResult{Links: []domain.ItemRef{}}, err
	}
	s.publish(domain.EvDownloadAssigned, "user", s.d.ItemTitles(ctx, refs), domain.DownloadAssignedData{DownloadID: sd.ID, Title: d.Title,
		Downloader: d.Downloader, ToKind: kind, FromCategory: d.Category, ToCategory: cat, Links: refs})
	s.d.Log.Info("download adopted", "download", sd.ID, "client", d.Downloader, "kind", kind, "category", cat, "links", len(refs))
	s.Wake()
	return AssignResult{ID: sd.ID, Status: Assigned, Category: cat, Links: refs,
		Message: summary(cat, len(refs), false, false) + "; lootarr tracks it now and imports it once it is complete"}, nil
}
