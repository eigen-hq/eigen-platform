package controller

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The first sign-in of an app (E-420), once it passed its health check:
// the operator takes over whatever the app hands its first admin into the
// Secret cell.SignInSecret. Ways password and default come from the
// manifest; file and command run in the app's container; what it prints
// as it starts (log) and what its chart writes (secret) are found by rule,
// for every app, whichever way it names.
const (
	// signInSettle is how long a container runs before its log is read:
	// an app prints what it hands people as it starts.
	signInSettle = time.Minute
	// signInLogHead is how much of the start of each log it reads.
	signInLogHead = 256 << 10
	// The setup command gets this many tries, this far apart.
	signInTries = 3
	signInRetry = 5 * time.Minute
	signInRun   = 2 * time.Minute
	// signInFileEvery is how often a file not there yet is read again.
	signInFileEvery = time.Minute
	// signInFileMax is the most of a file read as a password.
	signInFileMax = 4 << 10
	// signInReset is the source of a password the platform set (E-635).
	signInReset = "reset"
)

// signInData is what templates see as {{ .firstSignIn.* }}: the person who
// installed the app as its first admin's login, "admin" when nobody is
// known, and an address of the cell for them. ponytail: the cell's address,
// not the one in the identity; read the identity when an app mails it.
func signInData(app *cellv1.App, domain string) map[string]any {
	login := cmp.Or(app.Annotations[cellv1.AnnotationInstalledBy], app.Spec.Owner, "admin")
	return map[string]any{"login": login, "email": login + "@" + domain}
}

func (r *AppReconciler) ensureFirstSignIn(ctx context.Context, app *cellv1.App, data map[string]any) error {
	ns := Namespace(app.Name)
	var have corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: cell.SignInSecret}, &have); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	var st cell.SignIn
	if raw := have.Data[cell.SignInKey]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &st); err != nil {
			return fmt.Errorf("secret %s: %w", cell.SignInSecret, err)
		}
	}
	// A password the platform set since is the only one that counts: what
	// the manifest, the logs and the app's files still say is the old one.
	if slices.ContainsFunc(st.Values, func(v cell.SignInValue) bool { return v.Source == signInReset }) {
		return nil
	}
	was, err := json.Marshal(st)
	if err != nil {
		return err
	}
	f := app.Spec.FirstSignIn
	if f == nil {
		f = &cellv1.FirstSignIn{}
	}
	container := cmp.Or(f.Container, "app")
	login, problem := "", ""
	if f.Login != "" {
		if login, err = cell.Render(f.Login, data); err != nil {
			problem = "What is noted about the first sign-in cannot be read: " + err.Error()
		}
	}
	// What the manifest gives is taken anew each time; what was found
	// stays, so a restart or a rotated log loses nothing.
	values := slices.DeleteFunc(st.Values, func(v cell.SignInValue) bool {
		return v.Source == "password" || v.Source == "default" || v.Source == "secret" || v.Source == "command"
	})
	found := func(source string) bool {
		return slices.ContainsFunc(values, func(v cell.SignInValue) bool { return v.Source == source })
	}
	add := func(v cell.SignInValue) {
		if v.Value != "" && !slices.ContainsFunc(values, func(o cell.SignInValue) bool { return o.Value == v.Value }) {
			values = append(values, v)
		}
	}

	var again time.Time // when to try once more
	switch f.Way {
	case "password", "command":
		var s corev1.Secret
		if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: "secret-" + f.Secret}, &s); err != nil {
			return err
		}
		if f.Way == "command" {
			p, err := r.runSetup(ctx, app, f, container, &st)
			if err != nil {
				return err
			}
			if p != "" {
				problem = p
				if st.TriedAt == nil {
					again = r.now()
				} else if st.Tries < signInTries {
					again = st.TriedAt.Add(signInRetry)
				}
			}
		}
		if f.Way == "password" || st.Ran {
			add(cell.SignInValue{PrintedValue: cell.PrintedValue{Label: "Password", Value: string(s.Data["password"])}, Login: login, Source: f.Way})
		}
	case "default":
		add(cell.SignInValue{PrintedValue: cell.PrintedValue{Label: "Default password", Value: f.Password}, Login: login, Source: "default"})
	case "file":
		switch {
		case found("file"):
		case st.TriedAt != nil && r.now().Sub(*st.TriedAt) < signInFileEvery:
			problem, again = cmp.Or(problem, st.Problem), st.TriedAt.Add(signInFileEvery)
		default:
			v, p, err := r.readFile(ctx, app, f, container)
			if err != nil {
				return err
			}
			at := r.now()
			st.TriedAt = &at
			if p != "" {
				problem, again = p, at.Add(signInFileEvery)
			}
			v.Login = login
			add(v)
		}
	}
	logged, err := r.printed(ctx, app)
	if err != nil {
		return err
	}
	if len(logged) > 0 {
		// The newest start's values replace the earlier ones; a log that
		// lost them (rotated, a new pod) keeps what was found.
		values = slices.DeleteFunc(values, func(v cell.SignInValue) bool { return v.Source == "log" })
		for _, v := range logged {
			add(v)
		}
	}
	made, err := r.chartSecrets(ctx, app)
	if err != nil {
		return err
	}
	for _, v := range made {
		add(v)
	}

	st.Values, st.Problem = values, problem
	if !again.IsZero() {
		r.calm.by(app.Name, again)
	}
	now, err := json.Marshal(st)
	if err != nil || bytes.Equal(now, was) && have.Name != "" {
		return err
	}
	if have.Name == "" {
		return r.Create(ctx, &corev1.Secret{ObjectMeta: meta(app, cell.SignInSecret), Type: corev1.SecretTypeOpaque,
			Data: map[string][]byte{cell.SignInKey: now}})
	}
	have.Data = map[string][]byte{cell.SignInKey: now}
	return r.Update(ctx, &have)
}

