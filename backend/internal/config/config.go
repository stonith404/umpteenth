// Package config loads the instance configuration from an optional YAML file and the environment
package config

import (
	"fmt"
	"net/netip"
	"strings"
	"time"
)

type (
	AppEnv     string
	DbProvider string
)

const (
	AppEnvProduction  AppEnv = "production"
	AppEnvDevelopment AppEnv = "development"
	AppEnvTest        AppEnv = "test"

	DbProviderSqlite   DbProvider = "sqlite"
	DbProviderPostgres DbProvider = "postgres"

	FileBackendFilesystem = "filesystem"
	FileBackendS3         = "s3"
	FileBackendDatabase   = "database"

	SandboxAdapterDocker     = "docker"
	SandboxAdapterKubernetes = "kubernetes"
	SandboxAdapterNone       = "none"
)

func (a AppEnv) IsProduction() bool { return a == AppEnvProduction }
func (a AppEnv) IsTest() bool       { return a == AppEnvTest }

// Config is the schema of the YAML config file
// The yaml tags are the only place option names are defined: every option can also be set through the environment variable EnvName derives from its YAML path
// A default tag holds the option's default, written the way its environment variable would be
type Config struct {
	App         App         `yaml:"app"`
	Server      Server      `yaml:"server"`
	Log         Log         `yaml:"log"`
	Database    Database    `yaml:"database"`
	FileStorage FileStorage `yaml:"file_storage"`
	Auth        Auth        `yaml:"auth"`
	Workspaces  Workspaces  `yaml:"workspaces"`
	MCP         MCP         `yaml:"mcp"`
	Sandbox     Sandbox     `yaml:"sandbox"`
	Runs        Runs        `yaml:"runs"`
	Network     Network     `yaml:"network"`
	Models      Models      `yaml:"models"`
	HA          HA          `yaml:"ha"`
}

type App struct {
	// URL is the public URL, used for the sign-in and MCP OAuth callbacks, webhook URLs and links in notifications
	URL string `yaml:"url" default:"http://localhost:8080"`
	Env AppEnv `yaml:"env" default:"production"`
	// DataDir holds the SQLite database and the stored files unless those are configured elsewhere
	DataDir string `yaml:"data_dir" default:"data"`
	// EncryptionKey encrypts secrets at rest and signs sessions
	EncryptionKey string `yaml:"encryption_key"`
}

type Server struct {
	Host string `yaml:"host" default:"0.0.0.0"`
	Port int    `yaml:"port" default:"8080"`
	// BrokerPort serves the API sandboxes talk to, separate from Port so the two can be exposed differently
	BrokerPort int `yaml:"broker_port" default:"8081"`
	// TrustProxy takes client IPs from X-Forwarded-For, which is only safe behind a reverse proxy that sets it
	TrustProxy bool `yaml:"trust_proxy"`
}

type Log struct {
	Level string `yaml:"level" default:"info"`
	JSON  bool   `yaml:"json"`
}

type Database struct {
	// ConnectionString is a SQLite file path or a postgres:// URL, and defaults to umpteenth.db in the data directory
	ConnectionString string `yaml:"connection_string"`
}

// Provider derives the database engine from the connection string, like Pocket ID
func (d Database) Provider() DbProvider {
	if strings.HasPrefix(d.ConnectionString, "postgres://") || strings.HasPrefix(d.ConnectionString, "postgresql://") {
		return DbProviderPostgres
	}
	return DbProviderSqlite
}

// FileStorage holds blobs such as tool outputs, artifacts and build logs
type FileStorage struct {
	Backend string `yaml:"backend" default:"filesystem"`
	// Path is the directory of the filesystem backend, and defaults to blobs in the data directory
	Path string `yaml:"path"`
	S3   S3     `yaml:"s3"`
}

type S3 struct {
	Endpoint        string `yaml:"endpoint"`
	Region          string `yaml:"region"`
	Bucket          string `yaml:"bucket"`
	AccessKeyID     string `yaml:"access_key_id"`
	SecretAccessKey string `yaml:"secret_access_key"`
	UseSSL          bool   `yaml:"use_ssl" default:"true"`
}

