//go:build unit

package docker

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	dockerspec "github.com/moby/docker-image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"encoding/base64"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/sandbox/dockerfile"
	"net/url"
)

func TestJobImagesAreOnlyPulledFromTheConfiguredRegistry(t *testing.T) {
	// Without a registry no job image may be pulled, since its name would resolve to Docker Hub
	a := &Adapter{}
	assert.False(t, a.onRegistry("umpteenth/job-0190a1b2-c3d4:0123456789abcdef"))
	assert.False(t, a.onRegistry("docker.io/umpteenth/job-0190a1b2-c3d4:0123456789abcdef"))

	// With a registry only its own repositories are pulled
	a.cfg.Registry = "https://ghcr.io/acme/jobs/"
	assert.True(t, a.onRegistry("ghcr.io/acme/jobs/job-1:abc"))
	assert.False(t, a.onRegistry("ghcr.io/acme/other/job-1:abc"))
	assert.False(t, a.onRegistry("umpteenth/job-1:abc"), "a job image built before the registry was configured is still local only")

	// A Docker Hub namespace as the registry matches the familiar form of the name
	a.cfg.Registry = "acme"
	assert.True(t, a.onRegistry("acme/job-1:abc"))
	assert.True(t, a.onRegistry("docker.io/acme/job-1:abc"))

	a.cfg.Registry = "localhost:5000"
	assert.True(t, a.onRegistry("localhost:5000/job-1:abc"))
}

func TestIsLocalJobImage(t *testing.T) {
	assert.True(t, isLocalJobImage("umpteenth/job-0190a1b2-c3d4:0123456789abcdef"))
	assert.True(t, isLocalJobImage("docker.io/umpteenth/job-1:abc"))
	assert.False(t, isLocalJobImage("debian:trixie-slim"))
	assert.False(t, isLocalJobImage("umpteenth-sandboxtest/job-1:ok"))
	assert.False(t, isLocalJobImage("ghcr.io/umpteenth/job-1:abc"))
}

// Docker Hub's umpteenth/job-… repositories belong to whoever registered the name, and loading an image from there would move the tag a job's runs start from
func TestBuildsNeverPullAJobImageFromDockerHub(t *testing.T) {
	a := &Adapter{log: slog.New(slog.DiscardHandler), cli: triggerEngine(t, nil), cfg: Config{RegistryTransport: http.DefaultTransport}}
	_, err := a.BuildImage(t.Context(), sandbox.BuildSpec{Dockerfile: "FROM scratch\nCOPY --from=umpteenth/job-1:abc /x /x\n", Tag: "test"})
	require.ErrorContains(t, err, "cannot build on the job image")
}

// triggerEngine answers image inspections with the ONBUILD triggers of each image it holds
func triggerEngine(t *testing.T, triggers map[string][]string) *client.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{version}/images/{name}/json", func(w http.ResponseWriter, r *http.Request) {
		onBuild, ok := triggers[r.PathValue("name")]
		if !ok {
			http.Error(w, `{"message":"No such image"}`, http.StatusNotFound)
			return
		}
		inspect := image.InspectResponse{Config: &dockerspec.DockerOCIImageConfig{}}
		inspect.Config.OnBuild = onBuild
		_ = json.NewEncoder(w).Encode(inspect)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cli, err := client.NewClientWithOpts(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithVersion("1.47"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })
	return cli
}

// The classic builder runs a base image's ONBUILD triggers in the engine, where an ADD would fetch from the host's network
func TestCheckBaseImagesRefusesAddTriggers(t *testing.T) {
	a := &Adapter{log: slog.New(slog.DiscardHandler), cli: triggerEngine(t, map[string][]string{
		"plain:1":   nil,
		"runs:1":    {"RUN echo hi"},
		"fetches:1": {"RUN echo hi", "ADD https://example.com/file /file"},
	})}
	_, err := a.BuildImage(t.Context(), sandbox.BuildSpec{Dockerfile: "FROM fetches:1\n", Tag: "test"})
	require.ErrorIs(t, err, dockerfile.ErrAdd)
}

func TestClassicBuildEnforcesExecutionLimitsAndReceivesNoCredentials(t *testing.T) {
	var limits url.Values
	var authHeader string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{version}/build", func(w http.ResponseWriter, r *http.Request) {
		limits, authHeader = r.URL.Query(), r.Header.Get("X-Registry-Config")
		_, _ = w.Write([]byte(`{"stream":"built\n"}`))
	})
	mux.HandleFunc("GET /{version}/images/{name}/json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Id":"sha256:fixture","Size":1}`))
	})
	engine := httptest.NewServer(mux)
	t.Cleanup(engine.Close)
	cli, err := client.NewClientWithOpts(client.WithHost("tcp://"+strings.TrimPrefix(engine.URL, "http://")), client.WithVersion("1.47"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })
	a := &Adapter{cli: cli, log: slog.New(slog.DiscardHandler), cfg: Config{Registry: "ghcr.io/acme/jobs", RegistryUsername: "fixture", RegistryPassword: "fixture"}}
	_, err = a.BuildImage(t.Context(), sandbox.BuildSpec{Dockerfile: "FROM scratch\nLABEL test=true\n", Tag: "fixture"})
	require.NoError(t, err)
	require.Equal(t, "100000", limits.Get("cpuperiod"))
	require.Equal(t, "100000", limits.Get("cpuquota"))
	require.Equal(t, "1073741824", limits.Get("memory"))
	require.Equal(t, "1073741824", limits.Get("memswap"))
	if authHeader != "" {
		data, err := base64.URLEncoding.DecodeString(authHeader)
		require.NoError(t, err)
		var auth map[string]any
		require.NoError(t, json.Unmarshal(data, &auth))
		require.Empty(t, auth)
	}
}

func TestCallerSelectedImagesCannotBorrowRegistryCredentials(t *testing.T) {
	a := &Adapter{cfg: Config{Registry: "ghcr.io/acme/jobs"}}
	for _, spec := range []sandbox.Spec{
		{JobID: "1", Image: "ghcr.io/acme/jobs/job-2:ready"},
		{Image: "ghcr.io/acme/jobs/job-1:ready"},
	} {
		_, err := a.Create(t.Context(), spec)
		require.ErrorContains(t, err, "another job")
	}

	// Without a registry, job images only exist on the host
	_, err := (&Adapter{}).Create(t.Context(), sandbox.Spec{JobID: "1", Image: "umpteenth/job-2:ready"})
	require.ErrorContains(t, err, "another job")
}

// The engine resolves e6 to any image whose ID starts with it, such as another workspace's job image
func TestCallerSelectedImagesAreNeverImageIDs(t *testing.T) {
	var inspected []string
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, ok := strings.CutPrefix(r.URL.Path, "/v1.47/images/"); ok {
			inspected = append(inspected, strings.TrimSuffix(name, "/json"))
		}
		http.Error(w, `{"message":"No such image"}`, http.StatusNotFound)
	}))
	t.Cleanup(engine.Close)
	cli, err := client.NewClientWithOpts(client.WithHost("tcp://"+strings.TrimPrefix(engine.URL, "http://")), client.WithVersion("1.47"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })
	a := &Adapter{cli: cli, log: slog.New(slog.DiscardHandler), cfg: Config{RegistryTransport: http.DefaultTransport}}

	for _, image := range []string{"e6", "sha256:ab", strings.Repeat("a", 64)} {
		_, err := a.Create(t.Context(), sandbox.Spec{Image: image})
		require.Error(t, err, image)
	}
	require.Equal(t, []string{"docker.io/library/e6", "docker.io/library/sha256:ab"}, inspected)
}
