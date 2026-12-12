// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Search answers carry a match's year and rating; its genres and the people
// who made it come from its detail record, asked here for each movie and
// series match, a few at a time and within a short budget. A detail that
// fails or comes too late leaves those facts out.

// factsBudget bounds how long find_media waits for the details.
var factsBudget = 4 * time.Second

// factsWorkers is how many details are asked at once.
const factsWorkers = 4

// withFacts fills the genres and people of every movie and series match.
func (s *Service) withFacts(ctx context.Context, list []Candidate) {
	ctx, cancel := context.WithTimeout(ctx, factsBudget)
	defer cancel()
	s.eachFact(ctx, list, func(ctx context.Context, c *Candidate) {
		switch c.Kind {
		case domain.KindMovie:
			s.movieFacts(ctx, c)
		case domain.KindTV:
			s.seriesFacts(ctx, c)
		}
	})
}

// eachFact runs fill on every match, factsWorkers at a time.
func (s *Service) eachFact(ctx context.Context, list []Candidate, fill func(context.Context, *Candidate)) {
	slots := make(chan struct{}, factsWorkers)
	var wg sync.WaitGroup
	for i := range list {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			fill(ctx, &list[i])
		})
	}
	wg.Wait()
}

// movieFacts are a movie's genres and directors from its own record.
func (s *Service) movieFacts(ctx context.Context, c *Candidate) {
	id := c.IDs["tmdb"]
	if id == "" {
		return
	}
	recs, err := s.d.Movies.Lookup(ctx, "tmdb:"+id)
	if err != nil {
		return
	}
	for _, r := range recs {
		if r.IDs["tmdb"] == id {
			c.Genres, c.Directors = r.Genres, r.Directors
			return
		}
	}
}

// seriesFacts are a series' genres and creators.
func (s *Service) seriesFacts(ctx context.Context, c *Candidate) {
	it, err := s.d.TV.Summary(ctx, c.IDs)
	if err == nil {
		c.Genres, c.Creators = it.Genres, it.Creators
	}
}

// ratingOf is a community rating on a 0–10 scale to one decimal; 0 when
// nobody voted.
func ratingOf(value float64, votes int) float64 {
	if votes <= 0 {
		return 0
	}
	return tenth(value)
}
