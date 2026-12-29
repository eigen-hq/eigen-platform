package controller

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A step of an install that names its part by hand is one cell.PlainCause does
// not know: people read "it did not get ready" (E-519).
func TestStepsNameTheirPart(t *testing.T) {
	byHand := regexp.MustCompile(`"[a-z ]+: " *\+|(?:return|holds = ) *(?:fmt\.Sprintf\()?"[a-z ]+(?:%s)?: `)
	for _, f := range []string{"app_install.go", "sfu.go", "shared.go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if at := byHand.FindString(string(src)); at != "" {
			t.Errorf("%s: %s: use a cell.Part", f, at)
		}
	}
}

// A step that fails says its part as one that waits does: people read that
// the sign-in is what is missing, not only that the app did not get ready.
func TestAFailedSignInNamesItsPart(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("shut")
	spec.Access.Auth, spec.Access.Groups = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}, []string{"missing"}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shut"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, app)
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
		if c == nil {
			return fmt.Errorf("no word yet")
		}
		why, raw := cell.PlainCause(c.Message)
		return holds(why == "its sign-in could not be set up" && raw == `group "missing": not found`, "people read %q, %q", why, raw)
	})
}