// runSetup runs the manifest's setup command once it is due: never again
// after one ended well, at most signInTries times, signInRetry apart. It
// says what went wrong, if anything.
func (r *AppReconciler) runSetup(ctx context.Context, app *cellv1.App, f *cellv1.FirstSignIn, container string, st *cell.SignIn) (string, error) {
	if st.Ran {
		return "", nil
	}
	if st.Tries >= signInTries {
		return fmt.Sprintf("The setup command failed %d times, so the platform stopped trying. Ask the agent why: it reads the app's logs.", st.Tries), nil
	}
	if st.TriedAt != nil && r.now().Sub(*st.TriedAt) < signInRetry {
		return fmt.Sprintf("The setup command failed (try %d of %d); the platform tries again in a few minutes.", st.Tries, signInTries), nil
	}
	if r.Run == nil {
		return "This operator cannot run commands in apps.", nil
	}
	pod, err := hookPod(ctx, r, Namespace(app.Name), container)
	if err != nil || pod == "" {
		return "Waiting for container " + container + " to run, to make the first admin in it.", err
	}
	rctx, cancel := context.WithTimeout(ctx, signInRun)
	_, err = r.Run(rctx, Namespace(app.Name), pod, container, f.Command, 0)
	late := errors.Is(rctx.Err(), context.DeadlineExceeded)
	cancel()
	at := r.now()
	st.Tries, st.TriedAt = st.Tries+1, &at
	switch {
	case err == nil:
		st.Ran = true
		return "", nil
	case late:
		return fmt.Sprintf("The setup command did not end within %s (try %d of %d).", cell.Took(signInRun), st.Tries, signInTries), nil
	default:
		return fmt.Sprintf("The setup command failed: %s (try %d of %d).", err, st.Tries, signInTries), nil
	}
}

