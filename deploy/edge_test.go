package deploy

import (
	"testing"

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
