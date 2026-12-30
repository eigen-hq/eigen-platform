package controller

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ensureCredentials copies what people entered for app (E-199) from its
// store into the app's namespace, the declared names alone, and returns
// the copy's version; missing names those not entered yet.
// ponytail: a corrected value reaches the app at its next reconcile.
func (r *AppReconciler) ensureCredentials(ctx context.Context, app *cellv1.App) (version, missing string, err error) {
	store, err := r.credentialStore(ctx, app)
	if err != nil {
		return "", "", err
	}
	if len(app.Spec.Needs.Credentials) > 0 {
		of := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: app.Name}, Spec: cellv1.AppSpec{Owner: app.Spec.Owner}}
		// The API writes them where no watch of the operator looks.
		r.calm.tell(app.Name, "credentials", store.ResourceVersion, func(ctx context.Context) (string, error) {
			s, err := r.credentialStore(ctx, of)
			return s.ResourceVersion, err
		})
	}
	data := map[string][]byte{}
	var absent []string
	for _, c := range app.Spec.Needs.Credentials {
		switch v := store.Data[c.Name]; {
		case len(v) > 0:
			data[c.Name] = v
		case c.Optional:
			// The app starts with an empty value (E-444): its env refers
			// to every key.
			data[c.Name] = []byte{}
			app.Status.Without = append(app.Status.Without, cellv1.Without{Need: "credential", Name: c.Name, Message: credentialWithout(c)})
		case app.Spec.CopyOf != nil:
			// Its backup brings what people entered for its original (E-501).
			data[c.Name] = []byte{}
		case app.Spec.IsAssistant():
			// Its person's sign-in, which nothing brings along (E-504): it is
			// set up without, takes its data, and rests until they sign in.
			data[c.Name] = []byte{}
		default:
			absent = append(absent, c.Name)
		}
	}
	if len(absent) > 0 {
		return "", strings.Join(absent, ", ") + " not entered", nil
	}
	applied, err := r.apply(ctx, &corev1.Secret{ObjectMeta: meta(app, cell.AppCredentialsSecret), Type: corev1.SecretTypeOpaque, Data: data})
	if err != nil {
		return "", "", err
	}
	return applied[0].GetResourceVersion(), "", nil
}

// credentialWithout says what people go without while optional c is not
// set (E-444).
func credentialWithout(c cellv1.Credential) string {
	if c.Without != "" {
		return c.Without + ": " + c.Name + " is not set"
	}
	return c.Name + " is not set"
}

// dropCopy deletes the operator's copy name of a cell secret for app in ns
// (what people entered, the TURN secret), never a Secret of the name a
// chart or a person made.
func (r *AppReconciler) dropCopy(ctx context.Context, ns string, app *cellv1.App, name string) error {
	var copied corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &copied); err != nil {
		return client.IgnoreNotFound(err)
	}
	if !madeFor(&copied, app) {
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, &copied))
}

// madeFor tells whether the operator made s for app.
func madeFor(s *corev1.Secret, app *cellv1.App) bool {
	return s.Labels[cellv1.LabelApp] == app.Name && s.Labels["app.kubernetes.io/managed-by"] == "cell-operator"
}

