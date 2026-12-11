package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// recordSpans installs an in-memory span recorder as the global tracer
// provider for the duration of the test.
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return recorder
}

// serverChain wraps handler the way SetupServerWithContext does: gzip outside,
// HTTP tracing inside.
func serverChain(handler http.Handler) http.Handler {
	return GzipMiddleware()(TracingMiddleware()(handler))
}

// fakeGraphQL stands in for the GraphQL handler: it starts a span from the
// request context, as the gqlgen tracing extension does.
var fakeGraphQL = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	_, span := otel.Tracer("test").Start(r.Context(), "GraphQL query")
	span.End()
	w.Write([]byte(`{"data":{}}`))
})

func ended(r *tracetest.SpanRecorder) map[string]sdktrace.ReadOnlySpan {
	spans := map[string]sdktrace.ReadOnlySpan{}
	for _, s := range r.Ended() {
		spans[s.Name()] = s
	}
	return spans
}

func TestIsUntracedPath(t *testing.T) {
	for path, want := range map[string]bool{
		"/healthcheck":   true,
		"/metrics":       true,
		"/graphql":       false,
		"/ui/playground": false,
		"/":              false,
	} {
		assert.Equal(t, want, IsUntracedPath(path), path)
	}
}

func TestProbesProduceNoSpans(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("OK")) })
	for _, path := range []string{"/healthcheck", "/metrics"} {
		t.Run(path, func(t *testing.T) {
			recorder := recordSpans(t)
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
			rec := httptest.NewRecorder()

			serverChain(ok).ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "OK", rec.Body.String(), "probe responses stay uncompressed")
			assert.Empty(t, recorder.Started(), "no span may be started for %s", path)
		})
	}
}

func TestGraphQLSpansNest(t *testing.T) {
	recorder := recordSpans(t)
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"{__typename}"}`))
	req.Header.Set("Accept-Encoding", "gzip")

	serverChain(fakeGraphQL).ServeHTTP(httptest.NewRecorder(), req)

	spans := ended(recorder)
	require.Len(t, spans, 3, "spans: %v", spans)
	gz, httpSpan, gql := spans["GzipMiddleware"], spans["HTTP POST /graphql"], spans["GraphQL query"]
	require.NotNil(t, gz)
	require.NotNil(t, httpSpan)
	require.NotNil(t, gql)

	assert.False(t, gz.Parent().IsValid(), "with no caller trace the gzip span is the root")
	assert.Equal(t, gz.SpanContext().TraceID(), httpSpan.SpanContext().TraceID())
	assert.Equal(t, gz.SpanContext().SpanID(), httpSpan.Parent().SpanID(), "HTTP span is a child of the gzip span")
	assert.Equal(t, httpSpan.SpanContext().SpanID(), gql.Parent().SpanID(), "GraphQL span is a child of the HTTP span")
}

// A request from the gateway carries a traceparent. Every span must join that
// trace; before this fix the HTTP span adopted the remote parent itself and
// left GzipMiddleware alone in a single-span trace of its own.
func TestGraphQLSpansJoinCallerTrace(t *testing.T) {
	recorder := recordSpans(t)
	callerTrace, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	callerSpan, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"{__typename}"}`))
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("traceparent", "00-"+callerTrace.String()+"-"+callerSpan.String()+"-01")

	serverChain(fakeGraphQL).ServeHTTP(httptest.NewRecorder(), req)

	spans := ended(recorder)
	require.Len(t, spans, 3, "spans: %v", spans)
	gz, httpSpan, gql := spans["GzipMiddleware"], spans["HTTP POST /graphql"], spans["GraphQL query"]
	require.NotNil(t, gz)
	require.NotNil(t, httpSpan)
	require.NotNil(t, gql)

	for name, s := range spans {
		assert.Equal(t, callerTrace, s.SpanContext().TraceID(), "%s is in the caller's trace", name)
	}
	assert.Equal(t, callerSpan, gz.Parent().SpanID(), "gzip span is a child of the caller's span")
	assert.Equal(t, gz.SpanContext().SpanID(), httpSpan.Parent().SpanID(), "HTTP span is a child of the gzip span")
	assert.Equal(t, httpSpan.SpanContext().SpanID(), gql.Parent().SpanID(), "GraphQL span is a child of the HTTP span")
}
