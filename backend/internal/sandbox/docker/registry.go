package docker

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"

	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// sourceRef is the local tag of an image imported by digest, which Docker load can't record, or for a build, which must not move the tag sandboxes start from
func sourceRef(ref, platform string) string {
	return fmt.Sprintf("umpteenth-source:%x", sha256.Sum256([]byte(ref+" "+platform)))
}

// pullGuarded downloads registry data through the egress guard and imports it under a local tag without letting Docker contact that registry
func (a *Adapter) pullGuarded(ctx context.Context, ref, platform, local string) error {
	parsed, err := name.ParseReference(ref)
	if err != nil {
		return err
	}
	transport := &struct{ http.RoundTripper }{sandbox.LimitRegistryMetadata(a.cfg.RegistryTransport)}
	opts := []remote.Option{remote.WithContext(ctx), remote.WithAuth(authn.Anonymous), remote.WithTransport(transport)}
	// Pick the engine's platform rather than the server's, which may run on a different machine
	if platform == "" {
		info, err := a.cli.Info(ctx)
		if err != nil {
			return err
		}
		platform = info.OSType + "/" + normalizeArch(info.Architecture)
	}
	parts := strings.Split(platform, "/")
	if len(parts) < 2 || len(parts) > 3 {
		return fmt.Errorf("invalid image platform %q", platform)
	}
	target := v1.Platform{OS: parts[0], Architecture: parts[1]}
	if len(parts) == 3 {
		target.Variant = parts[2]
	}
	opts = append(opts, remote.WithPlatform(target))
	img, err := remote.Image(parsed, opts...)
	if err != nil {
		return fmt.Errorf("failed to fetch image %s: %w", ref, err)
	}

	// Build steps run in containers that inherit the labels of their base image, which tools on the Docker host such as Traefik act on, so no import keeps any
	config, err := img.ConfigFile()
	if err != nil {
		return fmt.Errorf("failed to fetch image %s: %w", ref, err)
	}
	config = config.DeepCopy()
	config.Config.Labels = nil
	img, err = mutate.ConfigFile(img, config)
	if err != nil {
		return err
	}
	tag, err := name.ParseReference(local)
	if err != nil {
		return err
	}

	// Only layers are left to download, which are streamed and can be of any size
	transport.RoundTripper = a.cfg.RegistryTransport

	// A digest names fixed content, so an image that was imported before isn't downloaded again
	// Platforms share the digest of a multi-platform image, so the import must also be the one for this platform
	if strings.Contains(ref, "@") {
		imported, err := a.cli.ImageInspect(ctx, local)
		if err == nil && imported.Architecture == config.Architecture && slices.EqualFunc(imported.RootFS.Layers, config.RootFS.DiffIDs, func(layer string, id v1.Hash) bool { return layer == id.String() }) {
			return nil
		}
	}

	// Stream the archive without buffering layers in host memory, and unblock its writer whenever the engine stops reading
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	done := make(chan error, 1)
	go func() { err := tarball.Write(tag, img, writer); _ = writer.CloseWithError(err); done <- err }()
	stop := context.AfterFunc(ctx, func() { _ = reader.CloseWithError(ctx.Err()) })
	defer stop()
	response, err := a.cli.ImageLoad(ctx, reader)
	if err != nil {
		_ = reader.CloseWithError(err)
		<-done //nolint:errcheck // the load error already explains the failure
		return err
	}
	err = readProgress(response.Body, nil)
	_ = response.Body.Close()
	_ = reader.CloseWithError(err)
	archiveErr := <-done
	if err != nil {
		return err
	}
	return archiveErr
}

// imageRef preserves registry digests for trusted engine pulls and uses local tags only for guarded archive imports
func (a *Adapter) imageRef(ref string) string {
	if a.cfg.RegistryTransport != nil && !a.onRegistry(ref) && strings.Contains(ref, "@") {
		return sourceRef(ref, "")
	}
	return ref
}
