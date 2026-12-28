package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The rights of the operator and the API (E-70), pinned: what they may do
// across the cluster, where they hold Roles, and that what they hold in an
// app's namespace is bound only there.

const crud = "get,list,watch,create,update,patch,delete"

var clusterWide = map[string][]string{
	"cell-operator": {
		"cell.internal/apps:" + crud, "cell.internal/apps/status:" + crud, "cell.internal/apps/finalizers:" + crud,
		"cell.internal/backups:" + crud, "cell.internal/backups/status:" + crud,
		"cell.internal/restores:" + crud, "cell.internal/restores/status:" + crud,
		"cell.internal/exports:get,list,watch", "cell.internal/exports/status:patch",
		"cell.internal/changerequests:" + crud, "cell.internal/changerequests/status:" + crud,
		"cell.internal/tasks:get,list,watch,create,patch", "cell.internal/tasks/status:update",
		"cell.internal/deploys:get,list,watch", "cell.internal/deploys/status:update",
		"cell.internal/agents:get,list,watch,create,patch", "cell.internal/agents/finalizers:update",
		"cell.internal/models:get,list,watch,create", "cell.internal/models/status:patch", "cell.internal/models/finalizers:update",
		// A lost cell's come back with the settings (E-872).
		"cell.internal/mcpservers:list,create", "cell.internal/remoteagents:list,create",
		"cell.internal/alerts:get,list,watch,delete", "cell.internal/alerts/status:update,patch",
		"apps/deployments:get,list,watch", "batch/jobs:get,list,watch", "discovery.k8s.io/endpointslices:list,watch",
		"postgresql.cnpg.io/clusters:get,list,watch", "helm.toolkit.fluxcd.io/helmreleases:get,list,watch",
		"networking.k8s.io/ingresses:list", "traefik.io/ingressroutetcps:list", "/services:list,watch",
		"/namespaces:get,create,patch,delete", "/nodes:get,list,watch,patch,delete",
		"/pods:list", "/events:list", "apps/daemonsets:list", "storage.k8s.io/storageclasses:list",
		"snapshot.storage.k8s.io/volumesnapshotclasses:list", "longhorn.io/volumes:get,list,patch", "longhorn.io/replicas:list,delete", "longhorn.io/nodes:get,list,patch",
		"cert-manager.io/clusterissuers:get", "cert-manager.io/certificates:get,list,watch", "cert-manager.io/certificates/status:update", "acme.cert-manager.io/challenges:get,list",
		"rbac.authorization.k8s.io/rolebindings:create,patch",
		"rbac.authorization.k8s.io/clusterroles#admin:bind",
		"rbac.authorization.k8s.io/clusterroles#cell-operator-app:bind",
		"rbac.authorization.k8s.io/clusterroles#cell-api-app:bind",
	},
	"cell-api": {
		"cell.internal/apps:get,list,watch,create,update", "cell.internal/backups:get,list,watch,create,update",
		"cell.internal/restores:get,list,watch", "cell.internal/models:get,list,watch,create,update,delete",
		"cell.internal/exports:get,list,watch,create,delete", "cell.internal/exports/status:patch",
		"cell.internal/changerequests:get,list,watch,create,update,delete",
		"cell.internal/deploys:get,list,watch,create,update",
		"cell.internal/requests:get,list,watch,create,delete", "cell.internal/requests/status:update",
		"cell.internal/tasks:get,list,watch,create,patch,delete", "cell.internal/tasks/status:update",
		"cell.internal/agents:get,list,watch,patch",
		"cell.internal/remoteagents:get,list,create,update,delete",
		"cell.internal/mcpservers:get,list,create,update,delete",
		"cell.internal/alerts:get,list,watch,create", "cell.internal/alerts/status:update,patch",
		"/namespaces:get", "/nodes:get,list",
	},
	// The kubelet's /metrics/* on every machine (E-87).
	"cell-metrics-collector": {"/nodes/metrics:get"},
}

// The namespaces an account holds a Role in.
var roleNamespaces = map[string][]string{
	// cell-build: the fetch and build Jobs and their Secrets (E-188); the
	// API holds the one Secret with the keys to private repositories (E-499),
	// which the operator copies and brings back (E-872).
	// cell-credentials: what people enter for their apps (E-199).
	// cert-manager: the API reads the one Secret with the cell's name (E-651).
	// flux-system: the operator says how many pods Flux has (E-1129).
	"cell-operator": {"cell-system", "cert-manager", "flux-system", "kube-system", "cell-build", "cell-credentials"},
	"cell-api":      {"cell-system", "kube-system", "longhorn-system", "cell-build", "cell-credentials", "cert-manager"},
}

// The ClusterRoles the operator binds in app namespaces only.
var appRoles = []string{"cell-operator-app", "cell-api-app"}

var (
	kindLine = regexp.MustCompile(`(?m)^kind: (\S+)$`)
	nameLine = regexp.MustCompile(`(?m)^  name: (\S+)$`)
)

