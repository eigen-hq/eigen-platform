package deploy

import (
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

// Port 80 leads to HTTPS and serves nothing itself: the flood guard, the ban
// list, the web firewall and an app's reach rules stand on 443 alone. The
// redirect comes last, after the routes that name port 80: Let's Encrypt's
// check answers there. test/edge.sh asks the ingress itself (E-1074).
func TestPlainHTTPOnlyLeadsToHTTPS(t *testing.T) {
	for _, file := range []string{"base/ingress-address.yaml", "base/ingress-metrics.yaml"} {
		var conf struct {
			Spec struct{ ValuesContent string }
		}
		object(t, file, "HelmChartConfig", "traefik", &conf)
		var v struct {
			Ports map[string]struct {
				AsDefault bool
				HTTP      struct {
					Redirections struct {
						EntryPoint struct {
							To, Scheme string
							Permanent  bool
							Priority   int
						}
					}
				}
			}
		}
		if err := yaml.Unmarshal([]byte(varRe.ReplaceAllString(conf.Spec.ValuesContent, "x")), &v); err != nil {
			t.Fatal(file, err)
		}
		if !v.Ports["websecure"].AsDefault {
			t.Errorf("%s: a route that names no port is served on every port, 80 included", file)
		}
		to := v.Ports["web"].HTTP.Redirections.EntryPoint
		if to.To != "websecure" || to.Scheme != "https" || !to.Permanent {
			t.Errorf("%s: port 80 does not lead to HTTPS: %+v", file, to)
		}
		if to.Priority != 1 {
			t.Errorf("%s: the redirect has priority %d, so it takes Let's Encrypt's check from the route that answers it", file, to.Priority)
		}
	}
}

// What takes long is not cut off (E-1242). An upload has longer than Traefik's
// own minute, and a limit all the same: without one, a caller that never ends
// its request holds a connection for good. When the ingress, the API or a
// gateway is to stop, what runs has five minutes, and Kubernetes waits for it
// that long.
func TestLongRequestsFinish(t *testing.T) {
	const runs = 5 * time.Minute
	type pod struct {
		Spec struct {
			Template struct{ Spec corev1.PodSpec }
		}
	}
	waits := func(what string, seconds, before int64) {
		t.Helper()
		if time.Duration(seconds-before)*time.Second <= runs {
			t.Errorf("%s: Kubernetes ends it after %d seconds, what runs has %s", what, seconds, runs)
		}
	}
	for _, file := range []string{"base/ingress-address.yaml", "base/ingress-metrics.yaml"} {
		var conf struct {
			Spec struct{ ValuesContent string }
		}
		object(t, file, "HelmChartConfig", "traefik", &conf)
		var v struct {
			Ports map[string]struct {
				Transport struct {
					RespondingTimeouts struct{ ReadTimeout metav1.Duration }
					LifeCycle          struct{ RequestAcceptGraceTimeout, GraceTimeOut metav1.Duration }
				}
			}
			Deployment struct{ TerminationGracePeriodSeconds int64 }
		}
		if err := yaml.Unmarshal([]byte(varRe.ReplaceAllString(conf.Spec.ValuesContent, "x")), &v); err != nil {
			t.Fatal(file, err)
		}
		at := v.Ports["websecure"].Transport
		if d := at.RespondingTimeouts.ReadTimeout.Duration; d < time.Hour || d > 24*time.Hour {
			t.Errorf("%s: an upload is cut off after %s", file, d)
		}
		if at.LifeCycle.GraceTimeOut.Duration != runs {
			t.Errorf("%s: what runs has %s when the ingress stops", file, at.LifeCycle.GraceTimeOut.Duration)
		}
		waits(file, v.Deployment.TerminationGracePeriodSeconds, int64(at.LifeCycle.RequestAcceptGraceTimeout.Seconds()))
	}
	for _, name := range []string{"cell-mcp", "cell-models"} {
		var d pod
		object(t, "base/"+strings.TrimPrefix(name, "cell-")+".yaml", "Deployment", name, &d)
		p := d.Spec.Template.Spec
		if !slices.Contains(p.Containers[0].Env, corev1.EnvVar{Name: "CONNECTION_TERMINATION_DEADLINE", Value: "5m"}) {
			t.Errorf("%s cuts off after its own five seconds what runs", name)
		}
		if p.TerminationGracePeriodSeconds == nil {
			t.Fatalf("%s: Kubernetes waits its default of 30 seconds", name)
		}
		waits(name, *p.TerminationGracePeriodSeconds, 0)
	}
	// The API's own five minutes: endWithin in internal/program/api.
	var api pod
	object(t, "base/api.yaml", "Deployment", "cell-api", &api)
	p := api.Spec.Template.Spec
	if p.TerminationGracePeriodSeconds == nil {
		t.Fatal("cell-api: Kubernetes waits its default of 30 seconds")
	}
	waits("cell-api", *p.TerminationGracePeriodSeconds, p.Containers[0].Lifecycle.PreStop.Sleep.Seconds)
}
