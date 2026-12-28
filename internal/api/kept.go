package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/rest"
	toolscache "k8s.io/client-go/tools/cache"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// kept is the cluster as the API reads it (E-585). The platform's own
// objects that grow with the cell's age (its changes are megabytes) stay in
// memory, kept current by watches. Only what answers a GET reads them there,
// lists and the event stream, and the passes over the cell that may (E-991).
// Single objects, rights checks and every other request read the cluster
// itself. A list waits for the writes this API made before it, so nobody sees
// the state from before their own change.
type kept struct {
	client.WithWatch
	// own writes these kinds and reads them from memory.
	own    client.Client
	cache  cache.Cache
	log    *slog.Logger
	synced atomic.Bool

	mu    sync.Mutex
	moved map[types.UID]time.Time
	swept time.Time
}

// catchUp is how long a list waits for the memory to hold this API's own
// writes before it asks the cluster instead.
const catchUp = 2 * time.Second

// firstAsk is how long the memory waits before it asks a cluster again that
// did not say how to watch it; each time twice as long, up to a minute.
const firstAsk = time.Second

// replay is how far back an event stream that opens tells what moved: what
// a page read just before it opened may miss it.
const replay = 10 * time.Second

// keptKinds are kept in memory; the API's role may watch each of them
// (deploy/base/api.yaml).
var keptKinds = []client.Object{&cellv1.App{}, &cellv1.ChangeRequest{}, &cellv1.Backup{}, &cellv1.Restore{}, &cellv1.Deploy{},
	&cellv1.Task{}, &cellv1.Agent{}, &cellv1.Alert{}, &cellv1.Request{}}

// keptKind is the kind kept in memory that o is one or a list of, else nil.
func keptKind(o runtime.Object) client.Object {
	switch o.(type) {
	case *cellv1.App, *cellv1.AppList:
		return &cellv1.App{}
	case *cellv1.ChangeRequest, *cellv1.ChangeRequestList:
		return &cellv1.ChangeRequest{}
	case *cellv1.Backup, *cellv1.BackupList:
		return &cellv1.Backup{}
	case *cellv1.Restore, *cellv1.RestoreList:
		return &cellv1.Restore{}
	case *cellv1.Deploy, *cellv1.DeployList:
		return &cellv1.Deploy{}
	case *cellv1.Task, *cellv1.TaskList:
		return &cellv1.Task{}
	case *cellv1.Agent, *cellv1.AgentList:
		return &cellv1.Agent{}
	case *cellv1.Alert, *cellv1.AlertList:
		return &cellv1.Alert{}
	case *cellv1.Request, *cellv1.RequestList:
		return &cellv1.Request{}
	}
	return nil
}

// answersGet marks the context of a GET request whose caller may make it.
type answersGet struct{}

// looksOver marks the context of a pass over the cell that lists from memory
// (E-991): one that only records what it finds, or takes it with a write that
// fails when it changed since.
type looksOver struct{}

// fromMemory tells whether a list for o is one the memory may answer.
func fromMemory(ctx context.Context, o runtime.Object) bool {
	return (ctx.Value(answersGet{}) != nil || ctx.Value(looksOver{}) != nil) && keptKind(o) != nil
}

// Keep connects to the cluster and fills the memory behind it; until that
// is done, and whenever it fails, every read asks the cluster.
func Keep(ctx context.Context, log *slog.Logger, cfg *rest.Config, scheme *runtime.Scheme) (client.WithWatch, error) {
	hc, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, err
	}
	mapper, err := apiutil.NewDynamicRESTMapper(cfg, hc)
	if err != nil {
		return nil, err
	}
	live, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme, HTTPClient: hc, Mapper: mapper})
	if err != nil {
		return nil, err
	}
	k := &kept{WithWatch: live, log: log, moved: map[types.UID]time.Time{}}
	strip := cache.TransformStripManagedFields()
	k.cache, err = cache.New(cfg, cache.Options{Scheme: scheme, HTTPClient: hc, Mapper: mapper, ReaderFailOnMissingInformer: true,
		DefaultTransform: func(in any) (any, error) {
			// What fills the memory was there before; only what comes after moved.
			if k.synced.Load() {
				k.move(in)
			}
			return strip(in)
		}})
	if err != nil {
		return nil, err
	}
	k.own, err = client.New(cfg, client.Options{Scheme: scheme, HTTPClient: hc, Mapper: mapper,
		Cache: &client.CacheOptions{Reader: k.cache, EnableReadYourWritesConsistency: new(true)}})
	if err != nil {
		return nil, err
	}
	go func() {
		// A cluster that does not answer for a moment, or does not know a kind
		// yet, costs the memory only until it does.
		for wait := firstAsk; ; wait = min(2*wait, time.Minute) {
			err := k.watchKinds(ctx)
			if err == nil {
				break
			}
			log.Error("the platform's objects are not kept in memory yet", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
		go func() {
			if k.cache.WaitForCacheSync(ctx) {
				k.synced.Store(true)
				log.Info("the platform's objects are in memory")
			}
		}()
		if err := k.cache.Start(ctx); err != nil {
			k.synced.Store(false)
			log.Error("the platform's objects are no longer kept in memory", "error", err)
		}
	}()
	return k, nil
}

// watchKinds asks for a watch of each kind kept in memory; the cache starts them.
func (k *kept) watchKinds(ctx context.Context) error {
	for _, o := range keptKinds {
		if _, err := k.cache.GetInformer(ctx, o, cache.BlockUntilSynced(false)); err != nil {
			return err
		}
	}
	return nil
}

// Filled waits until the memory behind kube is filled, at most as long as
// ctx lets it: an API that takes requests before that answers slowly, and an
// event stream that opens before it tells of every object there is.
func Filled(ctx context.Context, kube client.WithWatch) bool {
	k, ok := kube.(*kept)
	for ok && !k.synced.Load() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(20 * time.Millisecond):
		}
	}
	return true
}

