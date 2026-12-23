//go:build unit

package kubernetes

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/go-containerregistry/pkg/name"
	ggcrregistry "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"k8s.io/client-go/rest"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/stonith404/umpteenth/backend/internal/egress"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// testAdapter is an adapter that never talks to a cluster, for the pure parts
func testAdapter(t *testing.T, cfg Config) *Adapter {
	t.Helper()
	if cfg.InstanceID == "" {
		cfg.InstanceID = "instance-1"
	}
	cfg.BrokerHost = "10.1.2.3"
	cfg.BrokerPort = 8081
	cfg.BootstrapImage = "ghcr.io/stonith404/umpteenth:1.0.0"
	selector, err := parseNodeSelector(cfg.NodeSelector)
	require.NoError(t, err)
	selector[corev1.LabelArchStable] = "arm64"
	tolerations, err := parseTolerations(cfg.Tolerations)
	require.NoError(t, err)
	return &Adapter{cfg: cfg, ns: "sandboxes", arch: "arm64", nodeSelector: selector, tolerations: tolerations, ephemeralStorage: resource.MustParse("10Gi")}
}

func TestPodSpecMountsHostFolders(t *testing.T) {
	a := testAdapter(t, Config{})
	pod := a.podSpec("ump-run-4", sandbox.Spec{
		RunID: "run-4", Image: "debian", AgentUser: sandbox.UserAgent, Network: sandbox.NetworkNone,
		Mounts: []sandbox.Mount{
			{Name: "www", Path: "backups/db/site", Mode: sandbox.ModeReadWrite},
			{Name: "logs", Path: "backups/db/logs", Mode: sandbox.ModeReadOnly},
		},
	})

	// Every mount is a volume of its own, so one claim can carry two folders under two names
	require.Len(t, pod.Spec.Volumes, 3)
	for i, want := range []struct{ claim, subPath, target string }{
		{"backups", "db/site", "/ump/folders/www"},
		{"backups", "db/logs", "/ump/folders/logs"},
	} {
		vol := pod.Spec.Volumes[i+1]
		require.NotNil(t, vol.PersistentVolumeClaim)
		assert.Equal(t, want.claim, vol.PersistentVolumeClaim.ClaimName)

		m := pod.Spec.Containers[0].VolumeMounts[i+1]
		assert.Equal(t, vol.Name, m.Name)
		assert.Equal(t, want.target, m.MountPath)
		assert.Equal(t, want.subPath, m.SubPath)
	}
	assert.False(t, pod.Spec.Containers[0].VolumeMounts[1].ReadOnly)
	assert.True(t, pod.Spec.Containers[0].VolumeMounts[2].ReadOnly)
	assert.False(t, pod.Spec.Volumes[1].PersistentVolumeClaim.ReadOnly)
	assert.True(t, pod.Spec.Volumes[2].PersistentVolumeClaim.ReadOnly)

	// The image is checked for links on the way to every mount in a container of its own, where no folder is mounted yet
	require.Len(t, pod.Spec.InitContainers, 2)
	check := pod.Spec.InitContainers[1]
	assert.Equal(t, "debian", check.Image)
	assert.Equal(t, []string{bootstrapUmp, "check-dirs", bootstrapDir, "/ump/folders/www", "/ump/folders/logs"}, check.Command)
	assert.Equal(t, []corev1.VolumeMount{{Name: "ump", MountPath: bootstrapDir, ReadOnly: true}}, check.VolumeMounts)
}

