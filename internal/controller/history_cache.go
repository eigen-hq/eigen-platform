package controller

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// What the operator holds of the past (E-1057). Its cache has every change of
// the last weeks, and a change has the app's manifest up to four times: one
// update of a person's assistant is 170 KB, nearly all of it files. The start
// of the operator read all that into memory at once and ran into its limit
// (2026-12-30, the test cell). So of a change that is over, the cache holds
// the long texts of its manifests as their hash: what changed still compares,
// and the cluster has every change whole. Who needs a text itself reads the
// change there (wholeChange), and a short one is never written back
// (wholeWrites).

const (
	// longText is the length from which a text in a manifest is held as its
	// hash. Names, images, versions and most settings are shorter.
	longText = 256
	// pageOfPast is how many of the past come in one answer.
	pageOfPast = 50
)

// textHash begins what stands for a long text. It is another one in each run
// of the operator, as nobody saves it: no text a person writes begins so.
var textHash = "cell-long-text:" + rand.Text() + ":"

// manifests are the places of cr that hold a manifest or a part of one.
func manifests(cr *cellv1.ChangeRequest) []**apiextensionsv1.JSON {
	return []**apiextensionsv1.JSON{&cr.Spec.Patch, &cr.Spec.Proposed, &cr.Spec.Manifest, &cr.Spec.Replace, &cr.Status.PreviousSpec}
}

// over tells whether nothing works on cr any more: it ended, its checks are
// done, and the task that hears of it answered.
func over(cr *cellv1.ChangeRequest) bool {
	return finished(cr.Status.Phase) && watching(cr) == "" && (cr.Status.FollowedBy != followTask || cr.Status.Answered != "")
}

// shorten is the cache's transform: without who set which field, which fills
// a sixth of the memory and is read in one place only, past the cache
// (scaleWorkloads), and without the long texts of what is over.
func shorten(in any) (any, error) {
	if o, ok := in.(client.Object); ok && o.GetManagedFields() != nil {
		o.SetManagedFields(nil)
	}
	switch o := in.(type) {
	case *cellv1.ChangeRequest:
		shortenChange(o)
	case *cellv1.Task:
		// Every read of a task goes past the cache (ManagerOptions): here it
		// only says that it changed.
		if finished(o.Status.Phase) {
			o.Spec.Input, o.Status.Result, o.Status.Answer, o.Status.Letter = "", "", nil, nil
		}
	}
	return in, nil
}

// shortJSON is raw with each long text in it as its hash.
func shortJSON(raw []byte) []byte {
	var out []byte
	from := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		end := i + 1
		for ; end < len(raw) && raw[end] != '"'; end++ {
			if raw[end] == '\\' {
				end++
			}
		}
		end = min(end+1, len(raw))
		var text string
		if key := bytes.HasPrefix(bytes.TrimLeft(raw[end:], " \t\r\n"), []byte(":")); !key && end-i > longText &&
			json.Unmarshal(raw[i:end], &text) == nil && len(text) > longText {
			sum := sha256.Sum256([]byte(text))
			out = append(append(out, raw[from:i]...), `"`+textHash+hex.EncodeToString(sum[:])+`"`...)
			from = end
		}
		i = end - 1
	}
	if from == 0 {
		return raw
	}
	return bytes.Clone(append(out, raw[from:]...))
}

// shortenChange leaves the long texts out of cr when it is over. One that a
// person edited stays whole: its news name its patch, and the task hears them
// again when they read otherwise (news).
func shortenChange(cr *cellv1.ChangeRequest) {
	if !over(cr) || cr.Spec.Proposed != nil {
		return
	}
	for _, at := range manifests(cr) {
		if *at != nil {
			(*at).Raw = shortJSON((*at).Raw)
		}
	}
}

// historyReader reads past the cache. The checks that go by the clock list
// everything there is, several at once: the past comes page by page, its
// changes as the cache has them.
type historyReader struct{ client.Reader }

// HistoryReader is live, the API server past the cache, for everyone.
func HistoryReader(live client.Reader) client.Reader { return historyReader{live} }

func (h historyReader) List(ctx context.Context, l client.ObjectList, opts ...client.ListOption) error {
	switch l := l.(type) {
	case *cellv1.ChangeRequestList:
		return paged(ctx, h.Reader, l, &l.Items, shortenChange, opts)
	case *cellv1.TaskList:
		return paged(ctx, h.Reader, l, &l.Items, func(*cellv1.Task) {}, opts)
	case *cellv1.BackupList:
		return paged(ctx, h.Reader, l, &l.Items, func(*cellv1.Backup) {}, opts)
	}
	return h.Reader.List(ctx, l, opts...)
}