// dropTurn takes the app's secret out of the TURN server's set, read with
// from, so its credentials stop working, and its copy away (E-257).
func (r *AppReconciler) dropTurn(ctx context.Context, ns string, app *cellv1.App, from client.Reader) error {
	if err := r.dropCopy(ctx, ns, app, cell.TurnSecret); err != nil {
		return err
	}
	var set corev1.Secret
	err := from.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.TurnSecret}, &set)
	if apierrors.IsNotFound(err) || err == nil && set.Data[app.Name] == nil {
		return nil
	}
	if err != nil {
		return err
	}
	gone := client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"data":{%q:null}}`, app.Name))
	return client.IgnoreNotFound(r.Patch(ctx, &set, gone))
}

// ensureTurn gives the app a secret of its own for the cell's TURN server
// (E-252, E-257): made once into the server's set, copied into the app's
// namespace. It returns what templates see as .turn; wait says why the app
// cannot have it yet.
func (r *AppReconciler) ensureTurn(ctx context.Context, app *cellv1.App, cfg cell.Config) (turn map[string]any, wait string, err error) {
	ns := Namespace(app.Name)
	var own corev1.Secret
	switch err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: cell.TurnSecret}, &own); {
	case err == nil && !madeFor(&own, app):
		return nil, "turn: the app has a Secret " + cell.TurnSecret + " of its own; the cell's TURN secret needs the name", nil
	case client.IgnoreNotFound(err) != nil:
		return nil, "", err
	}
	var set corev1.Secret
	err = r.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.TurnSecret}, &set)
	if apierrors.IsNotFound(err) || err == nil && cfg.PublicAddress == "" {
		if !app.Spec.Needs.IsOptional("turn") {
			return nil, "turn: the cell runs no TURN server (only a cell with an address of its own does)", nil
		}
		// The app runs without it (E-444): empty values, and a Secret of
		// the name with an empty key, so a reference to it still works.
		if _, err := r.apply(ctx, &corev1.Secret{ObjectMeta: meta(app, cell.TurnSecret), Type: corev1.SecretTypeOpaque,
			Data: map[string][]byte{cell.TurnKey: {}}}); err != nil {
			return nil, "", err
		}
		app.Status.Without = append(app.Status.Without, cellv1.Without{Need: "turn",
			Message: "Calls may not connect for people outside the office. This cell has no address of its own on the internet, which a relay for calls needs."})
		return map[string]any{"host": "", "port": "", "tlsHost": "", "iceServers": "", "secretName": cell.TurnSecret}, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	secret := set.Data[app.Name]
	if len(secret) == 0 {
		// Past the cache, which may not hold the key made a moment ago: a
		// second secret would leave the running app with one the server
		// no longer takes.
		if err := apiReader(r.Reader, r).Get(ctx, client.ObjectKeyFromObject(&set), &set); err != nil {
			return nil, "", err
		}
		secret = set.Data[app.Name]
	}
	if len(secret) == 0 {
		secret = []byte(token())
		add := client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"data":{%q:%q}}`, app.Name, base64.StdEncoding.EncodeToString(secret)))
		if err := r.Patch(ctx, &set, add); err != nil {
			return nil, "", err
		}
	}
	if _, err := r.apply(ctx, &corev1.Secret{ObjectMeta: meta(app, cell.TurnSecret), Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{cell.TurnKey: secret}}); err != nil {
		return nil, "", err
	}
	host, tlsHost := cfg.PublicAddress, cfg.Host("turn")
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	at := fmt.Sprintf("%s:%d", host, cell.TurnPort)
	// STUN apart: some apps hand STUN to every page and TURN, with its
	// credentials, only to people in a call.
	ice, err := json.Marshal([]map[string][]string{
		{"urls": {"stun:" + at}},
		{"urls": {"turn:" + at + "?transport=udp", "turn:" + at + "?transport=tcp", "turns:" + tlsHost + ":443?transport=tcp"}},
	})
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"host": cfg.PublicAddress, "port": fmt.Sprint(cell.TurnPort), "tlsHost": tlsHost,
		"iceServers": string(ice), "secretName": cell.TurnSecret, "secret": string(secret)}, "", nil
}

// ensureSecret creates a secret with the given data once and returns the
// data of the existing secret ever after (credentials never rotate silently).
func (r *AppReconciler) ensureSecret(ctx context.Context, ns, name string, typ corev1.SecretType, data map[string]string) (map[string][]byte, error) {
	var s corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s)
	if err == nil {
		return s.Data, nil
	}
	if !apierrors.IsNotFound(err) {
		return nil, err
	}
	s = corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Labels: map[string]string{cellv1.LabelApp: strings.TrimPrefix(ns, "app-")}},
		Type:       typ,
		StringData: data,
	}
	if name == dbCredentials {
		// CloudNativePG applies a changed owner password at once only from a
		// Secret so labeled; a move or restore puts another cell's in (E-521).
		s.Labels["cnpg.io/reload"] = "true"
	}
	if err := r.Create(ctx, &s); err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for k, v := range data {
		out[k] = []byte(v)
	}
	return out, nil
}

// eventsKey is a new key for an app's events, as Standard Webhooks writes
// it (E-495).
func eventsKey() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return "whsec_" + base64.StdEncoding.EncodeToString(b)
}

func token() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return hex.EncodeToString(b)
}