func TestPodSpecHardensTheSandbox(t *testing.T) {
	a := testAdapter(t, Config{RuntimeClass: "gvisor", NodeSelector: []string{"pool=sandboxes"}})
	pod := a.podSpec("ump-run-1", sandbox.Spec{RunID: "run-1", JobID: "job", WorkspaceID: "ws", Image: "debian", AgentUser: sandbox.UserAgent, Network: sandbox.NetworkInternet, TTL: time.Hour})

	// No API credentials, no service variables, no restarts, and a deadline behind the TTL
	spec := pod.Spec
	assert.False(t, *spec.AutomountServiceAccountToken)
	assert.False(t, *spec.EnableServiceLinks)
	assert.Equal(t, corev1.RestartPolicyNever, spec.RestartPolicy)
	assert.Equal(t, int64(3660), *spec.ActiveDeadlineSeconds)
	assert.Equal(t, "gvisor", *spec.RuntimeClassName)
	assert.Equal(t, map[string]string{"pool": "sandboxes", corev1.LabelArchStable: "arm64"}, spec.NodeSelector)

	// The sandbox runs ump init as root with only the capabilities the shim needs, and its environment comes from the Secret
	c := spec.Containers[0]
	assert.Equal(t, []string{bootstrapDir + "/ump", "init", "--install", "--proxied", "--ttl", "1h0m0s"}, c.Command)
	assert.Equal(t, int64(0), *c.SecurityContext.RunAsUser)
	assert.False(t, *c.SecurityContext.AllowPrivilegeEscalation)
	assert.Equal(t, []corev1.Capability{"ALL"}, c.SecurityContext.Capabilities.Drop)
	assert.ElementsMatch(t, []corev1.Capability{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETUID", "SETGID", "KILL"}, c.SecurityContext.Capabilities.Add)
	assert.Empty(t, c.Env)
	assert.Equal(t, "ump-run-1"+envSecretSuffix, c.EnvFrom[0].SecretRef.Name)
	assert.Equal(t, "1", c.Resources.Limits.Cpu().String())
	assert.Equal(t, "1Gi", c.Resources.Limits.Memory().String())
	assert.Equal(t, c.Resources.Limits.Cpu(), c.Resources.Requests.Cpu())
	assert.Equal(t, c.Resources.Limits.Memory(), c.Resources.Requests.Memory())

	// The disk limit is explicitly not reserved, since Kubernetes would otherwise reserve all of it on the node
	assert.Equal(t, "10Gi", c.Resources.Limits.StorageEphemeral().String())
	request, set := c.Resources.Requests[corev1.ResourceEphemeralStorage]
	assert.True(t, set)
	assert.True(t, request.IsZero())

	// A proxied sandbox resolves nothing itself, so it gets a resolver that fails at once
	assert.Equal(t, corev1.DNSNone, spec.DNSPolicy)

	// The NetworkPolicies select the pod by these labels
	assert.Equal(t, roleSandbox, pod.Labels[labelRole])
	assert.Equal(t, "internet", pod.Labels[labelNetwork])
	assert.Equal(t, "run-1", pod.Annotations[annotationRun])
}

func TestPodSpecOfRootAndUnrestrictedSandboxes(t *testing.T) {
	a := testAdapter(t, Config{AllowUnrestricted: true})
	pod := a.podSpec("ump-run-2", sandbox.Spec{RunID: "run-2", Image: "debian", AgentUser: sandbox.UserRoot, Network: sandbox.NetworkUnrestricted})

	// Root keeps the runtime's default capabilities, and an unrestricted sandbox resolves names through the cluster
	assert.Nil(t, pod.Spec.Containers[0].SecurityContext.Capabilities)
	assert.Empty(t, pod.Spec.DNSPolicy)
	assert.Nil(t, pod.Spec.ActiveDeadlineSeconds)
	assert.NotContains(t, pod.Spec.Containers[0].Command, "--proxied")
}

func TestRootExecsRunTheReadOnlyUmp(t *testing.T) {
	// The sandbox mounts the bootstrap copy read-only, so the agent can't replace what root runs
	a := testAdapter(t, Config{})
	pod := a.podSpec("ump-run-3", sandbox.Spec{RunID: "run-3", Image: "debian", AgentUser: sandbox.UserAgent, Network: sandbox.NetworkNone})
	assert.Equal(t, []corev1.VolumeMount{{Name: "ump", MountPath: bootstrapDir, ReadOnly: true}}, pod.Spec.Containers[0].VolumeMounts)

	// The shim runs as root, so it comes from that volume rather than from the image's /usr/local/bin
	cmd, _, _, err := (&podSandbox{a: a, agentUser: sandbox.UserAgent}).shimCommand(sandbox.ExecRequest{Cmd: []string{"true"}})
	require.NoError(t, err)
	assert.Equal(t, bootstrapUmp, cmd[0])
}

func TestSandboxEnvPointsAtThePodIP(t *testing.T) {
	a := testAdapter(t, Config{})
	env := envMap(sandbox.BrokerEnv(sandbox.Spec{RunID: "r", Network: sandbox.NetworkInternet, Broker: sandbox.BrokerAccess{Token: "tok"}}, a.brokerAddr(), nil))
	assert.Equal(t, "http://10.1.2.3:8081", env["UMP_BROKER_URL"])
	assert.Equal(t, "http://ump:tok@10.1.2.3:8081", env["HTTPS_PROXY"])
	assert.Equal(t, "10.1.2.3,localhost,127.0.0.1", env["NO_PROXY"])

	// An IPv6 pod IP is bracketed in URLs but not in NO_PROXY
	a.cfg.BrokerHost = "fd00::5"
	env = envMap(sandbox.BrokerEnv(sandbox.Spec{Network: sandbox.NetworkInternet}, a.brokerAddr(), nil))
	assert.Equal(t, "http://[fd00::5]:8081", env["UMP_BROKER_URL"])
	assert.Equal(t, "fd00::5,localhost,127.0.0.1", env["NO_PROXY"])
}

func TestParseTolerations(t *testing.T) {
	got, err := parseTolerations([]string{"dedicated=sandboxes:NoSchedule", "gpu:NoExecute", "spot", "zone=a"})
	require.NoError(t, err)
	assert.Equal(t, []corev1.Toleration{
		{Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "sandboxes", Effect: corev1.TaintEffectNoSchedule},
		{Key: "gpu", Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoExecute},
		{Key: "spot", Operator: corev1.TolerationOpExists},
		{Key: "zone", Operator: corev1.TolerationOpEqual, Value: "a"},
	}, got)

	_, err = parseTolerations([]string{"key:Sometimes"})
	assert.Error(t, err)
	_, err = parseNodeSelector([]string{"no-value"})
	assert.Error(t, err)
}

func TestNamesAndLabelsFitKubernetes(t *testing.T) {
	assert.Equal(t, "ump-01a0ee0b-f936-73b8-bb26-99bbcfb3020d", objectName(podPrefix, "01A0EE0B-f936-73b8-bb26-99bbcfb3020d"))
	hashed := objectName(podPrefix, "run with spaces")
	assert.True(t, strings.HasPrefix(hashed, podPrefix))
	assert.Regexp(t, `^[a-z0-9-]+$`, hashed)

	long := strings.Repeat("x", 80)
	assert.LessOrEqual(t, len(labelValue(long)), 63)
	assert.Equal(t, "a-b", labelValue("a b"))
	assert.NotEqual(t, labelValue(long), labelValue(long+"y"))
}

func TestRuntimeIsolation(t *testing.T) {
	assert.Equal(t, sandbox.IsolationGVisor, runtimeIsolation("gvisor"))
	assert.Equal(t, sandbox.IsolationMicroVM, runtimeIsolation("kata-qemu"))
	assert.Equal(t, sandbox.IsolationContainer, runtimeIsolation(""))
}

func TestContainerAddressCoversTheClusterRanges(t *testing.T) {
	a := testAdapter(t, Config{ClusterRanges: []netip.Prefix{netip.MustParsePrefix("10.244.0.0/16"), netip.MustParsePrefix("10.96.0.0/12")}})
	assert.True(t, a.ContainerAddress(netip.MustParseAddr("10.244.3.7")))
	assert.True(t, a.ContainerAddress(netip.MustParseAddr("::ffff:10.96.0.1")))
	assert.False(t, a.ContainerAddress(netip.MustParseAddr("192.168.1.10")))
}

// recordingTransport notes the hosts it was asked to reach and fails every request
type recordingTransport struct{ hosts []string }

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.hosts = append(r.hosts, req.URL.Host)
	return nil, errors.New("refused")
}

// A Dockerfile names the registries base images are resolved in, so every lookup outside the configured registry goes through the guarded transport
func TestRegistryLookupsOutsideTheRegistryUseTheGuardedTransport(t *testing.T) {
	guarded := &recordingTransport{}
	a := testAdapter(t, Config{Registry: "registry.invalid/jobs", RegistryTransport: guarded})

	_, err := (&Builder{a}).ResolveDigest(t.Context(), "10.0.0.5:5000/tools:1")
	require.Error(t, err)
	require.NotEmpty(t, guarded.hosts)
	for _, host := range guarded.hosts {
		assert.Equal(t, "10.0.0.5:5000", host)
	}

	// The configured registry is the operator's choice and keeps the default transport
	own, err := a.parseRef("registry.invalid/jobs/job-1:abc")
	require.NoError(t, err)
	other, err := a.parseRef("ghcr.io/acme/tool:1")
	require.NoError(t, err)
	assert.Len(t, a.remoteOptions(t.Context(), other), len(a.remoteOptions(t.Context(), own))+1)
}

// Unknown cluster ranges could be anywhere in the private network, where a job that may reach it would otherwise reach pods and Services through the broker
func TestContainerAddressFailsClosedWithoutClusterRanges(t *testing.T) {
	a := testAdapter(t, Config{})
	assert.True(t, a.ContainerAddress(netip.MustParseAddr("10.244.3.7")))
	assert.True(t, a.ContainerAddress(netip.MustParseAddr("::ffff:172.20.0.5")))
	assert.True(t, a.ContainerAddress(netip.MustParseAddr("100.64.1.2")))
	assert.False(t, a.ContainerAddress(netip.MustParseAddr("93.184.216.34")))
}

// Pods with public addresses look like the internet to the egress proxy, so their networks have to be known
func TestPublicPodAddressesNeedClusterRanges(t *testing.T) {
	address := func(cidr string) net.Addr {
		ip, ipNet, err := net.ParseCIDR(cidr)
		require.NoError(t, err)
		return &net.IPNet{IP: ip, Mask: ipNet.Mask}
	}
	private := []net.Addr{address("127.0.0.1/8"), address("::1/128"), address("10.244.0.7/24"), address("fd00:10:244::7/64"), address("fe80::1/64")}
	dualStack := append(slices.Clone(private), address("2600:1f13::7/128"))

	unlisted := testAdapter(t, Config{})
	require.NoError(t, unlisted.checkPodAddresses(private))
	require.ErrorContains(t, unlisted.checkPodAddresses(dualStack), "2600:1f13::7")

	// A list that leaves the public network out is as open as none
	assert.Error(t, testAdapter(t, Config{ClusterRanges: []netip.Prefix{netip.MustParsePrefix("10.244.0.0/16")}}).checkPodAddresses(dualStack))
	assert.NoError(t, testAdapter(t, Config{ClusterRanges: []netip.Prefix{netip.MustParsePrefix("2600:1f13::/56")}}).checkPodAddresses(dualStack))
}

// fakeCluster writes a kubeconfig for an API server that only answers the version endpoint
func fakeCluster(t *testing.T) string {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_, _ = w.Write([]byte(`{"gitVersion":"v1.35.0"}`))
			return
		}
		http.Error(w, "discovery denied", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	config := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(config, []byte("apiVersion: v1\nkind: Config\nclusters:\n- name: test\n  cluster:\n    server: "+srv.URL+"\ncontexts:\n- name: test\n  context:\n    cluster: test\ncurrent-context: test\n"), 0600))
	return config
}

