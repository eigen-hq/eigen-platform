package controller

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// stopped tells whether app runs no pod: an assistant its person paused, any
// assistant while an admin switched them off (E-506), and one whose person
// reads mail nowhere: it could neither write them nor hear them (E-953). Nor
// does one that is signed out of their account: it reaches nothing, and would
// write them so every morning (E-1600).
func (r *AppReconciler) stopped(ctx context.Context, app *cellv1.App) (bool, error) {
	if !app.Spec.IsAssistant() || app.Spec.AssistantPaused() {
		return app.Spec.AssistantPaused(), nil
	}
	s, err := cell.LoadAssistants(ctx, r)
	if err != nil || s.Off {
		return s.Off, err
	}
	domain, err := r.mailDomain(ctx)
	if err != nil {
		return false, err
	}
	p, err := r.personOf(ctx, app, domain)
	if err != nil || !p.reads {
		return true, err
	}
	in, err := r.signedIn(ctx, app, p)
	return !in, err
}

// rolledOut reports whether d runs as many pods of its current template as
// it asks for, all available, with no pod of an older one left (E-523).
func rolledOut(d *appsv1.Deployment) bool {
	return health.DeploymentProblem(*d) == ""
}

// loginLeaving reports whether a login proxy pod of ns is still shutting
// down. One past its time is on a machine that does not answer: it serves
// nobody, so nothing waits for it.
func (r *AppReconciler) loginLeaving(ctx context.Context, ns string) (bool, error) {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(ns), client.MatchingLabels{componentLabel: loginProxy}); err != nil {
		return false, err
	}
	return slices.ContainsFunc(pods.Items, func(p corev1.Pod) bool {
		return p.DeletionTimestamp != nil && r.now().Before(p.DeletionTimestamp.Time)
	}), nil
}

func (r *AppReconciler) ensureWorkload(ctx context.Context, app *cellv1.App, cfg cell.Config, data map[string]any, dns *corev1.PodDNSConfig) (bool, string, error) {
	src := app.Spec.Source
	// Pods restart when people enter a credential anew, and when the
	// certificate the app ends TLS with is renewed (E-442).
	restart := map[string]string{}
	for key, annotation := range map[string]string{"credentials": cellv1.AnnotationCredentialsVersion, "certificate": cellv1.AnnotationCertificateVersion} {
		if c, ok := data[key].(map[string]any); ok {
			if v, _ := c["version"].(string); v != "" {
				restart[annotation] = v
			}
		}
	}
	// An optional need that arrives or goes restarts it (E-444).
	if len(app.Spec.Needs.Optional) > 0 {
		var has []string
		for _, n := range app.Spec.Needs.Optional {
			if !slices.ContainsFunc(app.Status.Without, func(w cellv1.Without) bool { return w.Need == n }) {
				has = append(has, n)
			}
		}
		restart[cellv1.AnnotationNeeds] = "has:" + strings.Join(has, ",")
	}
	// What it sends out at most (E-541): the CNI's bandwidth plugin shapes
	// the traffic of each pod, a chart's too.
	if of := app.Status.FromCell; of != nil && of.Bandwidth > 0 {
		restart[egressBandwidth] = fmt.Sprintf("%dM", of.Bandwidth)
	}
	if src.Image != nil {
		img, err := cell.Render(*src.Image, data)
		if err != nil {
			return false, unfilled + cell.CauseDetails + err.Error(), nil
		}
		bridge := ""
		if cell.InDomain(cfg.Domain, "localhost") {
			bridge = r.BridgeImage
		}
		routed, err := r.routedPorts(ctx, app)
		if err != nil {
			return false, "", err
		}
		// An assistant that is stopped runs no pod (E-506).
		w, stop := app, false
		if stop, err = r.stopped(ctx, app); err != nil {
			return false, "", err
		} else if stop && !app.Spec.AssistantPaused() {
			w = app.DeepCopy()
			w.Spec.Assistant.Paused = true
		}
		objs := imageWorkload(w, img, bridge, restart, routed)
		withRelayDNS(objs, dns)
		applied, err := r.apply(ctx, objs...)
		if err != nil {
			return false, "", err
		}
		app.Status.WorkloadGeneration = app.Generation
		if stop {
			return true, "", nil
		}
		var d appsv1.Deployment
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(applied, "Deployment").Object, &d); err != nil {
			return false, "", err
		}
		if s := d.Status; !rolledOut(&d) {
			return false, fmt.Sprintf("deployment rolling out: %d updated, %d available", s.UpdatedReplicas, s.AvailableReplicas), nil
		}
		return true, "", nil
	}
	helm, err := cell.Render(*src.Helm, data)
	if err != nil {
		return false, unfilled + cell.CauseDetails + err.Error(), nil
	}
	objs, err := helmWorkload(app, helm, restart, dns)
	if err != nil {
		return false, err.Error(), nil
	}
	applied, err := r.apply(ctx, objs...)
	if err != nil {
		return false, "", err
	}
	source := findKind(applied, "OCIRepository")
	if source == nil {
		source = findKind(applied, "HelmRepository")
	}
	if err := r.deleteOtherSources(ctx, app, source.GetName()); err != nil {
		return false, "", err
	}
	// Only a release Flux deployed for the current spec shows the workloads
	// carry it; a failed upgrade may have left the old templates in place.
	ready, msg, err := helmReady(source, findKind(applied, "HelmRelease"), helm.Version)
	if ready {
		app.Status.WorkloadGeneration = app.Generation
	}
	return ready, msg, err
}

