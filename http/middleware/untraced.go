package middleware

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// untracedPaths are the paths that never get a span. They are hit by
// machines on a timer, not by users: the Kubernetes startup, liveness and
// readiness probes (livenessProbePath and readinessProbePath in the Helm
// values, /healthcheck by default) and the Prometheus scrape. Tracing them
// sends one single-span trace per probe to Tempo and buries the real ones.
var untracedPaths = map[string]struct{}{
	"/healthcheck": {},
	"/metrics":     {},
}

// IsUntracedPath reports whether a request for path must not produce spans.
// Every span source on the HTTP path (the gzip and tracing middlewares and the
// muxtrace router) asks this, so the list lives in one place.
func IsUntracedPath(path string) bool {
	_, ok := untracedPaths[path]
	return ok
}

// IsUntracedRequest is IsUntracedPath for a request, in the shape
// muxtrace.WithIgnoreRequest takes.
func IsUntracedRequest(r *http.Request) bool {
	return IsUntracedPath(r.URL.Path)
}

// withRemoteParent returns ctx carrying the caller's trace context from the
// traceparent header, unless ctx already has a span. Whichever middleware runs
// first adopts the caller's trace; the ones inside it then nest under its span
// instead of replacing it with the remote parent, which would orphan the outer
// span in a trace of its own.
func withRemoteParent(ctx context.Context, r *http.Request) context.Context {
	if trace.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	return propagation.TraceContext{}.Extract(ctx, propagation.HeaderCarrier(r.Header))
}