func TestFoldersNameAClaimAndASubpath(t *testing.T) {
	config := fakeCluster(t)
	adapter := func(folder string) error {
		_, err := newAdapter(t.Context(), Config{InstanceID: "test", DefaultImage: "alpine", BrokerHost: "10.1.2.3", Kubeconfig: config, EphemeralStorage: "10Gi", Folders: []sandbox.Folder{{Path: folder, Mode: sandbox.ModeReadOnly}}, Logger: slog.New(slog.DiscardHandler)})
		return err
	}

	// Claim names are DNS subdomains, so they may contain dots
	require.NoError(t, adapter("backups"))
	require.NoError(t, adapter("backups.prod/db"))

	// A host path, an invalid claim name or an unclean subpath is refused
	for _, folder := range []string{"/var/www", "Backups/db", "backups/db/", "backups//db"} {
		require.ErrorContains(t, adapter(folder), "pvc_name", folder)
	}
}

func TestNetworkGateStartsClosedAndRetriesUnknownTarget(t *testing.T) {
	config := fakeCluster(t)
	a, err := newAdapter(t.Context(), Config{InstanceID: "test", DefaultImage: "alpine", BrokerHost: "10.1.2.3", Kubeconfig: config, EphemeralStorage: "10Gi", RequireNetworkPolicy: true, Logger: slog.New(slog.DiscardHandler)})
	require.NoError(t, err)
	require.ErrorContains(t, a.networkProblem(), "not passed yet")
	_, err = a.Create(t.Context(), sandbox.Spec{})
	require.Error(t, err)
	a.checkNetwork(t.Context())
	require.ErrorContains(t, a.networkProblem(), "address is unknown")
	a.checkNetwork(t.Context())
	require.Error(t, a.networkProblem())
}

