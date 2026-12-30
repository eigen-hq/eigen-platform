package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
)

// shortClient reads as the operator's cache does.
type shortClient struct{ client.Client }

func (c shortClient) Get(ctx context.Context, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
	err := c.Client.Get(ctx, key, o, opts...)
	_, _ = shorten(o)
	return err
}

func (c shortClient) List(ctx context.Context, l client.ObjectList, opts ...client.ListOption) error {
	err := c.Client.List(ctx, l, opts...)
	if l, ok := l.(*cellv1.ChangeRequestList); ok {
		for i := range l.Items {
			_, _ = shorten(&l.Items[i])
		}
	}
	return err
}

// cached is the operator's client on a cluster that holds what c does.
func cached(c client.Client) client.Client {
	return &wholeWrites{Client: shortClient{c}, live: c}
}

// pages answers a list as the API server does: as many as asked for at most,
// and where it goes on.
type pages struct {
	client.Client
	asked *int
}

func (p pages) List(ctx context.Context, l client.ObjectList, opts ...client.ListOption) error {
	o := (&client.ListOptions{}).ApplyOptions(opts)
	if err := p.Client.List(ctx, l); err != nil {
		return err
	}
	*p.asked++
	all := l.(*cellv1.ChangeRequestList)
	from, _ := strconv.Atoi(o.Continue)
	to := min(from+int(o.Limit), len(all.Items))
	if to < len(all.Items) {
		all.Continue = strconv.Itoa(to)
	}
	all.Items = all.Items[from:to]
	return nil
}

