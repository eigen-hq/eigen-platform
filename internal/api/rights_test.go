package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The cluster of the tests holds the API to the rights a cell gives it
// (deploy/base): a call it may not make fails the test that makes it, not
// the first person who meets it.

// apiRules are the API's rules by namespace: "" for the whole cluster,
// "app-" for the namespace of each app, where the operator binds
// cell-api-app.
var apiRules = sync.OnceValues(func() (map[string][]rbacv1.PolicyRule, error) {
	files, err := filepath.Glob("../../deploy/base/*.yaml")
	if err != nil || len(files) == 0 {
		return nil, errors.Join(err, errors.New("no manifests in deploy/base"))
	}
	type key struct{ kind, namespace, name string }
	rules, bound := map[key][]rbacv1.PolicyRule{}, map[string][]key{"app-": {{"ClusterRole", "", "cell-api-app"}}}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		for _, doc := range strings.Split(string(raw), "\n---\n") {
			if !strings.Contains(doc, "apiVersion: rbac.authorization.k8s.io/") {
				continue
			}
			// The fields of all four kinds.
			var o struct {
				Kind     string `json:"kind"`
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
				Rules    []rbacv1.PolicyRule `json:"rules"`
				RoleRef  rbacv1.RoleRef      `json:"roleRef"`
				Subjects []rbacv1.Subject    `json:"subjects"`
			}
			if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
				return nil, err
			}
			ns := o.Metadata.Namespace
			switch o.Kind {
			case "Role", "ClusterRole":
				rules[key{o.Kind, ns, o.Metadata.Name}] = o.Rules
			case "RoleBinding", "ClusterRoleBinding":
				if !slices.ContainsFunc(o.Subjects, func(s rbacv1.Subject) bool {
					return s.Kind == "ServiceAccount" && s.Name == "cell-api" && s.Namespace == cell.SystemNamespace
				}) {
					continue
				}
				k := key{o.RoleRef.Kind, ns, o.RoleRef.Name}
				if k.kind == "ClusterRole" {
					k.namespace = ""
				}
				bound[ns] = append(bound[ns], k)
			}
		}
	}
	out := map[string][]rbacv1.PolicyRule{}
	for ns, keys := range bound {
		for _, k := range keys {
			out[ns] = append(out[ns], rules[k]...)
		}
	}
	return out, nil
})

// apiMay tells whether a cell lets the API do verb on resource (with its
// subresource) name in namespace.
func apiMay(rules map[string][]rbacv1.PolicyRule, verb, group, resource, namespace, name string) bool {
	in := slices.Clone(rules[""])
	if namespace != "" {
		in = append(in, rules[namespace]...)
		if strings.HasPrefix(namespace, "app-") {
			in = append(in, rules["app-"]...)
		}
	}
	has := func(list []string, v string) bool { return slices.Contains(list, v) || slices.Contains(list, "*") }
	return slices.ContainsFunc(in, func(r rbacv1.PolicyRule) bool {
		// A list, and a creation, name nothing a rule could hold them to.
		named := len(r.ResourceNames) == 0 || name != "" && verb != "create" && slices.Contains(r.ResourceNames, name)
		return has(r.Verbs, verb) && has(r.APIGroups, group) && has(r.Resources, resource) && named
	})
}

// kinds names the kind of what the server asks for. The scheme of the fake
// client does not serve for that: it still writes into it while it answers,
// behind a lock of its own.
var kinds = sync.OnceValue(newScheme)

// asTheAPI is kube with the rights of the API, for its server; the tests
// themselves go on with kube.
func asTheAPI(t *testing.T, kube client.WithWatch) client.WithWatch {
	t.Helper()
	rules, err := apiRules()
	if err != nil {
		t.Fatal(err)
	}
	may := func(verb string, o runtime.Object, sub, namespace, name string) error {
		gvk, err := apiutil.GVKForObject(o, kinds())
		if err != nil {
			return err
		}
		gvk.Kind = strings.TrimSuffix(gvk.Kind, "List")
		gvr, _ := apimeta.UnsafeGuessKindToResource(gvk)
		if gvk.Kind == "Deploy" {
			gvr.Resource = "deploys" // the guess says deploies
		}
		return notGiven(t, rules, verb, gvr.GroupResource(), sub, namespace, name)
	}
	of := func(verb string, o client.Object, sub string) error {
		return may(verb, o, sub, o.GetNamespace(), o.GetName())
	}
	return interceptor.NewClient(kube, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if err := may("get", o, "", key.Namespace, key.Name); err != nil {
				return err
			}
			return c.Get(ctx, key, o, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			var lo client.ListOptions
			lo.ApplyOptions(opts)
			if err := may("list", l, "", lo.Namespace, ""); err != nil {
				return err
			}
			return c.List(ctx, l, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if err := of("create", o, ""); err != nil {
				return err
			}
			return c.Create(ctx, o, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.UpdateOption) error {
			if err := of("update", o, ""); err != nil {
				return err
			}
			return c.Update(ctx, o, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
			if err := of("patch", o, ""); err != nil {
				return err
			}
			return c.Patch(ctx, o, p, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
			if err := of("delete", o, ""); err != nil {
				return err
			}
			return c.Delete(ctx, o, opts...)
		},
		SubResourceUpdate: func(ctx context.Context, c client.Client, sub string, o client.Object, opts ...client.SubResourceUpdateOption) error {
			if err := of("update", o, sub); err != nil {
				return err
			}
			return c.SubResource(sub).Update(ctx, o, opts...)
		},
		SubResourcePatch: func(ctx context.Context, c client.Client, sub string, o client.Object, p client.Patch, opts ...client.SubResourcePatchOption) error {
			if err := of("patch", o, sub); err != nil {
				return err
			}
			return c.SubResource(sub).Patch(ctx, o, p, opts...)
		},
	})
}

// podsAsTheAPI holds the client for pods and their logs to the same rights.
func podsAsTheAPI(t *testing.T, pods *k8sfake.Clientset) *k8sfake.Clientset {
	t.Helper()
	rules, err := apiRules()
	if err != nil {
		t.Fatal(err)
	}
	pods.PrependReactor("*", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		name := ""
		if n, ok := a.(interface{ GetName() string }); ok {
			name = n.GetName()
		}
		err := notGiven(t, rules, a.GetVerb(), a.GetResource().GroupResource(), a.GetSubresource(), a.GetNamespace(), name)
		return err != nil, nil, err
	})
	return pods
}

// notGiven fails the test for a call the API has no right to, and answers as
// the cluster does.
func notGiven(t *testing.T, rules map[string][]rbacv1.PolicyRule, verb string, what schema.GroupResource, sub, namespace, name string) error {
	resource := what.Resource
	if sub != "" {
		resource += "/" + sub
	}
	if apiMay(rules, verb, what.Group, resource, namespace, name) {
		return nil
	}
	t.Errorf("the API has no right to %s %s %q in namespace %q: a cell refuses it (deploy/base/api.yaml)", verb, resource, name, namespace)
	return apierrors.NewForbidden(what, name, errors.New("cannot "+verb+" resource "+resource))
}
