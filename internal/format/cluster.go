package format

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

const (
	systemNamespace = "cell-system"
	// noted is the ConfigMap with the format of the cell's data.
	noted = "cell-format"
	// formatKey is that format, beforeKey the one the kept originals have,
	// runningKey is there while an update writes.
	formatKey  = "format"
	beforeKey  = "before"
	runningKey = "running"
	// originals names the Secrets with the documents as they were before the
	// last update of the format, gzipped JSON in parts: the way back.
	originals = "cell-format-before"
	partBytes = 900 << 10
)

var labelOriginals = cellv1.GroupVersion.Group + "/format-before"

// writers are the Deployments that write the cell's objects. The installer
// makes them again from its release, right after (deploy/bootstrap.sh).
var writers = []string{"cell-operator", "cell-api"}

// Update brings the cell's data into this release's format: up from an
// older one, or back from a newer one by the originals the newer release
// kept, when an update failed and the release before runs again (E-180). It
// runs before the release's CRDs and programs are installed: the API
// server hides a field its CRD no longer names, also one still stored. A
// run that was cut off is taken up by the next.
func Update(ctx context.Context, c client.Client, log func(string, ...any)) error {
	return update(ctx, c, steps, log)
}

func update(ctx context.Context, c client.Client, steps [][]Change, log func(string, ...any)) error {
	u := updater{c: c, log: log, to: First + len(steps)}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}}
	err := c.Get(ctx, client.ObjectKeyFromObject(cm), cm)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	isNew := err != nil
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	at := func(key string) (int, error) {
		n, err := strconv.Atoi(cm.Data[key])
		if err != nil {
			return 0, fmt.Errorf("configmap %s: %s %q is no format", noted, key, cm.Data[key])
		}
		return n, nil
	}
	save := func(data map[string]string) error {
		cm.Data = data
		if isNew {
			isNew = false
			return c.Create(ctx, cm)
		}
		return c.Update(ctx, cm)
	}
	if isNew {
		crd, err := u.crd(ctx, "apps")
		if err != nil {
			return err
		}
		if crd == nil {
			// A new cell: nothing is stored yet.
			return save(map[string]string{formatKey: strconv.Itoa(u.to)})
		}
		cm.Data[formatKey] = strconv.Itoa(First)
	}
	from, err := at(formatKey)
	if err != nil {
		return err
	}
	var docs []doc
	switch {
	case cm.Data[runningKey] != "" || from > u.to:
		if from, err = at(beforeKey); err != nil {
			return err
		}
		if from > u.to {
			return fmt.Errorf("the cell's data has format %s and this release reads up to %d: install the newer release again", cm.Data[formatKey], u.to)
		}
		if docs, err = u.kept(ctx); err != nil {
			return err
		}
		log("the data goes back to format %d first (%d objects)", from, len(docs))
		if err := u.stop(ctx); err != nil {
			return err
		}
	case from == u.to:
		if !isNew {
			return nil
		}
		return save(cm.Data)
	default:
		if !u.pending(steps[from-First:]) {
			// Nothing of these steps is stored in the cluster.
			return save(map[string]string{formatKey: strconv.Itoa(u.to)})
		}
		if err := u.stop(ctx); err != nil {
			return err
		}
		if docs, err = u.read(ctx, steps[from-First:]); err != nil {
			return err
		}
		if err := u.keep(ctx, docs, from); err != nil {
			return err
		}
	}
	if err := save(map[string]string{formatKey: cm.Data[formatKey], beforeKey: strconv.Itoa(from), runningKey: strconv.Itoa(u.to)}); err != nil {
		return err
	}
	for _, d := range docs {
		if err := d.convert(steps[from-First:]); err != nil {
			return err
		}
		if err := u.write(ctx, d); err != nil {
			return fmt.Errorf("%s %s: %w", d.Kind, d.name(), err)
		}
	}
	log("%d objects have format %d now", len(docs), u.to)
	done := map[string]string{formatKey: strconv.Itoa(u.to)}
	if from != u.to {
		done[beforeKey] = strconv.Itoa(from)
	}
	return save(done)
}

type updater struct {
	c   client.Client
	log func(string, ...any)
	to  int
}

// doc is a stored object: of the cell's API (Resource names it), or a
// ConfigMap or Secret of the system namespace.
type doc struct {
	Kind     string         `json:"kind"`
	Resource string         `json:"resource,omitempty"`
	Object   map[string]any `json:"object"`
}

func (d *doc) name() string { return (&unstructured.Unstructured{Object: d.Object}).GetName() }