func TestBuildPodIsolatesProcessesAndBoundsResources(t *testing.T) {
	for _, address := range []string{"", "tcp://buildkit:1234"} {
		a := testAdapter(t, Config{Registry: "ghcr.io/acme/jobs", BuildkitAddress: address})
		b := &Builder{Adapter: a}
		ref, err := name.ParseReference("ghcr.io/acme/jobs/job-1:abc")
		require.NoError(t, err)
		pod := b.buildPod("build", ref, sandbox.BuildSpec{WorkspaceID: "workspace-one"})
		c := pod.Spec.Containers[0]
		require.Contains(t, c.Args, "build-arg:BUILDKIT_CACHE_MOUNT_NS=workspace-one")
		require.Contains(t, c.Args, "cmdline=dockerfile.v0")
		require.Equal(t, "1", c.Resources.Limits.Cpu().String())
		require.Equal(t, "1Gi", c.Resources.Limits.Memory().String())
		require.Equal(t, "10Gi", c.Resources.Limits.StorageEphemeral().String())
		if address == "" {
			require.False(t, *pod.Spec.HostUsers)
			require.Equal(t, corev1.UnmaskedProcMount, *c.SecurityContext.ProcMount)
			require.NotContains(t, c.Env[0].Value, "no-process-sandbox")
			require.NotNil(t, pod.Spec.Volumes[len(pod.Spec.Volumes)-1].EmptyDir.SizeLimit)
			require.Contains(t, c.VolumeMounts, corev1.VolumeMount{Name: "context", MountPath: "/etc/subuid", SubPath: "subids", ReadOnly: true})
		}
	}
}