// Sign-in provider types, each backed by its own implementation in the auth module
const (
	AuthProviderOIDC   = "oidc"
	AuthProviderGitHub = "github"
)

type Auth struct {
	// Passkeys are accounts of Umpteenth itself that sign in with a passkey, next to the providers
	Passkeys Passkeys `yaml:"passkeys"`
	// Providers are the ways users can sign in, keyed by an ID of lowercase letters, digits and hyphens
	// Their options are set through variables like AUTH_PROVIDERS_POCKET_ID_ISSUER, where the ID's hyphens become underscores
	Providers map[string]*AuthProvider `yaml:"providers"`
}

// Passkeys are accounts that need no identity provider, so a fresh instance can be used right away
type Passkeys struct {
	// Enabled offers passkey sign-in on the login page, and the first person to open an instance without users creates its first account, an instance admin
	Enabled bool `yaml:"enabled" default:"true"`
}

// PasskeyProviderID is the sign-in provider ID of passkey accounts, which no configured provider may take
const PasskeyProviderID = "passkey"

// AuthProvider is an OAuth client users sign in through, registered with the redirect URI <app.url>/api/auth/callback/<id>
// Every type shares the options up to client_secret, and the others only apply to the type their comment names
type AuthProvider struct {
	// Type is oidc for any OpenID Connect identity provider or github for GitHub accounts
	Type string `yaml:"type"`
	// Name labels the provider's sign-in button
	Name string `yaml:"name"`
	// Icon is an image shown on the sign-in button, given as an http(s) URL or a data:image URI
	Icon string `yaml:"icon"`
	// Primary gives the provider the large sign-in button, which at most one provider can have
	Primary      bool   `yaml:"primary"`
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	// Issuer is the URL of an oidc provider
	Issuer string `yaml:"issuer"`
	// GroupsClaim names the top-level claim of an oidc provider's tokens that lists the user's groups, and defaults to groups
	GroupsClaim string `yaml:"groups_claim"`
	// AllowedGroups narrows who may sign in through an oidc provider to members of these groups, checked against the groups claim
	AllowedGroups []string `yaml:"allowed_groups"`
	// AdminGroups makes the members of these groups instance admins when they sign in through an oidc provider
	AdminGroups []string `yaml:"admin_groups"`
	// AllowedUsers are the GitHub usernames that may sign in through a github provider
	AllowedUsers []string `yaml:"allowed_users"`
	// AllowedOrganizations lets the members of these GitHub organizations sign in through a github provider
	AllowedOrganizations []string `yaml:"allowed_organizations"`
	// AdminUsers are the GitHub usernames that become instance admins when they sign in through a github provider
	AdminUsers []string `yaml:"admin_users"`
	// AdminOrganizations makes the members of these GitHub organizations instance admins when they sign in through a github provider
	AdminOrganizations []string `yaml:"admin_organizations"`
}

// Workspaces decides whether people can have several workspaces
type Workspaces struct {
	// Enabled lets people create workspaces, invite others to them and switch between them
	// When it is off, everyone who signs in shares one workspace
	Enabled bool `yaml:"enabled"`
}

// MCP configures the MCP server at /api/mcp, which agents such as Claude Code use to create and run jobs
type MCP struct {
	// OAuthProvider is the ID of an oidc provider under auth.providers whose access tokens MCP clients may sign in with, next to API tokens
	// The provider has to issue JWT access tokens for the resource <app.url>/api/mcp, as Pocket ID does for an API with that resource
	OAuthProvider string `yaml:"oauth_provider"`
}