// remembers tells whether o, or a list of it, is read from memory for ctx.
func (k *kept) remembers(ctx context.Context, o runtime.Object) bool {
	return k.synced.Load() && fromMemory(ctx, o)
}

// List reads whole lists and those by label from memory, by name as the
// cluster answers them.
func (k *kept) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	o := (&client.ListOptions{}).ApplyOptions(opts)
	if !k.remembers(ctx, list) || o.FieldSelector != nil || o.Limit != 0 || o.Continue != "" || o.Raw != nil {
		return k.WithWatch.List(ctx, list, opts...)
	}
	wait, cancel := context.WithTimeout(ctx, catchUp)
	defer cancel()
	if err := k.own.List(wait, list, opts...); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		k.log.Warn("read from the cluster instead of from memory", "list", list, "error", err)
		return k.WithWatch.List(ctx, list, opts...)
	}
	items, err := meta.ExtractList(list)
	if err != nil {
		return err
	}
	slices.SortFunc(items, func(a, b runtime.Object) int {
		return strings.Compare(a.(client.Object).GetName(), b.(client.Object).GetName())
	})
	return meta.SetList(list, items)
}

// Watch tells what moves in memory, so no event comes before a list shows
// what it tells of. It starts with what moved a moment ago, not with every
// object there is.
func (k *kept) Watch(ctx context.Context, list client.ObjectList, opts ...client.ListOption) (watch.Interface, error) {
	if !k.remembers(ctx, list) || len(opts) > 0 {
		return k.WithWatch.Watch(ctx, list, opts...)
	}
	inf, err := k.cache.GetInformer(ctx, keptKind(list))
	if err != nil {
		return nil, err
	}
	out := make(chan watch.Event)
	w := watch.NewProxyWatcher(out)
	send := func(t watch.EventType, o any) {
		if gone, ok := o.(toolscache.DeletedFinalStateUnknown); ok {
			o = gone.Obj
		}
		select {
		case out <- watch.Event{Type: t, Object: o.(runtime.Object)}:
		case <-w.StopChan():
		case <-ctx.Done():
		}
	}
	reg, err := inf.AddEventHandler(toolscache.ResourceEventHandlerDetailedFuncs{
		AddFunc: func(o any, initial bool) {
			if !initial || k.lately(o.(client.Object).GetUID()) {
				send(watch.Added, o)
			}
		},
		UpdateFunc: func(was, o any) {
			if was.(client.Object).GetResourceVersion() != o.(client.Object).GetResourceVersion() {
				send(watch.Modified, o)
			}
		},
		DeleteFunc: func(o any) { send(watch.Deleted, o) },
	})
	if err != nil {
		return nil, err
	}
	go func() {
		select {
		case <-w.StopChan():
		case <-ctx.Done():
		}
		_ = inf.RemoveEventHandler(reg) // fails only when the memory itself ended
	}()
	return w, nil
}

// move notes that an object came in, before the memory shows it.
func (k *kept) move(in any) {
	o, ok := in.(client.Object)
	if !ok {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if now.Sub(k.swept) > replay {
		k.swept = now
		for uid, at := range k.moved {
			if now.Sub(at) > replay {
				delete(k.moved, uid)
			}
		}
	}
	k.moved[o.GetUID()] = now
}

func (k *kept) lately(uid types.UID) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return time.Since(k.moved[uid]) < replay
}

// codeUpdating: an update is at the cell's data, and nothing of the call was
// done. The same call works in a moment; the console repeats it.
const codeUpdating = "updating"