// convert runs steps on the object and leaves it as the API server would
// hand it out.
func (d *doc) convert(steps [][]Change) error {
	var err error
	if d.Resource == "" {
		err = setting(steps, d.Kind, d.name(), d.Object)
	} else {
		err = convert(steps, d.Kind, d.Object)
	}
	if err != nil {
		return err
	}
	raw, err := json.Marshal(d.Object)
	if err != nil {
		return err
	}
	d.Object = nil
	return json.Unmarshal(raw, &d.Object)
}

// stored is a kind of the cell's API with its resource.
type stored struct{ kind, resource string }

// kinds are the kinds of the cell's API whose objects steps may change.
func (u updater) kinds(ctx context.Context, steps [][]Change) ([]stored, error) {
	var crds unstructured.UnstructuredList
	crds.SetGroupVersionKind(crdKind.GroupVersion().WithKind("CustomResourceDefinitionList"))
	if err := u.c.List(ctx, &crds); err != nil {
		return nil, err
	}
	var out []stored
	for _, crd := range crds.Items {
		group, _, _ := unstructured.NestedString(crd.Object, "spec", "group")
		kind, _, _ := unstructured.NestedString(crd.Object, "spec", "names", "kind")
		resource, _, _ := unstructured.NestedString(crd.Object, "spec", "names", "plural")
		if group == cellv1.GroupVersion.Group && (touches(steps, kind) || kind == "Agent" && touches(steps, Operation) || embedded[kind] != nil && touches(steps, "App")) {
			out = append(out, stored{kind, resource})
		}
	}
	return out, nil
}

// settings are the ConfigMaps and Secrets steps name, as kind/name.
func settings(steps [][]Change) []string {
	names := map[string]bool{}
	for _, s := range steps {
		for _, c := range s {
			if p := strings.Split(c.Kind, "/"); len(p) > 1 && (p[0] == "ConfigMap" || p[0] == "Secret") {
				names[p[0]+"/"+p[1]] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(names))
}

// pending tells whether steps change anything a cluster stores.
func (u updater) pending(steps [][]Change) bool {
	for _, s := range steps {
		for _, c := range s {
			if c.Kind != Settings && c.Kind != Base && !strings.HasPrefix(c.Kind, "export/") {
				return true
			}
		}
	}
	return false
}

// read gives the stored documents steps change, as they are stored.
func (u updater) read(ctx context.Context, steps [][]Change) ([]doc, error) {
	kinds, err := u.kinds(ctx, steps)
	if err != nil {
		return nil, err
	}
	var all []doc
	for _, k := range kinds {
		var list unstructured.UnstructuredList
		list.SetGroupVersionKind(cellv1.GroupVersion.WithKind(k.kind + "List"))
		if err := u.c.List(ctx, &list); err != nil {
			return nil, err
		}
		for _, o := range list.Items {
			all = append(all, doc{Kind: k.kind, Resource: k.resource, Object: o.Object})
		}
	}
	for _, s := range settings(steps) {
		kind, name, _ := strings.Cut(s, "/")
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind(kind))
		err := u.c.Get(ctx, client.ObjectKey{Namespace: systemNamespace, Name: name}, o)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		all = append(all, doc{Kind: kind, Object: o.Object})
	}
	var changed []doc
	for _, d := range all {
		now := doc{Kind: d.Kind, Resource: d.Resource, Object: (&unstructured.Unstructured{Object: d.Object}).DeepCopy().Object}
		if err := now.convert(steps); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(plainNumbers(d.Object), now.Object) {
			changed = append(changed, d)
		}
	}
	return changed, nil
}

// plainNumbers is v as encoding/json reads it, whose numbers are floats.
func plainNumbers(v map[string]any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return v
	}
	return out
}

// keep writes docs into Secrets before anything changes.
func (u updater) keep(ctx context.Context, docs []doc, from int) error {
	if err := u.c.DeleteAllOf(ctx, &corev1.Secret{}, client.InNamespace(systemNamespace), client.HasLabels{labelOriginals}); err != nil {
		return err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(docs); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	n := 0
	for part := range slices.Chunk(buf.Bytes(), partBytes) {
		if err := u.c.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: fmt.Sprintf("%s-%04d", originals, n), Labels: map[string]string{labelOriginals: strconv.Itoa(from)}},
			Data:       map[string][]byte{"part": part},
		}); err != nil {
			return err
		}
		n++
	}
	return nil
}

