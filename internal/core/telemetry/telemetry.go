// Package telemetry exports bounded-cardinality Prometheus text without
// recording user identifiers, raw URLs, request bodies or authorization data.
package telemetry

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	response "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/response"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
)

var buckets = []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type label struct {
	method, route string
	status        int
}
type sample struct {
	count   uint64
	seconds float64
	buckets []uint64
}
type pattern struct {
	method, path string
	segments     []string
}
type Metrics struct {
	mu      sync.Mutex
	started time.Time
	paths   []pattern
	values  map[label]*sample
	token   string
	Probe   func() map[string]float64
}

func New(token string) *Metrics {
	return &Metrics{started: time.Now(), values: map[label]*sample{}, token: token}
}
func (m *Metrics) Register(routes []server.Route) {
	for _, r := range routes {
		m.paths = append(m.paths, pattern{method: r.Method, path: r.Path, segments: strings.Split(strings.Trim(r.Path, "/"), "/")})
	}
}
func (m *Metrics) route(method, path string) string {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api/v1"), "/"), "/")
	for _, p := range m.paths {
		if p.method != method || len(p.segments) != len(parts) {
			continue
		}
		ok := true
		for i, s := range p.segments {
			if !(strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) && s != parts[i] {
				ok = false
				break
			}
		}
		if ok {
			return p.path
		}
	}
	return "unmatched"
}
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rw := response.NewResponseWriter(w)
		next.ServeHTTP(rw, r)
		method := r.Method
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		default:
			method = "OTHER"
		}
		key := label{method: method, route: m.route(method, r.URL.Path), status: rw.GetStatusCode()}
		seconds := time.Since(started).Seconds()
		m.mu.Lock()
		v := m.values[key]
		if v == nil {
			v = &sample{buckets: make([]uint64, len(buckets))}
			m.values[key] = v
		}
		v.count++
		v.seconds += seconds
		for i, b := range buckets {
			if seconds <= b {
				v.buckets[i]++
			}
		}
		m.mu.Unlock()
	})
}
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(m.token) < 32 || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")), []byte(m.token)) != 1 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintln(w, "# TYPE lms_http_requests_total counter\n# TYPE lms_http_request_duration_seconds histogram")
	m.mu.Lock()
	keys := make([]label, 0, len(m.values))
	for k := range m.values {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.route != b.route {
			return a.route < b.route
		}
		if a.method != b.method {
			return a.method < b.method
		}
		return a.status < b.status
	})
	for _, k := range keys {
		v := m.values[k]
		labels := fmt.Sprintf(`method=%q,route=%q,status=%q`, k.method, k.route, fmt.Sprint(k.status))
		fmt.Fprintf(w, "lms_http_requests_total{%s} %d\n", labels, v.count)
		for i, b := range buckets {
			fmt.Fprintf(w, "lms_http_request_duration_seconds_bucket{%s,le=%q} %d\n", labels, fmt.Sprint(b), v.buckets[i])
		}
		fmt.Fprintf(w, "lms_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\nlms_http_request_duration_seconds_sum{%s} %g\nlms_http_request_duration_seconds_count{%s} %d\n", labels, v.count, labels, v.seconds, labels, v.count)
	}
	m.mu.Unlock()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	fmt.Fprintf(w, "lms_process_uptime_seconds %g\nlms_process_goroutines %d\nlms_process_heap_bytes %d\n", time.Since(m.started).Seconds(), runtime.NumGoroutine(), mem.HeapAlloc)
	if m.Probe != nil {
		values := m.Probe()
		names := make([]string, 0, len(values))
		for k := range values {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			if strings.HasPrefix(name, "lms_") {
				fmt.Fprintf(w, "%s %g\n", name, values[name])
			}
		}
	}
}