func TestRegistryCredentialsDoNotCoverSiblingRepositories(t *testing.T) {
	a := testAdapter(t, Config{Registry: "ghcr.io/acme/jobs"})
	own, _ := name.ParseReference("ghcr.io/acme/jobs/job-1:abc")
	sibling, _ := name.ParseReference("ghcr.io/acme/other:abc")
	require.True(t, a.inRegistry(own))
	require.False(t, a.inRegistry(sibling))
}

func TestRequiredProbeTargetCannotBeSkipped(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "denied", http.StatusForbidden) }))
	t.Cleanup(srv.Close)
	kube, err := newKubeClient(&rest.Config{Host: srv.URL}, "test")
	require.NoError(t, err)
	a := &Adapter{cfg: Config{RequireNetworkPolicy: true}, kube: kube, log: slog.New(slog.DiscardHandler)}
	require.Error(t, a.probeNetwork(t.Context()))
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
}

func TestBuildPodsTrustTheExtraCACertificates(t *testing.T) {
	a := testAdapter(t, Config{Registry: "ghcr.io/acme/jobs", CACertificates: "-----BEGIN CERTIFICATE-----\n"})
	b := &Builder{Adapter: a}
	ref, err := name.ParseReference("ghcr.io/acme/jobs/job-1:abc")
	require.NoError(t, err)

	// The pod's own BuildKit reads them next to the image's bundle
	c := b.buildPod("build", ref, sandbox.BuildSpec{WorkspaceID: "workspace-one"}).Spec.Containers[0]
	require.Contains(t, c.Env, corev1.EnvVar{Name: "SSL_CERT_DIR", Value: "/etc/ssl/certs:" + buildCADir})
	require.Contains(t, c.VolumeMounts, corev1.VolumeMount{Name: "ca", MountPath: buildCADir, ReadOnly: true})

	// A client of the shared daemon pulls nothing itself
	a.cfg.BuildkitAddress = "tcp://buildkit:1234"
	c = b.buildPod("build", ref, sandbox.BuildSpec{WorkspaceID: "workspace-one"}).Spec.Containers[0]
	require.Empty(t, c.Env)
}

// Nodes pull a job's image themselves, so a job could otherwise make them connect to addresses its sandbox can't reach
func TestCreateRefusesImagesOnPrivateRegistries(t *testing.T) {
	a := testAdapter(t, Config{Registry: "10.0.0.9:5000/jobs", DefaultImage: "10.0.0.8:5000/sandbox:1", RegistryTransport: egress.New(false).HTTPClient(0).Transport})
	for _, image := range []string{"10.0.0.5:5432/x:1", "169.254.169.254/latest:1", "[::1]:5000/x:1", "localhost:5000/x:1"} {
		_, err := a.Create(t.Context(), sandbox.Spec{Image: image, JobID: "1"})
		require.ErrorIs(t, err, egress.ErrBlocked, image)
	}
}