type manifests struct {
	clusterRoles map[string]rbacv1.ClusterRole
	roles        map[string]rbacv1.Role // namespace/name
	crbs         []rbacv1.ClusterRoleBinding
	rbs          []rbacv1.RoleBinding
}

func load(files ...string) (manifests, error) {
	m := manifests{clusterRoles: map[string]rbacv1.ClusterRole{}, roles: map[string]rbacv1.Role{}}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return m, err
		}
		for _, d := range strings.Split(string(raw), "\n---\n") {
			k := kindLine.FindStringSubmatch(d)
			if k == nil {
				continue
			}
			var into any
			switch k[1] {
			case "ClusterRole":
				into = &rbacv1.ClusterRole{}
			case "Role":
				into = &rbacv1.Role{}
			case "ClusterRoleBinding":
				into = &rbacv1.ClusterRoleBinding{}
			case "RoleBinding":
				into = &rbacv1.RoleBinding{}
			default:
				continue
			}
			if err := yaml.UnmarshalStrict([]byte(d), into); err != nil {
				return m, fmt.Errorf("%s: %w", f, err)
			}
			switch o := into.(type) {
			case *rbacv1.ClusterRole:
				m.clusterRoles[o.Name] = *o
			case *rbacv1.Role:
				m.roles[o.Namespace+"/"+o.Name] = *o
			case *rbacv1.ClusterRoleBinding:
				m.crbs = append(m.crbs, *o)
			case *rbacv1.RoleBinding:
				m.rbs = append(m.rbs, *o)
			}
		}
	}
	return m, nil
}

// account is the cell-system ServiceAccount a binding names, if it names one
// of the two.
func account(subjects []rbacv1.Subject) []string {
	var out []string
	for _, s := range subjects {
		if _, ok := clusterWide[s.Name]; ok && s.Kind == rbacv1.ServiceAccountKind && s.Namespace == "cell-system" {
			out = append(out, s.Name)
		}
	}
	return out
}

// grantsOf is one entry per verb: "group/resource[#name]:verb".
func grantsOf(rules []rbacv1.PolicyRule) []string {
	var out []string
	for _, r := range rules {
		for _, v := range r.Verbs {
			for _, g := range r.APIGroups {
				for _, res := range r.Resources {
					if len(r.ResourceNames) == 0 {
						out = append(out, g+"/"+res+":"+v)
					}
					for _, n := range r.ResourceNames {
						out = append(out, g+"/"+res+"#"+n+":"+v)
					}
				}
			}
			if len(r.NonResourceURLs) > 0 {
				out = append(out, "nonResourceURLs:"+v)
			}
		}
	}
	return out
}

// perVerb splits allowlist entries "what:verb,verb" into one per verb.
func perVerb(entries []string) []string {
	var out []string
	for _, e := range entries {
		what, verbs, _ := strings.Cut(e, ":")
		for _, v := range strings.Split(verbs, ",") {
			out = append(out, what+":"+v)
		}
	}
	return out
}

func wildcard(rules []rbacv1.PolicyRule) bool {
	for _, r := range rules {
		for _, l := range [][]string{r.APIGroups, r.Resources, r.Verbs, r.ResourceNames} {
			if slices.Contains(l, "*") {
				return true
			}
		}
	}
	return false
}

// findings lists every right of the two accounts the allowlist does not hold.
func findings(m manifests) []string {
	var out []string
	held := map[string][]string{}
	for _, b := range m.crbs {
		for _, a := range account(b.Subjects) {
			if slices.Contains(appRoles, b.RoleRef.Name) {
				out = append(out, fmt.Sprintf("%s holds %s across the cluster", a, b.RoleRef.Name))
			}
			r, ok := m.clusterRoles[b.RoleRef.Name]
			if !ok || b.RoleRef.Kind != "ClusterRole" {
				out = append(out, fmt.Sprintf("%s: ClusterRoleBinding %s names no ClusterRole of the manifests", a, b.Name))
				continue
			}
			held[a] = append(held[a], grantsOf(r.Rules)...)
		}
	}
	for a, entries := range clusterWide {
		allow := perVerb(entries)
		for _, g := range held[a] {
			if !slices.Contains(allow, g) {
				out = append(out, fmt.Sprintf("%s holds %s across the cluster", a, g))
			}
		}
	}
	for _, b := range m.rbs {
		for _, a := range account(b.Subjects) {
			if !slices.Contains(roleNamespaces[a], b.Namespace) {
				out = append(out, fmt.Sprintf("%s holds RoleBinding %s in %s", a, b.Name, b.Namespace))
			}
			if b.RoleRef.Kind != "Role" {
				out = append(out, fmt.Sprintf("%s: RoleBinding %s/%s binds %s %s", a, b.Namespace, b.Name, b.RoleRef.Kind, b.RoleRef.Name))
			} else if r, ok := m.roles[b.Namespace+"/"+b.RoleRef.Name]; !ok || wildcard(r.Rules) {
				out = append(out, fmt.Sprintf("%s: Role %s/%s is missing or grants *", a, b.Namespace, b.RoleRef.Name))
			}
		}
	}
	for _, name := range appRoles {
		r, ok := m.clusterRoles[name]
		if !ok {
			out = append(out, "ClusterRole "+name+" is missing")
			continue
		}
		for _, g := range grantsOf(r.Rules) {
			if wildcard(r.Rules) || strings.HasPrefix(g, "rbac.authorization.k8s.io/") || strings.HasPrefix(g, "nonResourceURLs") {
				out = append(out, fmt.Sprintf("%s grants %s", name, g))
			}
		}
	}
	return out
}