// updating answers a call that would change something meanwhile. One that had
// begun is not repeated blindly: a part of it may be done.
func updating(begun bool) *Error {
	if begun {
		return errorf(http.StatusServiceUnavailable, "The platform updates itself right now | The update began in the middle of this. A part of it may be done, and the rest is not. Your apps keep running. | Look in a minute what is missing, and do that again.")
	}
	e := errorf(http.StatusServiceUnavailable, "The platform updates itself right now | For less than a minute nothing can be changed, so that nothing gets lost on the way. Your apps keep running. | Try again in a minute.")
	e.Code, e.Retry = codeUpdating, 3*time.Second
	return e
}

// inCall marks the context of a call with what closes once it is answered.
type inCall struct{}

// asCall marks the calls that next answers.
func asCall(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answered := make(chan struct{})
		defer close(answered)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), inCall{}, answered)))
	})
}

// someoneWaits tells whether ctx is that of a call without its answer yet.
func someoneWaits(ctx context.Context) bool {
	answered, ok := ctx.Value(inCall{}).(chan struct{})
	if !ok {
		return false
	}
	select {
	case <-answered:
		return false
	default:
		return true
	}
}

// heldAgain is how long what waits for the end of an update waits before it
// looks again; a variable for the tests.
var heldAgain = time.Second

// free waits until no update is at what the cell stores (E-1580). A call hears
// at once that one is, since somebody waits for its answer. What the API does
// by itself waits. A move into the cell, which takes hours, would end as failed
// otherwise, where the API after this one goes on with it. And a pass that could
// not note whom it told would tell them again in each round.
func (k *kept) free(ctx context.Context) error {
	for {
		err := format.Held(ctx, k.WithWatch)
		if !errors.Is(err, format.ErrHeld) || someoneWaits(ctx) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(heldAgain):
		}
	}
}

// writer writes o: what is kept in memory through own, so a list after it
// waits until the memory holds it. A dry run writes nothing to wait for. While
// an update is at what the cell stores, nothing of it is written (E-1580).
func (k *kept) writer(ctx context.Context, o client.Object, dry []string) (client.Client, error) {
	if len(dry) > 0 {
		return k.WithWatch, nil
	}
	kind, err := k.GroupVersionKindFor(o)
	if err != nil {
		return nil, err
	}
	setting := kind.Group == "" && (kind.Kind == "ConfigMap" || kind.Kind == "Secret") && o.GetNamespace() == cell.SystemNamespace
	if kind.Group == cellv1.GroupVersion.Group || setting {
		if err := k.free(ctx); err != nil {
			return nil, err
		}
	}
	if !k.synced.Load() || keptKind(o) == nil {
		return k.WithWatch, nil
	}
	return k.own, nil
}

func (k *kept) Create(ctx context.Context, o client.Object, opts ...client.CreateOption) error {
	c, err := k.writer(ctx, o, (&client.CreateOptions{}).ApplyOptions(opts).DryRun)
	if err != nil {
		return err
	}
	return c.Create(ctx, o, opts...)
}

func (k *kept) Update(ctx context.Context, o client.Object, opts ...client.UpdateOption) error {
	c, err := k.writer(ctx, o, (&client.UpdateOptions{}).ApplyOptions(opts).DryRun)
	if err != nil {
		return err
	}
	return c.Update(ctx, o, opts...)
}

func (k *kept) Patch(ctx context.Context, o client.Object, p client.Patch, opts ...client.PatchOption) error {
	c, err := k.writer(ctx, o, (&client.PatchOptions{}).ApplyOptions(opts).DryRun)
	if err != nil {
		return err
	}
	return c.Patch(ctx, o, p, opts...)
}

func (k *kept) Delete(ctx context.Context, o client.Object, opts ...client.DeleteOption) error {
	c, err := k.writer(ctx, o, (&client.DeleteOptions{}).ApplyOptions(opts).DryRun)
	if err != nil {
		return err
	}
	return c.Delete(ctx, o, opts...)
}

func (k *kept) Status() client.SubResourceWriter {
	return keptStatus{SubResourceWriter: k.WithWatch.Status(), k: k}
}

type keptStatus struct {
	client.SubResourceWriter
	k *kept
}

func (s keptStatus) Update(ctx context.Context, o client.Object, opts ...client.SubResourceUpdateOption) error {
	c, err := s.k.writer(ctx, o, (&client.SubResourceUpdateOptions{}).ApplyOptions(opts).DryRun)
	if err != nil {
		return err
	}
	return c.Status().Update(ctx, o, opts...)
}

func (s keptStatus) Patch(ctx context.Context, o client.Object, p client.Patch, opts ...client.SubResourcePatchOption) error {
	c, err := s.k.writer(ctx, o, (&client.SubResourcePatchOptions{}).ApplyOptions(opts).DryRun)
	if err != nil {
		return err
	}
	return c.Status().Patch(ctx, o, p, opts...)
}
