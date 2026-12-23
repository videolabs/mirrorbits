// Licensed under the MIT license

package daemon

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/etix/mirrorbits/mirrors"
	. "github.com/etix/mirrorbits/testing"
)

func TestHealthCheckDo(t *testing.T) {
	var requested string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = r.URL.Path
	}))
	defer server.Close()

	_, conn := PrepareRedisTest()
	m := &monitor{redis: conn, stop: make(chan struct{})}
	mirror := &mirrors.Mirror{ID: 1, Name: "m1"}

	files := []string{
		"/dir/file.tgz",
		"/with space.tgz",
		"/c#/file.tgz",
		"/what?.txt",
		"/a%20b.txt",
		"/100%.txt",
	}

	for _, file := range files {
		requested = ""
		if err := m.healthCheckDo(mirror, server.URL+"/", file, 0); err != nil {
			t.Errorf("%s: unexpected error: %s", file, err)
		}
		if requested != file {
			t.Errorf("Expected a request for %s, got %s", file, requested)
		}
	}
}
