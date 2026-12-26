// Command rootfs writes the SDK's root filesystem image with ELMOS's own
// OCI engine (the code behind 'elmos rootfs create'), to an explicit path.
//
// It exists for CI on Linux runners, where 'elmos init' (a macOS volume)
// cannot run: the creator only needs the two paths that a workspace would
// otherwise provide. See docs/developer/sdk-ci.md.
//
// For the SDK it is reproducible (SDK-R1): the image must be pinned by
// digest, -epoch fixes /init's time and the file system UUID, and -info
// records what the image is (its digests and Alpine release) for the
// SDK's manifest.
package main

import (
	"archive/tar"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/go-containerregistry/pkg/crane"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/rootfs"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

var digestRE = regexp.MustCompile(`@(sha256:[0-9a-f]{64})$`)

// pinned returns the digest of an image reference pinned by digest
// (name[:tag]@sha256:<64 hex>) and refuses any other reference.
func pinned(ref string) (string, error) {
	m := digestRE.FindStringSubmatch(ref)
	if m == nil {
		return "", fmt.Errorf("image %q is not pinned by digest (name:tag@sha256:<64 hex>)", ref)
	}
	return m[1], nil
}

// release reads /etc/alpine-release and PRETTY_NAME from /etc/os-release
// (or /usr/lib/os-release, which Alpine's /etc/os-release links to) in an
// image's flattened file system.
func release(fsTar io.Reader) (alpine, pretty string, err error) {
	tr := tar.NewReader(fsTar)
	prettyOf := map[string]string{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		switch name := strings.TrimPrefix(path.Clean("/"+h.Name), "/"); name {
		case "etc/alpine-release":
			b, err := io.ReadAll(io.LimitReader(tr, 256))
			if err != nil {
				return "", "", err
			}
			alpine = strings.TrimSpace(string(b))
		case "etc/os-release", "usr/lib/os-release":
			sc := bufio.NewScanner(io.LimitReader(tr, 64<<10))
			for sc.Scan() {
				if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
					if u, err := strconv.Unquote(v); err == nil {
						v = u
					}
					prettyOf[name] = v
				}
			}
		}
	}
	if alpine == "" {
		return "", "", errors.New("the image has no /etc/alpine-release")
	}
	pretty = prettyOf["etc/os-release"]
	if pretty == "" {
		pretty = prettyOf["usr/lib/os-release"]
	}
	return alpine, pretty, nil
}

// Info is what the SDK manifest records about the root file system.
type Info struct {
	Image          string `json:"image"`
	IndexDigest    string `json:"index_digest"`
	PlatformDigest string `json:"platform_digest"`
	AlpineRelease  string `json:"alpine_release"`
	OSRelease      string `json:"os_release"`
	SourceDate     int64  `json:"source_date_epoch"`
}

// inspect resolves the image for arm64 and reads its release, checking it
// against want when want is set.
func inspect(ctx context.Context, ref, want string, epoch int64) (*Info, error) {
	index, err := pinned(ref)
	if err != nil {
		return nil, err
	}
	p := &v1.Platform{OS: "linux", Architecture: "arm64"}
	img, err := crane.Pull(ref, crane.WithPlatform(p), crane.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("pull %s: %w", ref, err)
	}
	d, err := img.Digest()
	if err != nil {
		return nil, err
	}
	fsTar := mutate.Extract(img)
	alpine, pretty, err := release(fsTar)
	if cerr := fsTar.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if want != "" && alpine != want {
		return nil, fmt.Errorf("image %s holds Alpine %s, expected %s", ref, alpine, want)
	}
	return &Info{Image: ref, IndexDigest: index, PlatformDigest: d.String(),
		AlpineRelease: alpine, OSRelease: pretty, SourceDate: epoch}, nil
}

func main() {
	out := flag.String("out", "rootfs.ext4", "disk image to write")
	image := flag.String("image", "alpine:3", "OCI image (linux/arm64)")
	size := flag.String("size", "1G", "disk image size")
	epoch := flag.Int64("epoch", 0, "source date (seconds since 1970, UTC): reproducible image; needs an image pinned by digest")
	info := flag.String("info", "", "write what the image is (digests, Alpine release) to this JSON file; needs -epoch")
	want := flag.String("release", "", "the Alpine release the image must hold (with -info)")
	flag.Parse()

	if err := run(*out, *image, *size, *epoch, *info, *want); err != nil {
		fmt.Fprintln(os.Stderr, "rootfs:", err)
		os.Exit(1)
	}
}

func run(out, image, size string, epoch int64, info, want string) error {
	ctx := context.Background()
	if epoch > 0 || info != "" {
		if epoch <= 0 {
			return errors.New("-info needs -epoch")
		}
		if _, err := pinned(image); err != nil {
			return err
		}
	}
	if info != "" {
		inf, err := inspect(ctx, image, want, epoch)
		if err != nil {
			return err
		}
		b, err := json.MarshalIndent(inf, "", " ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(info, append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Printf("image %s: arm64 %s, Alpine %s\n", inf.Image, inf.PlatformDigest, inf.AlpineRelease)
	}

	abs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "sdk-rootfs-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	cfg := &elconfig.Config{}
	cfg.Paths.DiskImage = abs
	cfg.Paths.RootfsDir = filepath.Join(work, "rootfs")
	c := rootfs.NewCreator(executor.NewShellExecutor(), filesystem.NewOSFileSystem(), cfg)
	opts := rootfs.CreateOptions{Engine: rootfs.EngineOCI, Image: image, Size: size, SourceDateEpoch: epoch}
	if err := c.Create(ctx, opts); err != nil {
		return err
	}
	fmt.Println("wrote", abs)
	return nil
}