type Sandbox struct {
	Adapter string `yaml:"adapter" default:"docker"`
	Image   string `yaml:"image" default:"ghcr.io/stonith404/umpteenth-sandbox:latest"`
	// BrokerHost overrides the address sandboxes use to reach this replica's broker
	BrokerHost string `yaml:"broker_host"`
	// AllowUnrestrictedNetwork offers jobs the unrestricted network, which bypasses the egress proxy and reaches everything the host can
	AllowUnrestrictedNetwork bool `yaml:"allow_unrestricted_network" default:"true"`
	// CACertificates is a PEM file of CA certificates that sandboxes and image builds trust next to their own, e.g. of a TLS-intercepting proxy
	CACertificates string `yaml:"ca_certificates"`
	// Folders are the base folders jobs may mount, each a path or a path with :ro or :rw, read-only without the suffix
	// A path is a host path with the docker adapter, and pvc_name/subpath with the kubernetes adapter
	Folders    []string   `yaml:"folders"`
	Registry   Registry   `yaml:"registry"`
	Docker     Docker     `yaml:"docker"`
	Kubernetes Kubernetes `yaml:"kubernetes"`
}

// Folder is one entry of sandbox.folders, where Mode is the most a job may ask for
type Folder struct {
	Path string
	Mode string
}

// FolderList parses sandbox.folders, defaulting the mode to read-only and keeping any other colon in the path
func (s Sandbox) FolderList() []Folder {
	folders := make([]Folder, 0, len(s.Folders))
	for _, entry := range s.Folders {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		f := Folder{Path: entry, Mode: "ro"}
		for _, mode := range []string{"ro", "rw"} {
			if p, ok := strings.CutSuffix(entry, ":"+mode); ok {
				f.Path, f.Mode = p, mode
			}
		}
		folders = append(folders, f)
	}
	return folders
}

