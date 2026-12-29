package api

import (
	"context"
	"encoding/base64"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// MediaMaker has pictures and films made for one account of the gateway, for
// what the platform makes itself (E-1731): the model is the one of the job,
// and the cost is booked on the account.
type MediaMaker struct {
	s       *Server
	account string
}

// MediaFor is the maker for account.
func (s *Server) MediaFor(account string) MediaMaker { return MediaMaker{s, account} }

// MadeFile is a picture or a film, who made it and what it cost in US
// dollars.
type MadeFile struct {
	media.File
	Model string
	Cost  float64
}

// Can tells whether pictures and films can be made here now.
func (m MediaMaker) Can(ctx context.Context) (pictures, films bool, err error) {
	v, _, err := m.s.models(ctx)
	if err != nil {
		return false, false, err
	}
	js, err := m.s.whoDoes(ctx, v)
	for _, j := range js {
		pictures = pictures || j.Job == cell.JobImage && len(j.Models) > 0
		films = films || j.Job == cell.JobVideo && len(j.Models) > 0
	}
	return pictures, films, err
}

// Picture makes a square one, by the pictures in from.
func (m MediaMaker) Picture(ctx context.Context, prompt string, from ...media.File) (MadeFile, error) {
	q := wish{Kind: cell.JobImage, Prompt: prompt, Shape: media.Square}
	for _, f := range from {
		q.From = append(q.From, dataURL(f))
	}
	x, err := m.s.have(ctx, payer{account: m.account, owner: m.account}, q, pictureFor)
	if err != nil {
		return MadeFile{}, err
	}
	if x.State == store.MadeMaking {
		return MadeFile{}, &media.Error{Why: media.Down, Said: "it takes too long"}
	}
	return m.file(ctx, x)
}

// Film begins a square, silent one of seconds that starts and ends with
// still, and gives the number Look asks for it by.
func (m MediaMaker) Film(ctx context.Context, prompt string, still media.File, seconds int) (string, error) {
	url := dataURL(still)
	x, err := m.s.have(ctx, payer{account: m.account, owner: m.account},
		wish{Kind: cell.JobVideo, Prompt: prompt, Shape: media.Square, Silent: true, Seconds: seconds, First: url, Last: url}, 0)
	if err != nil {
		return "", err
	}
	if x.State == store.MadeFailed {
		return "", &media.Error{Why: x.Why}
	}
	return x.ID, nil
}

// Look tells whether the film is done, and then has it. An error that is a
// *media.Error is the end of it (media.Why).
func (m MediaMaker) Look(ctx context.Context, id string) (f MadeFile, done bool, err error) {
	x, _, err := m.s.Made.MadeOf(ctx, id, false)
	if err != nil {
		return f, false, err
	}
	if x.Owner != m.account {
		return f, false, store.ErrNoMade
	}
	if x.State == store.MadeMaking {
		return f, false, nil
	}
	f, err = m.file(ctx, x)
	return f, err == nil, err
}

func (m MediaMaker) file(ctx context.Context, x store.Made) (MadeFile, error) {
	if x.State == store.MadeFailed {
		return MadeFile{}, &media.Error{Why: x.Why}
	}
	x, data, err := m.s.Made.MadeOf(ctx, x.ID, true)
	return MadeFile{File: media.File{Data: data, Type: x.Type}, Model: x.Model, Cost: float64(x.Micros) / 1e6}, err
}

func dataURL(f media.File) string {
	return "data:" + f.Type + ";base64," + base64.StdEncoding.EncodeToString(f.Data)
}