// deleteOtherSources removes chart sources the app no longer uses.
func (r *AppReconciler) deleteOtherSources(ctx context.Context, app *cellv1.App, keep string) error {
	for _, gvk := range []schema.GroupVersionKind{gvkOCIRepo, gvkHelmRepo} {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
		if err := r.List(ctx, list, client.InNamespace(Namespace(app.Name)), client.MatchingLabels{cellv1.LabelApp: app.Name}); err != nil {
			return err
		}
		for i := range list.Items {
			if o := &list.Items[i]; o.GetName() != keep {
				if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
					return err
				}
			}
		}
	}
	return nil
}

// helmReady requires the chart source and the release to be reconciled for
// their current specs and the latest deployed release to be the desired
// chart: a new OCI chart version or repository changes only the source, not
// the HelmRelease. For OCI sources the deployed chart must also come from
// the source's current artifact (Flux puts its digest into the version as
// build metadata, 1.2.3+<digest prefix>).
func helmReady(source, hr *unstructured.Unstructured, chartVersion string) (bool, string, error) {
	// Flux records a generation as observed once it is done with it (ready,
	// failed or stalled), so the field is absent before its first pass.
	for _, u := range []*unstructured.Unstructured{source, hr} {
		if observed, _, _ := unstructured.NestedInt64(u.Object, "status", "observedGeneration"); observed < u.GetGeneration() {
			return false, fmt.Sprintf("%s%s generation %d not done yet", fluxPrefix, u.GetKind(), u.GetGeneration()), nil
		}
	}
	if ready, msg, err := readyCondition(source); err != nil || !ready {
		return false, "chart source: " + msg, err
	}
	if ready, msg, err := readyCondition(hr); err != nil || !ready {
		return ready, msg, err
	}
	history, _, _ := unstructured.NestedSlice(hr.Object, "status", "history")
	if len(history) == 0 {
		return false, "no Helm release yet", nil
	}
	latest, _ := history[0].(map[string]any)
	deployedVersion, digest, _ := strings.Cut(fmt.Sprint(latest["chartVersion"]), "+")
	if deployedVersion != chartVersion || latest["status"] != "deployed" {
		return false, fmt.Sprintf("Helm release has chart %v (%v), want %s", latest["chartVersion"], latest["status"], chartVersion), nil
	}
	if source.GetKind() == "OCIRepository" {
		revision, _, _ := unstructured.NestedString(source.Object, "status", "artifact", "revision")
		_, artifact, _ := strings.Cut(revision, "@sha256:")
		if digest == "" || artifact == "" || !strings.HasPrefix(artifact, digest) {
			return false, fmt.Sprintf("deployed chart %v is not the source artifact %s", latest["chartVersion"], revision), nil
		}
	}
	return true, "", nil
}

// readyCondition reads status.conditions[Ready] of any resource. A status
// or condition written for an older generation does not count.
func readyCondition(u *unstructured.Unstructured) (bool, string, error) {
	if observed, found, _ := unstructured.NestedInt64(u.Object, "status", "observedGeneration"); found && observed < u.GetGeneration() {
		return false, fmt.Sprintf("%s generation %d not observed yet", u.GetKind(), u.GetGeneration()), nil
	}
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, raw := range conds {
		c, _ := raw.(map[string]any)
		if c["type"] != "Ready" {
			continue
		}
		// Some controllers (cert-manager) record the generation per condition.
		if observed, found, _ := unstructured.NestedInt64(c, "observedGeneration"); found && observed < u.GetGeneration() {
			return false, fmt.Sprintf("%s generation %d not observed yet", u.GetKind(), u.GetGeneration()), nil
		}
		if c["status"] == "True" {
			return true, fmt.Sprint(c["message"]), nil
		}
		return false, cmp.Or(failedIssuing(conds), fmt.Sprint(c["message"])), nil
	}
	return false, u.GetKind() + " not ready yet", nil
}

// failedIssuing is why cert-manager's last try to issue a certificate
// failed, such as the authority's rate limit, "" while none failed: its
// Ready condition then only says the Secret does not exist yet.
func failedIssuing(conds []any) string {
	for _, raw := range conds {
		if c, _ := raw.(map[string]any); c["type"] == "Issuing" && c["reason"] == "Failed" {
			return strings.TrimSpace(fmt.Sprint(c["message"]))
		}
	}
	return ""
}

func (r *AppReconciler) probe(ctx context.Context, url, host string) error {
	if r.Probe != nil {
		return r.Probe(ctx, url, host)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Host = host
	req.Header.Set("X-Forwarded-Proto", "https")
	// Asked anew each time: a connection kept from the last check still leads
	// to what the pod replaced, and says the new one is well.
	req.Close = true
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode) // probeAnswered
	}
	return nil
}