// kept reads them back.
func (u updater) kept(ctx context.Context) ([]doc, error) {
	var list corev1.SecretList
	if err := u.c.List(ctx, &list, client.InNamespace(systemNamespace), client.HasLabels{labelOriginals}); err != nil {
		return nil, err
	}
	if len(list.Items) == 0 {
		return nil, fmt.Errorf("the secrets %s-* with the data from before the update are gone", originals)
	}
	slices.SortFunc(list.Items, func(a, b corev1.Secret) int { return strings.Compare(a.Name, b.Name) })
	var buf bytes.Buffer
	for _, s := range list.Items {
		buf.Write(s.Data["part"])
	}
	zr, err := gzip.NewReader(&buf)
	if err != nil {
		return nil, fmt.Errorf("the secrets %s-*: %w", originals, err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("the secrets %s-*: %w", originals, err)
	}
	var docs []doc
	return docs, json.Unmarshal(raw, &docs)
}

// stop ends the programs that write the cell's objects. Their Deployments
// go, not only their pods: the operator would start the API of the release
// before again (E-621), which drops the fields it does not know.
func (u updater) stop(ctx context.Context) error {
	for _, name := range writers {
		d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: name}}
		if err := u.c.Delete(ctx, d, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	err := wait.PollUntilContextTimeout(ctx, time.Second, 2*time.Minute, true, func(ctx context.Context) (bool, error) {
		for _, name := range writers {
			var pods corev1.PodList
			if err := u.c.List(ctx, &pods, client.InNamespace(systemNamespace), client.MatchingLabels{"app.kubernetes.io/name": name}); err != nil {
				return false, err
			}
			if len(pods.Items) > 0 {
				return false, nil
			}
		}
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("stopping %s: %w", strings.Join(writers, " and "), err)
	}
	return nil
}

var crdKind = schema.GroupVersionKind{Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition"}

// crd reads the CRD of a resource of the cell's API, nil without one.
func (u updater) crd(ctx context.Context, resource string) (*unstructured.Unstructured, error) {
	crd := &unstructured.Unstructured{}
	crd.SetGroupVersionKind(crdKind)
	err := u.c.Get(ctx, client.ObjectKey{Name: resource + "." + cellv1.GroupVersion.Group}, crd)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	return crd, err
}

// open makes the resource's CRD take any field: neither the schema that is
// installed nor the one to come fits both forms, and its rules on what may
// change would refuse the step. The installer applies the release's CRDs
// right after.
func (u updater) open(ctx context.Context, resource string) error {
	crd, err := u.crd(ctx, resource)
	if err != nil {
		return err
	}
	if crd == nil {
		return fmt.Errorf("no CRD %s", resource)
	}
	versions, _, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
	if err != nil {
		return err
	}
	loose := map[string]any{"openAPIV3Schema": map[string]any{"type": "object", "x-kubernetes-preserve-unknown-fields": true}}
	change := false
	for _, v := range versions {
		if m, ok := v.(map[string]any); ok && !reflect.DeepEqual(m["schema"], loose) {
			m["schema"], change = loose, true
		}
	}
	if !change {
		return nil
	}
	if err := unstructured.SetNestedSlice(crd.Object, versions, "spec", "versions"); err != nil {
		return err
	}
	return u.c.Update(ctx, crd)
}

var errNotTaken = errors.New("the API server did not take the new form")

// write puts the document in place of the stored one. The API server needs
// a moment to know an opened CRD: until then it drops what it does not know,
// so what it answers is compared and the write tried again.
func (u updater) write(ctx context.Context, d doc) error {
	if d.Resource != "" {
		if err := u.open(ctx, d.Resource); err != nil {
			return err
		}
	}
	want := &unstructured.Unstructured{Object: d.Object}
	last := errNotTaken
	err := wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, time.Minute, true, func(ctx context.Context) (bool, error) {
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(want.GroupVersionKind())
		err := u.c.Get(ctx, client.ObjectKeyFromObject(want), o)
		if apierrors.IsNotFound(err) {
			return true, nil // gone since
		}
		if err != nil {
			return false, err
		}
		put := func(keys ...string) {
			for _, k := range keys {
				if v, ok := want.Object[k]; ok {
					o.Object[k] = v
				} else {
					delete(o.Object, k)
				}
			}
		}
		took := func(keys ...string) bool {
			got := plainNumbers(o.Object)
			for _, k := range keys {
				if !reflect.DeepEqual(got[k], plainNumbers(want.Object)[k]) {
					return false
				}
			}
			return true
		}
		main := []string{"spec", "data"}
		o.SetLabels(want.GetLabels())
		o.SetAnnotations(want.GetAnnotations())
		put(main...)
		if last = u.c.Update(ctx, o); last != nil {
			return false, nil
		}
		if last = errNotTaken; !took(main...) {
			return false, nil
		}
		if d.Resource == "" || took("status") {
			return true, nil
		}
		put("status")
		if last = u.c.Status().Update(ctx, o); last != nil {
			return false, nil
		}
		if last = errNotTaken; !took("status") {
			return false, nil
		}
		return true, nil
	})
	if wait.Interrupted(err) {
		return last
	}
	return err
}
