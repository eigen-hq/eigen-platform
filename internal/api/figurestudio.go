package api

import (
	"context"
	"errors"

	"github.com/eigen-hq/eigen-platform/internal/media"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// mediaStudio makes figures with the cell's AI for pictures and films (E-1731).
type mediaStudio struct{ m MediaMaker }

func (x mediaStudio) Picture(ctx context.Context, prompt string, from ...StudioFile) (StudioFile, error) {
	var by []media.File
	for _, f := range from {
		by = append(by, media.File{Data: f.Data, Type: f.Type})
	}
	f, err := x.m.Picture(ctx, prompt, by...)
	return studioFile(f), studioNo(err)
}

func (x mediaStudio) Film(ctx context.Context, prompt string, still StudioFile, seconds int) (string, error) {
	job, err := x.m.Film(ctx, prompt, media.File{Data: still.Data, Type: still.Type}, seconds)
	return job, studioNo(err)
}

func (x mediaStudio) Look(ctx context.Context, job string) (StudioFile, bool, error) {
	f, done, err := x.m.Look(ctx, job)
	if _, ended := errors.AsType[*media.Error](err); ended || errors.Is(err, store.ErrNoMade) {
		done = true
	}
	return studioFile(f), done, studioNo(err)
}

func studioFile(f MadeFile) StudioFile { return StudioFile{Data: f.Data, Type: f.Type, Cost: f.Cost} }

func studioNo(err error) error {
	e, ok := errors.AsType[*media.Error](err)
	if !ok {
		return err
	}
	why := map[string]StudioWhy{media.Refused: StudioRefused, media.NoCredit: StudioNoCredit, media.NoKey: StudioNoKey}[e.Why]
	return &StudioError{Why: why, Said: e.Said}
}