func paged[T any](ctx context.Context, live client.Reader, l client.ObjectList, items *[]T, each func(*T), opts []client.ListOption) error {
	var all []T
	for next := ""; ; {
		*items = nil
		l.SetContinue("")
		if err := live.List(ctx, l, append(slices.Clone(opts), client.Limit(pageOfPast), client.Continue(next))...); err != nil {
			return err
		}
		for i := range *items {
			each(&(*items)[i])
		}
		all = append(all, *items...)
		if next = l.GetContinue(); next == "" {
			*items = all
			return nil
		}
	}
}

// isShort tells whether cr lacks a text that the cluster has.
func isShort(cr *cellv1.ChangeRequest) bool {
	for _, at := range manifests(cr) {
		if *at != nil && bytes.Contains((*at).Raw, []byte(textHash)) {
			return true
		}
	}
	return false
}

// wholeChange is cr with every text, read from the API server where the cache
// holds it short.
func wholeChange(ctx context.Context, live client.Reader, cr *cellv1.ChangeRequest) (*cellv1.ChangeRequest, error) {
	if !isShort(cr) {
		return cr, nil
	}
	var out cellv1.ChangeRequest
	return &out, live.Get(ctx, client.ObjectKeyFromObject(cr), &out)
}

// wholeWrites is the operator's client: what it writes has every text, also
// where it was read from the cache.
type wholeWrites struct {
	client.Client
	live client.Reader
}

func newClient(cfg *rest.Config, o client.Options) (client.Client, error) {
	c, err := client.New(cfg, o)
	if err != nil {
		return nil, err
	}
	o.Cache = nil
	live, err := client.New(cfg, o)
	return &wholeWrites{Client: c, live: live}, err
}

func (w *wholeWrites) Create(ctx context.Context, o client.Object, opts ...client.CreateOption) error {
	if err := w.fill(ctx, o); err != nil {
		return err
	}
	return w.Client.Create(ctx, o, opts...)
}

func (w *wholeWrites) Update(ctx context.Context, o client.Object, opts ...client.UpdateOption) error {
	if err := w.fill(ctx, o); err != nil {
		return err
	}
	return w.Client.Update(ctx, o, opts...)
}

// Patch needs no filling: what is the same on both sides is not in a patch.
func (w *wholeWrites) Patch(ctx context.Context, o client.Object, p client.Patch, opts ...client.PatchOption) error {
	if err := noHash(o, p); err != nil {
		return err
	}
	return w.Client.Patch(ctx, o, p, opts...)
}

func (w *wholeWrites) Status() client.SubResourceWriter {
	return &wholeStatus{SubResourceWriter: w.Client.Status(), of: w}
}

type wholeStatus struct {
	client.SubResourceWriter
	of *wholeWrites
}

func (s *wholeStatus) Update(ctx context.Context, o client.Object, opts ...client.SubResourceUpdateOption) error {
	if err := s.of.fill(ctx, o); err != nil {
		return err
	}
	return s.SubResourceWriter.Update(ctx, o, opts...)
}

func (s *wholeStatus) Patch(ctx context.Context, o client.Object, p client.Patch, opts ...client.SubResourcePatchOption) error {
	if err := noHash(o, p); err != nil {
		return err
	}
	return s.SubResourceWriter.Patch(ctx, o, p, opts...)
}

// fill gives o the texts it lacks, as the cluster has them. Anything else that
// took a hash for a text is a mistake in the code: it is not written.
func (w *wholeWrites) fill(ctx context.Context, o client.Object) error {
	switch o := o.(type) {
	case *cellv1.ChangeRequest:
		if !isShort(o) {
			return nil
		}
		if o.ResourceVersion != "" {
			var whole cellv1.ChangeRequest
			if err := w.live.Get(ctx, client.ObjectKeyFromObject(o), &whole); err != nil {
				return err
			}
			if whole.ResourceVersion != o.ResourceVersion {
				return apierrors.NewConflict(cellv1.GroupVersion.WithResource("changerequests").GroupResource(), o.Name, fmt.Errorf("it changed since it was read"))
			}
			has := manifests(&whole)
			for i, at := range manifests(o) {
				if *at != nil && *has[i] != nil && bytes.Equal((*at).Raw, shortJSON((*has[i]).Raw)) {
					*at = *has[i]
				}
			}
		}
	}
	return noHash(o, nil)
}

// noHash refuses to write o, or patch p of it, with the hash of a text in the
// place of the text.
func noHash(o client.Object, p client.Patch) error {
	switch o.(type) {
	case *cellv1.App, *cellv1.ChangeRequest, *cellv1.Deploy:
	default:
		return nil // it takes no manifest over
	}
	var raw []byte
	var err error
	if p != nil {
		raw, err = p.Data(o)
	} else {
		raw, err = json.Marshal(o)
	}
	if err == nil && bytes.Contains(raw, []byte(textHash)) {
		err = fmt.Errorf("%T %s would take the hash of a text for the text", o, o.GetName())
	}
	return err
}
