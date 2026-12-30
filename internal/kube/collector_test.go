package kube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseImage(t *testing.T) {
	cases := []struct{ in, name, version string }{
		{"ghcr.io/a/b:1.2.3", "ghcr.io/a/b", "1.2.3"},
		{"ghcr.io/a/b:1.2@sha256:0123456789abcdef0123456789abcdef", "ghcr.io/a/b", "1.2"},
		{"registry.local:5000/a/b", "registry.local:5000/a/b", "latest"},
		{"registry.local:5000/a/b:v2", "registry.local:5000/a/b", "v2"},
		{"a/b@sha256:0123456789abcdef0123456789abcdef", "a/b", "@sha256:0123456789ab"},
		{"nginx", "nginx", "latest"},
	}
	for _, c := range cases {
		n, v := ParseImage(c.in)
		if n != c.name || v != c.version {
			t.Errorf("ParseImage(%q) = (%q, %q), want (%q, %q)", c.in, n, v, c.name, c.version)
		}
	}
}

func TestParseChart(t *testing.T) {
	const digest = "@sha256:0123456789abcdef0123456789abcdef"
	cases := []struct{ chart, specVersion, name, version string }{
		{"cert-manager", "v1.2.3", "cert-manager", "1.2.3"},
		{"cert-manager", "", "cert-manager", ""},
		{"oci://ghcr.io/org/helm-charts/app", "1.2.3", "app", "1.2.3"},
		{"oci://ghcr.io/org/helm-charts/app/", "1.2.3", "app", "1.2.3"},
		{"oci://ghcr.io/org/helm-charts/app:1.2.3", "", "app", "1.2.3"},
		{"oci://ghcr.io/org/helm-charts/app:v1.2.3" + digest, "", "app", "1.2.3"},
		{"oci://ghcr.io/org/helm-charts/app" + digest, "1.2.3", "app", "1.2.3"},
		{"oci://ghcr.io/org/helm-charts/app" + digest, "", "app", "@sha256:0123456789ab"},
		{"oci://registry.local:5000/app", "", "app", ""},
		{"oci://registry.local:5000/app:1.2.3" + digest, "", "app", "1.2.3"},
	}
	for _, c := range cases {
		n, v := ParseChart(c.chart, c.specVersion)
		if n != c.name || v != c.version {
			t.Errorf("ParseChart(%q, %q) = (%q, %q), want (%q, %q)", c.chart, c.specVersion, n, v, c.name, c.version)
		}
	}
}

func TestCollect(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apis/helm.cattle.io/v1/helmcharts":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"namespace":"sys","name":"cm"},"spec":{"chart":"cert-manager","version":"v1.2.3"}},
			 {"metadata":{"namespace":"sys","name":"pinned"},"spec":{"chart":"oci://ghcr.io/org/charts/pinned:4.5.6@sha256:0123456789abcdef0123456789abcdef"}}]}`))
		case "/api/v1/pods":
			_, _ = w.Write([]byte(`{"items":[
			 {"metadata":{"namespace":"a","name":"p1"},"spec":{"containers":[{"image":"x/app:1.0"},{"image":"x/side:2"}]},"status":{"phase":"Running"}},
			 {"metadata":{"namespace":"a","name":"p2"},"spec":{"containers":[{"image":"x/app:1.0"}]},"status":{"phase":"Running"}},
			 {"metadata":{"namespace":"a","name":"job"},"spec":{"containers":[{"image":"x/old:0.1"}]},"status":{"phase":"Succeeded"}}]}`))
		case "/api/v1/nodes":
			_, _ = w.Write([]byte(`{"items":[
			 {"metadata":{"name":"n1"},"status":{"nodeInfo":{"kubeletVersion":"v1.31.4+k3s1","kernelVersion":"6.8.0-1"}}},
			 {"metadata":{"name":"n2"},"status":{"nodeInfo":{"kubeletVersion":"v1.31.4+k3s1","kernelVersion":"6.12.0-2"}}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	items, err := (&Collector{BaseURL: api.URL, Client: api.Client()}).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 7 {
		t.Fatalf("want 2 charts + 2 images + 1 kubelet + 2 kernels, got %d: %+v", len(items), items)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.Kind+"/"+it.Name+"/"+it.Version] = it.Ref
	}
	if got["kubelet/k3s/1.31.4+k3s1"] != "n1" || got["kernel/linux/6.8.0-1"] != "n1" || got["kernel/linux/6.12.0-2"] != "n2" {
		t.Errorf("node items: %+v", got)
	}
	if items[0].Kind != "chart" || items[0].Name != "cert-manager" || items[0].Version != "1.2.3" {
		t.Errorf("chart item: %+v", items[0])
	}
	if items[1].Name != "pinned" || items[1].Version != "4.5.6" {
		t.Errorf("digest-pinned chart item: %+v", items[1])
	}
	for _, it := range items {
		if it.Name == "x/old" {
			t.Errorf("finished pod must not be reported: %+v", it)
		}
	}
}

// A role without access to nodes must still yield charts and images.
func TestCollectWithoutNodeAccess(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apis/helm.cattle.io/v1/helmcharts":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"namespace":"sys","name":"cm"},"spec":{"chart":"cert-manager","version":"v1.2.3"}}]}`))
		case "/api/v1/pods":
			_, _ = w.Write([]byte(`{"items":[]}`))
		default:
			http.Error(w, "forbidden", http.StatusForbidden)
		}
	}))
	defer api.Close()
	c := &Collector{BaseURL: api.URL, Client: api.Client()}
	items, err := c.Collect(context.Background())
	if err != nil || len(items) != 1 || c.NodesErr == nil {
		t.Fatalf("items=%+v err=%v nodesErr=%v", items, err, c.NodesErr)
	}
}

func TestDistribution(t *testing.T) {
	for in, want := range map[string]string{"v1.31.4+k3s1": "k3s", "v1.31.4+rke2r1": "rke2", "v1.31.4": "kubernetes", "": "kubernetes"} {
		if got := Distribution(in); got != want {
			t.Errorf("Distribution(%q) = %q, want %q", in, got, want)
		}
	}
}