// A node also runs images it has cached or can pull with credentials of its own, which a job could otherwise start from by naming them
func TestCreateStartsOnlyPublicImages(t *testing.T) {
	images := ggcrregistry.New()
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v2/private/") {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		images.ServeHTTP(w, r)
	}))
	t.Cleanup(registry.Close)
	public, err := name.NewTag(strings.TrimPrefix(registry.URL, "http://") + "/public:1")
	require.NoError(t, err)
	require.NoError(t, remote.Write(public, empty.Image))

	// The API server takes the environment and ends the creation at the pod
	var pods []corev1.Pod
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pods") {
			var pod corev1.Pod
			_ = json.NewDecoder(r.Body).Decode(&pod)
			pods = append(pods, pod)
			http.Error(w, "stop", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(api.Close)
	a := testAdapter(t, Config{DefaultImage: "debian", RegistryTransport: egress.New(true).HTTPClient(0).Transport})
	a.log = slog.New(slog.DiscardHandler)
	a.kube, err = newKubeClient(&rest.Config{Host: api.URL}, "test")
	require.NoError(t, err)

	_, err = a.Create(t.Context(), sandbox.Spec{Image: public.RegistryStr() + "/private/tool:1"})
	require.ErrorContains(t, err, "is public")
	require.Empty(t, pods)

	_, err = a.Create(t.Context(), sandbox.Spec{Image: public.String()})
	require.ErrorContains(t, err, "failed to create the sandbox pod")
	digest, err := empty.Image.Digest()
	require.NoError(t, err)
	require.Len(t, pods, 1)
	require.Equal(t, public.Digest(digest.String()).Name(), pods[0].Spec.Containers[0].Image)
}

// BuildKit resolves tags, indexes and variables by its own rules and with the registry credentials, so it must only get the manifests that were vetted
func TestBuildKitGetsTheVettedManifests(t *testing.T) {
	registry := httptest.NewServer(ggcrregistry.New())
	t.Cleanup(registry.Close)
	repo, err := name.NewRepository(strings.TrimPrefix(registry.URL, "http://") + "/base")
	require.NoError(t, err)

	// BuildKit would take the second manifest of this index, whose trigger copies out of an image nothing vetted
	image := func(onBuild ...string) v1.Image {
		img, err := mutate.ConfigFile(empty.Image, &v1.ConfigFile{OS: "linux", Architecture: "arm64", Config: v1.Config{OnBuild: onBuild}})
		require.NoError(t, err)
		return img
	}
	vetted := image()
	index := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: vetted, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64", Variant: "v9"}}},
		mutate.IndexAddendum{Add: image("COPY --from=private /x /x"), Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}})
	require.NoError(t, remote.WriteIndex(repo.Tag("1"), index))

	// The API server keeps the build context and ends the build there
	var buildContext corev1.ConfigMap
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&buildContext)
		http.Error(w, "stop", http.StatusInternalServerError)
	}))
	t.Cleanup(api.Close)
	a := testAdapter(t, Config{Registry: "ghcr.io/acme/jobs"})
	a.kube, err = newKubeClient(&rest.Config{Host: api.URL}, "test")
	require.NoError(t, err)

	_, err = (&Builder{a}).BuildImage(t.Context(), sandbox.BuildSpec{
		WorkspaceID: "workspace-one", Tag: "ghcr.io/acme/jobs/job-1:abc",
		Dockerfile: fmt.Sprintf("FROM %[1]s AS b\nFROM b${TARGETOS:+usybox:1}\nCOPY --from=%[1]s /x /x\n", repo.Tag("1")),
	})
	require.ErrorContains(t, err, "failed to create the build context")
	digest, err := vetted.Digest()
	require.NoError(t, err)
	pinned := repo.Digest(digest.String()).Name()
	require.Equal(t, fmt.Sprintf("FROM %[1]s AS b\nFROM b\nCOPY --from=%[1]s /x /x\n", pinned), buildContext.Data["Dockerfile"])
}