func TestRightsAllowlist(t *testing.T) {
	files, err := filepath.Glob("base/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := load(files...)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings(m) {
		t.Error(f)
	}
}

// Cluster-wide rights broader than E-70 fail the allowlist.
func TestRightsAllowlistRejectsBroadRights(t *testing.T) {
	m, err := load("testdata/rbac-broad.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got := findings(m)
	for _, want := range []string{
		"cell-operator holds /secrets:get across the cluster",
		"cell-operator holds rbac.authorization.k8s.io/rolebindings:delete across the cluster",
		"cell-api holds /pods:list across the cluster",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("want the finding %q, got %q", want, got)
		}
	}
}

// What the API changes and cannot create has to be there on a new cell, or
// the first person who saves it gets an error, in the middle of the first
// setup (cell-company). So deploy/base ships it, the installer makes it with
// keep_config, or the policy lets the API create it; laterMade holds the rest.
var laterMade = map[string]string{
	"configmaps/cell-first-admin":   "the installer, with a first person in its settings; the API only answers it",
	"configmaps/cell-found-backups": "the operator, within its first minute; the API says so until then",
	"configmaps/cell-hosting":       "the installer, on a hosted cell; the API only changes what is there",
	"configmaps/cell-mail-dns":      "the installer, on a cell with its own mail server; without it the API refuses first",
	"configmaps/cell-move-in":       "the installer, with a move in its settings; the API only answers it",
	"secrets/cell-first-link":       "the installer, on a new cell; the API only uses it up",
}

func TestWhatTheAPIChangesExists(t *testing.T) {
	files, err := filepath.Glob("base/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := load(files...)
	if err != nil {
		t.Fatal(err)
	}
	made := map[string]bool{}
	for _, f := range files {
		for _, d := range strings.Split(read(t, f), "\n---\n") {
			if k, n := kindLine.FindStringSubmatch(d), nameLine.FindStringSubmatch(d); k != nil && n != nil {
				made[strings.ToLower(k[1])+"s/"+n[1]] = true
			}
		}
	}
	for _, f := range []string{"bootstrap.sh", "lib.sh"} {
		for _, n := range regexp.MustCompile(`(?m)^ *keep_config (cell-\S+)$`).FindAllStringSubmatch(read(t, f), -1) {
			made["configmaps/"+n[1]] = true
		}
	}
	list := regexp.MustCompile(`object\.metadata\.name in \[('backup-target-request'[^\]]*)\]`).FindStringSubmatch(read(t, "base/api.yaml"))
	if list == nil {
		t.Fatal("no list of the Secrets the API may create")
	}
	for _, n := range strings.Split(list[1], ", ") {
		made["secrets/"+strings.Trim(n, "'")] = true
	}
	// Those of the people's own tools it names by their pattern (E-1602).
	if strings.Contains(read(t, "base/api.yaml"), `object.metadata.name.matches('^cell-my-tools-[0-9a-f]$')`) {
		for _, c := range "0123456789abcdef" {
			made["secrets/cell-my-tools-"+string(c)] = true
		}
	}
	for _, b := range m.rbs {
		if !slices.Contains(account(b.Subjects), "cell-api") {
			continue
		}
		for _, g := range grantsOf(m.roles[b.Namespace+"/"+b.RoleRef.Name].Rules) {
			what, verb, _ := strings.Cut(strings.TrimPrefix(g, "/"), ":")
			res, name, named := strings.Cut(what, "#")
			if !named || verb != "patch" && verb != "update" || res != "configmaps" && res != "secrets" {
				continue
			}
			if what = res + "/" + name; !made[what] && laterMade[what] == "" {
				t.Errorf("the API may %s %s and nothing makes it on a new cell: ship it without data in deploy/base, call keep_config for it in bootstrap.sh, or let the API create it (policy cell-api-backup-target)", verb, what)
			}
		}
	}
}

// The API reads what the nightly scan found (E-606).
func TestAPIReadsVulnerabilities(t *testing.T) {
	m, err := load("base/api.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(m.roles["cell-system/cell-api-models"].Rules, func(r rbacv1.PolicyRule) bool {
		return slices.Contains(r.Resources, "configmaps") && slices.Contains(r.ResourceNames, cell.VulnStatus) && slices.Contains(r.Verbs, "get")
	}) {
		t.Errorf("cell-api may not read ConfigMap %s", cell.VulnStatus)
	}
}
