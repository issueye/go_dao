package core

import (
	"archive/tar"
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"time"

	golinux "github.com/goccy/go-linux"
)

// CurlVersion is the version of the static curl Vessel installs in Linux
// instances that do not already ship curl.
const CurlVersion = "8.24.0"

// guestCurlPath is on the default PATH of both vessel-base and OCI images.
const guestCurlPath = "/usr/bin/curl"

// bundledCurl is stunnel/static-curl's curl-linux-aarch64-musl-8.24.0:
// a static musl/OpenSSL build with its CA bundle embedded. It is copied into
// each instance's writable guest filesystem at startup; the user's image is
// never modified. SHA-256:
// da4d3e5d72771f45c864a72fb90c4bbd283339acd5a113a08066de74821c7da4
//
//go:embed assets/curl-linux-arm64
var bundledCurl []byte

// provideCurl makes curl available in the guest unless its image already
// contains it. The injection happens before the image's ENTRYPOINT/CMD is
// started, so both startup programs and interactive shells can use curl.
func provideCurl(ctx context.Context, vm *golinux.Machine) error {
	if vm == nil {
		return fmt.Errorf("安装 curl 失败：实例未启动")
	}
	const probe = `command -v curl >/dev/null 2>&1 || [ -x /usr/bin/curl ]`
	if res, err := vm.Exec(ctx, "/bin/sh", "-c", probe); err == nil && res.ExitCode == 0 {
		return nil
	}
	if len(bundledCurl) == 0 {
		return fmt.Errorf("安装 curl 失败：内置程序为空")
	}
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	err := tw.WriteHeader(&tar.Header{
		Name:     "curl",
		Mode:     0o755,
		Uid:      0,
		Gid:      0,
		Size:     int64(len(bundledCurl)),
		ModTime:  time.Unix(0, 0),
		Typeflag: tar.TypeReg,
	})
	if err == nil {
		_, err = tw.Write(bundledCurl)
	}
	if closeErr := tw.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("准备内置 curl 失败: %w", err)
	}
	// CopyTo writes below /usr/bin in the guest's root: the initramfs for a
	// plain instance, or the writable overlay above an OCI image's layers.
	if err := vm.CopyTo(ctx, "/usr/bin", bytes.NewReader(archive.Bytes())); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", guestCurlPath, err)
	}
	return nil
}