// The operator holds the past without the long texts of its manifests, sees
// in it what it saw before, and never writes one back without them.
func TestHistoryCache(t *testing.T) {
	ctx := t.Context()
	entries, err := catalog.Entries(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	// The app with the most files, updated: one file, a setting, more room.
	at := slices.IndexFunc(entries, func(e cellv1.App) bool { return e.Name == "hermes" })
	before := entries[at].Spec
	next := before.DeepCopy()
	files := next.Source.Image.Files
	file := slices.IndexFunc(files, func(f cellv1.File) bool { return len(f.Content) > longText })
	files[file].Content += "\n\"One line\" more \u00fc\n"
	next.AutoUpdate = !before.AutoUpdate
	now := metav1.Now()
	made := func(name string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.ChangeRequestSpec{App: "desk", Action: actionUpdate, Requester: cellv1.Requester{Kind: "Human", Name: "ada"},
				Patch: rawJSON(t, map[string]any{"autoUpdate": next.AutoUpdate, "source": map[string]any{"image": map[string]any{"files": files}}}), Manifest: rawJSON(t, next), Replace: rawJSON(t, next)},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: rawJSON(t, before), AppliedAt: &now}}
	}
	size := func(cr *cellv1.ChangeRequest) (n int) {
		for _, at := range manifests(cr) {
			if *at != nil {
				n += len((*at).Raw)
			}
		}
		return n
	}
	whole := made("done")
	small := whole.DeepCopy()
	_, _ = shorten(small)
	if size(small) > size(whole)/10 || !isShort(small) || len(whole.Sets()) < 2 || !slices.Equal(small.Sets(), whole.Sets()) || newVersion(small) != newVersion(whole) || replaces(small) != replaces(whole) {
		t.Errorf("%d of %d bytes; it set %q, and with every text %q", size(small), size(whole), small.Sets(), whole.Sets())
	}
	again := small.DeepCopy()
	if _, _ = shorten(again); string(again.Spec.Patch.Raw) != string(small.Spec.Patch.Raw) {
		t.Error("shortening twice makes another text")
	}

	// What still goes on stays whole.
	for name, edit := range map[string]func(*cellv1.ChangeRequest){
		"runs": func(cr *cellv1.ChangeRequest) { cr.Status.Phase = cellv1.RunRunning },
		"new":  func(cr *cellv1.ChangeRequest) { cr.Status.Phase = "" },
		"its checks go on": func(cr *cellv1.ChangeRequest) {
			cr.Spec.Checks, cr.Status.Checks = make([]cellv1.Check, 1), make([]cellv1.CheckResult, 1)
		},
		"its task is to hear":  func(cr *cellv1.ChangeRequest) { cr.Status.FollowedBy, cr.Status.Told = followTask, "x" },
		"its news name a text": func(cr *cellv1.ChangeRequest) { cr.Spec.Proposed = rawJSON(t, map[string]any{}) },
	} {
		cr := made("x")
		edit(cr)
		if _, _ = shorten(cr); isShort(cr) {
			t.Errorf("%s: a text is missing", name)
		}
	}

	// Written back from the cache, it has every text, and what was changed.
	kube := fakeClient(whole.DeepCopy())
	op := cached(kube)
	stored := func() (cr cellv1.ChangeRequest) {
		t.Helper()
		if err := kube.Get(ctx, client.ObjectKeyFromObject(whole), &cr); err != nil {
			t.Fatal(err)
		}
		return cr
	}
	same := func(what string) {
		t.Helper()
		has := stored()
		for i, at := range manifests(whole) {
			if *at != nil && !sameJSON((*at).Raw, (*manifests(&has)[i]).Raw) {
				t.Errorf("%s: manifest %d is not what it was", what, i)
			}
		}
	}
	var list cellv1.ChangeRequestList
	if err := op.List(ctx, &list); err != nil || !isShort(&list.Items[0]) {
		t.Fatalf("the cache holds it whole: %v", err)
	}
	cr := &list.Items[0]
	stale := cr.DeepCopy()
	cr.Spec.Approval.Reason = "seen"
	if err := op.Update(ctx, cr); err != nil || stored().Spec.Approval.Reason != "seen" {
		t.Errorf("update: %v", err)
	}
	same("update")
	_, _ = shorten(cr)
	cr.Status.Told = "news"
	if err := op.Status().Update(ctx, cr); err != nil || stored().Status.Told != "news" {
		t.Errorf("status: %v", err)
	}
	same("status")
	if err := op.Update(ctx, stale); !apierrors.IsConflict(err) {
		t.Errorf("one read before it changed: %v", err)
	}
	_, _ = shorten(cr)
	if err := annotate(ctx, op, cr, WarnedAnnotation, "x"); err != nil || stored().Annotations[WarnedAnnotation] != "x" {
		t.Errorf("annotate: %v", err)
	}
	same("annotate")
	// A hash that got into something else is no text to save.
	var wrong cellv1.AppSpec
	if err := json.Unmarshal(small.Spec.Manifest.Raw, &wrong); err != nil {
		t.Fatal(err)
	}
	if err := op.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "desk"}, Spec: wrong}); err == nil {
		t.Error("an app with hashes for its files was saved")
	}
	named := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "named"}, Spec: cellv1.ChangeRequestSpec{App: "desk", Reason: "What is cell-long-text:sha256:0000 for?"}}
	if err := op.Create(ctx, named); err != nil {
		t.Errorf("one that only asks about it: %v", err)
	}
	base := stored()
	taken := base.DeepCopy()
	taken.Status.PreviousSpec = small.Status.PreviousSpec
	if err := op.Status().Patch(ctx, taken, client.MergeFrom(&base)); err == nil {
		t.Error("a hash went into a change by a patch")
	}
	copied := small.DeepCopy()
	copied.Name = "copied"
	if err := op.Create(ctx, copied); err == nil {
		t.Error("a change with hashes for its files was saved")
	}

	// Who needs a text finds it.
	r := &DeployReconciler{Client: op, Reader: HistoryReader(kube), Now: time.Now}
	if raw, err := r.held(ctx, &cellv1.DeployBase{Change: "done"}); err != nil || !sameJSON(raw, whole.Spec.Manifest.Raw) {
		t.Errorf("a deploy compares with %d bytes of %d: %v", len(raw), len(whole.Spec.Manifest.Raw), err)
	}
	if got, err := wholeChange(ctx, r.Reader, small); err != nil || size(got) != size(whole) {
		t.Errorf("the whole change has %d bytes of %d: %v", size(got), size(whole), err)
	}

	// Past the cache the past comes in pages, complete and just as short.
	var objs []client.Object
	for i := range 2*pageOfPast + 1 {
		objs = append(objs, made(fmt.Sprintf("change-%03d", i)))
	}
	asked := 0
	var all cellv1.ChangeRequestList
	if err := HistoryReader(pages{fakeClient(objs...), &asked}).List(ctx, &all); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for i := range all.Items {
		names[all.Items[i].Name] = isShort(&all.Items[i])
	}
	if asked != 3 || len(all.Items) != len(objs) || len(names) != len(objs) || !names["change-000"] || !names[fmt.Sprintf("change-%03d", len(objs)-1)] {
		t.Errorf("%d pages with %d changes, want 3 with %d, each short", asked, len(all.Items), len(objs))
	}
}

// longer is s made too long for the cache.
func longer(s string) string { return s + strings.Repeat(" and more of it", longText/10) }