// readFile reads the file the app writes its first password to, its first
// line. A file not there yet says so; the next reconcile reads again.
func (r *AppReconciler) readFile(ctx context.Context, app *cellv1.App, f *cellv1.FirstSignIn, container string) (cell.SignInValue, string, error) {
	v := cell.SignInValue{Source: "file", Where: f.Path}
	if r.Run == nil {
		return v, "This operator cannot read files in apps.", nil
	}
	pod, err := hookPod(ctx, r, Namespace(app.Name), container)
	if err != nil || pod == "" {
		return v, "Waiting for container " + container + " to run, to read " + f.Path + " in it.", err
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := r.Run(rctx, Namespace(app.Name), pod, container, []string{"cat", f.Path}, signInFileMax)
	if err != nil {
		return v, fmt.Sprintf("Could not read %s in container %s (%s). The app may not have written it yet, or keeps it elsewhere: the platform reads again, and the agent can look into it.", f.Path, container, err), nil
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if first = strings.TrimSpace(first); first == "" {
		return v, f.Path + " is empty: the app has not written its first password yet.", nil
	}
	v.Label, v.Value = "Password", first
	return v, "", nil
}

// printed are the values the app's own containers printed as they started
// (E-413), the run before a restart's too. It reads the logs only once a
// container started or restarted since it last did, a minute on, when it
// has printed what it prints for people; nil when it did not read.
func (r *AppReconciler) printed(ctx context.Context, app *cellv1.App) ([]cell.SignInValue, error) {
	if r.Logs == nil {
		return nil, nil
	}
	ns := Namespace(app.Name)
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	var starts []string
	for _, p := range pods.Items {
		if cell.PlatformPod(p.Labels) {
			continue
		}
		for _, c := range append(slices.Clone(p.Status.InitContainerStatuses), p.Status.ContainerStatuses...) {
			run := c.State.Running
			if run == nil && c.State.Terminated != nil {
				starts = append(starts, fmt.Sprintf("%s/%s/%d/done", p.UID, c.Name, c.RestartCount))
				continue
			}
			if run == nil || r.now().Sub(run.StartedAt.Time) < signInSettle {
				r.calm.by(app.Name, r.now())
				return nil, nil // not done printing yet: next time
			}
			starts = append(starts, fmt.Sprintf("%s/%s/%d", p.UID, c.Name, c.RestartCount))
		}
	}
	slices.Sort(starts)
	key := strings.Join(starts, ",")
	if last, ok := r.signInScanned.Load(app.Name); key == "" || ok && last == key {
		return nil, nil
	}
	var out []cell.SignInValue
	failed := false
	for _, p := range pods.Items {
		if cell.PlatformPod(p.Labels) {
			continue
		}
		for _, c := range append(slices.Clone(p.Status.InitContainerStatuses), p.Status.ContainerStatuses...) {
			for _, previous := range []bool{false, true} {
				if previous && c.RestartCount == 0 {
					continue
				}
				raw, err := r.Logs(ctx, ns, p.Name, c.Name, previous, signInLogHead)
				if err != nil {
					// A pod that went, a machine out of reach: the next
					// reconcile reads again, the app's health goes on.
					log.FromContext(ctx).Info("reading the log for the first sign-in", "pod", p.Name, "container", c.Name, "error", err.Error())
					failed = true
					continue
				}
				for _, v := range cell.PrintedValues(string(raw)) {
					out = append(out, cell.SignInValue{PrintedValue: v, Source: "log", Where: p.Name + ", container " + c.Name})
				}
			}
		}
	}
	if failed {
		r.calm.by(app.Name, r.now())
	} else {
		r.signInScanned.Store(app.Name, key)
	}
	return out, nil
}

// chartSecrets are the admin logins the app or its chart wrote into
// Secrets of its namespace (E-420).
func (r *AppReconciler) chartSecrets(ctx context.Context, app *cellv1.App) ([]cell.SignInValue, error) {
	var secrets corev1.SecretList
	if err := r.List(ctx, &secrets, client.InNamespace(Namespace(app.Name))); err != nil {
		return nil, err
	}
	var out []cell.SignInValue
	for _, s := range secrets.Items {
		if !chartSecret(&s) {
			continue
		}
		keys := make([]string, 0, len(s.Data))
		for k := range s.Data {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			if cell.AdminPassword(app.Name, s.Name, k) {
				out = append(out, cell.SignInValue{PrintedValue: cell.PrintedValue{Label: k, Value: strings.TrimSpace(string(s.Data[k]))},
					Source: "secret", Where: "Secret " + s.Name + ", key " + k})
			}
		}
	}
	return out, nil
}