// Registry stores job images so replicas share builds
type Registry struct {
	// Repository is where job images are pushed, e.g. ghcr.io/acme/umpteenth-jobs
	Repository string `yaml:"repository"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
}

type Docker struct {
	Runtime string `yaml:"runtime" default:"runc"`
	// DNS are the resolvers of unrestricted sandboxes instead of Docker's embedded DNS, which gVisor can't reach
	DNS []string `yaml:"dns"`
}

type Kubernetes struct {
	// Kubeconfig points at a kubeconfig file for running the server outside the cluster; empty uses the in-cluster service account
	Kubeconfig string `yaml:"kubeconfig"`
	// Namespace is where sandbox and build pods run, the server's own namespace when empty
	Namespace string `yaml:"namespace"`
	// BootstrapImage hands every sandbox the ump CLI from an init container, the Umpteenth image of this version when empty
	BootstrapImage string `yaml:"bootstrap_image"`
	// BuildImage runs job image builds
	BuildImage string `yaml:"build_image" default:"moby/buildkit:v0.33.1-rootless"`
	// BuildkitAddress is a BuildKit daemon that keeps the build cache, e.g. tcp://umpteenth-buildkit:1234; without it every build starts from an empty cache
	BuildkitAddress string `yaml:"buildkit_address"`
	// RuntimeClass is the RuntimeClass of sandbox pods, e.g. gvisor or kata
	RuntimeClass string `yaml:"runtime_class"`
	// EphemeralStorage is how much disk a sandbox may fill, as a Kubernetes quantity, before the kubelet evicts it
	EphemeralStorage string `yaml:"ephemeral_storage" default:"10Gi"`
	// NodeSelector are key=value node labels sandbox and build pods must run on
	NodeSelector []string `yaml:"node_selector"`
	// Tolerations let sandbox and build pods run on tainted nodes, written like taints: key=value:Effect, key:Effect or key
	Tolerations []string `yaml:"tolerations"`
	// ClusterRanges are the pod and Service networks of the cluster, which the egress proxy refuses even for jobs that may reach private networks
	ClusterRanges []string `yaml:"cluster_ranges"`
	// InsecureRegistry talks plain HTTP to sandbox.registry, e.g. to a registry inside the cluster
	InsecureRegistry bool `yaml:"insecure_registry"`
	// RequireNetworkPolicy refuses to start sandboxes when a test sandbox finds the cluster doesn't enforce their NetworkPolicies
	RequireNetworkPolicy bool `yaml:"require_network_policy" default:"true"`
}

type Runs struct {
	// MaxConcurrent is how many runs execute at once on each replica
	MaxConcurrent int `yaml:"max_concurrent" default:"3"`
	// MaxConcurrentPerOwner is how many runs execute at once over all workspaces one person owns, counted across replicas; 0 means no limit
	MaxConcurrentPerOwner int `yaml:"max_concurrent_per_owner"`
	// MaxQueuedPerOwner is how many runs may wait at once over all workspaces one person owns, beyond which triggers are refused; 0 means no limit
	MaxQueuedPerOwner int `yaml:"max_queued_per_owner"`
	// MaxStorageMBPerOwner is how much the runs, skills, job state and playbooks of all workspaces one person owns may take up, beyond which new ones are refused; 0 means no limit
	MaxStorageMBPerOwner int `yaml:"max_storage_mb_per_owner"`
	// MaxTimeoutSeconds, MaxCPUs and MaxMemoryMB cap what jobs and workspace defaults may ask for; 0 leaves only the bounds of the forms
	MaxTimeoutSeconds int `yaml:"max_timeout_seconds"`
	MaxCPUs           int `yaml:"max_cpus"`
	MaxMemoryMB       int `yaml:"max_memory_mb"`
	// RetentionDays only seeds new workspaces, which can change it in their settings
	RetentionDays int `yaml:"retention_days" default:"90"`
}

type Network struct {
	// AllowPrivateTargets lets Umpteenth itself call private addresses, e.g. a local Ollama, an MCP server on the LAN or a notification webhook
	AllowPrivateTargets bool `yaml:"allow_private_targets" default:"true"`
	// BlockedTargets are IP addresses and CIDR ranges that neither Umpteenth itself nor sandboxes may reach, e.g. the host's own public address
	BlockedTargets []string `yaml:"blocked_targets"`
	// BlockedPorts are the ports the egress proxy of sandboxes connects to on no address, e.g. 25 to keep jobs from sending spam
	BlockedPorts []string `yaml:"blocked_ports"`
}

// BlockedRanges parses the blocked targets, where a single address stands for a range of just itself
func (n Network) BlockedRanges() ([]netip.Prefix, error) {
	return parseRanges(n.BlockedTargets)
}

// ClusterPrefixes parses cluster_ranges, which takes the same entries as network.blocked_targets
func (k Kubernetes) ClusterPrefixes() ([]netip.Prefix, error) {
	return parseRanges(k.ClusterRanges)
}

// parseRanges reads single addresses and CIDR ranges
func parseRanges(entries []string) ([]netip.Prefix, error) {
	ranges := make([]netip.Prefix, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			ranges = append(ranges, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(entry)
		if err != nil {
			return nil, fmt.Errorf("%q is neither an IP address nor a CIDR range", entry)
		}
		addr = addr.Unmap()
		ranges = append(ranges, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return ranges, nil
}

type Models struct {
	// CatalogRefreshInterval is how often the models.dev catalog is fetched and every provider's model list synced; 0 keeps the catalog bundled with the build
	CatalogRefreshInterval time.Duration `yaml:"catalog_refresh_interval" default:"12h"`
}

// HA configures how replicas that share a Postgres database find each other
type HA struct {
	// ReplicaID names this replica, and defaults to the hostname
	ReplicaID string `yaml:"replica_id"`
	Actors    Actors `yaml:"actors"`
}

// Actors configures the Francis actor host, whose peer connections link the replicas
type Actors struct {
	// Host is the address other replicas reach this replica at
	Host string `yaml:"host" default:"127.0.0.1"`
	Port int    `yaml:"port" default:"7571"`
	// BindAddress is the interface the peer server listens on, and defaults to all interfaces on Postgres with a Host other replicas can reach and to Host otherwise
	BindAddress string `yaml:"bind_address"`
}
