package provision

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// UnpackOrSymlink extracts, decompresses, or symlinks a distfile to installRoot.
func UnpackOrSymlink(decl DistfileDecl, distfilePath, installRoot string) error {
	if err := os.MkdirAll(installRoot, 0755); err != nil {
		return err
	}
	base := filepath.Base(distfilePath)
	if decl.Unpack == "raw" {
		return symlinkOrCopy(distfilePath, filepath.Join(installRoot, base))
	}
	stripComponents := 1
	if decl.StripComponents != nil {
		stripComponents = *decl.StripComponents
	}
	name := strings.ToLower(base)
	switch {
	case strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz"):
		return untarGz(distfilePath, installRoot, stripComponents, decl.PrefixesToUnpack)
	case strings.HasSuffix(name, ".tar.xz"):
		return untarXz(distfilePath, installRoot, stripComponents, decl.PrefixesToUnpack)
	case strings.HasSuffix(name, ".tar.zst"):
		return untarZst(distfilePath, installRoot, stripComponents, decl.PrefixesToUnpack)
	case strings.HasSuffix(name, ".tar"):
		return untar(distfilePath, installRoot, stripComponents, decl.PrefixesToUnpack)
	case strings.HasSuffix(name, ".zip"):
		return unzip(distfilePath, installRoot)
	case strings.HasSuffix(name, ".gz"):
		return ungzipFile(distfilePath, filepath.Join(installRoot, strings.TrimSuffix(base, ".gz")))
	case strings.HasSuffix(name, ".xz"):
		return unxzFile(distfilePath, filepath.Join(installRoot, strings.TrimSuffix(base, ".xz")))
	case strings.HasSuffix(name, ".zst"):
		return unzstdFile(distfilePath, filepath.Join(installRoot, strings.TrimSuffix(base, ".zst")))
	default:
		return symlinkOrCopy(distfilePath, filepath.Join(installRoot, base))
	}
}

func symlinkOrCopy(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	err := os.Symlink(src, dst)
	if err != nil {
		return copyFile(src, dst)
	}
	return nil
}

func unpackRawPath(name string, stripComponents int) (string, bool, error) {
	clean := filepath.ToSlash(filepath.Clean(name))
	if clean == "." || clean == "/" {
		return "", false, nil
	}
	if strings.HasPrefix(clean, "/") {
		return "", false, fmt.Errorf("archive path %q is absolute", name)
	}
	parts := strings.Split(clean, "/")
	filtered := parts[:0]
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", false, fmt.Errorf("archive path %q escapes destination", name)
		}
		filtered = append(filtered, p)
	}
	if len(filtered) <= stripComponents {
		return "", false, nil
	}
	return filepath.Join(filtered[stripComponents:]...), true, nil
}

func safeDest(root, rel string) (string, error) {
	dest := filepath.Join(root, rel)
	relToRoot, err := filepath.Rel(root, dest)
	if err != nil {
		return "", err
	}
	if relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
		return "", fmt.Errorf("archive path %q escapes destination", rel)
	}
	return dest, nil
}

func prefixAllowed(name string, prefixes []string) bool {
	if len(prefixes) == 0 {
		return true
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(filepath.ToSlash(name), filepath.ToSlash(prefix)) {
			return true
		}
	}
	return false
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func untarGz(gzPath, dest string, stripComponents int, prefixes []string) error {
	f, err := os.Open(gzPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gr.Close()
	return untarStream(gr, dest, stripComponents, prefixes)
}

func untarXz(xzPath, dest string, stripComponents int, prefixes []string) error {
	f, err := os.Open(xzPath)
	if err != nil {
		return err
	}
	defer f.Close()
	xr, err := xz.NewReader(f)
	if err != nil {
		return err
	}
	return untarStream(xr, dest, stripComponents, prefixes)
}

func untarZst(zstPath, dest string, stripComponents int, prefixes []string) error {
	f, err := os.Open(zstPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		return err
	}
	defer zr.Close()
	return untarStream(zr, dest, stripComponents, prefixes)
}

func untar(tarPath, dest string, stripComponents int, prefixes []string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return untarStream(f, dest, stripComponents, prefixes)
}

func untarStream(r io.Reader, dest string, stripComponents int, prefixes []string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !prefixAllowed(h.Name, prefixes) {
			continue
		}
		rel, ok, err := unpackRawPath(h.Name, stripComponents)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		p, err := safeDest(dest, rel)
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(p, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0777)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, tr); err != nil {
			f.Close()
			return err
		}
		f.Close()
	}
	return nil
}

func unzip(zipPath, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, file := range zr.File {
		rel, ok, err := unpackRawPath(file.Name, 0)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		p, err := safeDest(dest, rel)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		r, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.Mode())
		if err != nil {
			r.Close()
			return err
		}
		_, copyErr := io.Copy(out, r)
		closeErr := out.Close()
		r.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func ungzipFile(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gr.Close()
	return copyReaderToFile(gr, dst)
}

func unxzFile(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	xr, err := xz.NewReader(f)
	if err != nil {
		return err
	}
	return copyReaderToFile(xr, dst)
}

func unzstdFile(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		return err
	}
	defer zr.Close()
	return copyReaderToFile(zr, dst)
}

func copyReaderToFile(r io.Reader, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, r)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// MakePkgPartMap returns partition kind -> absolute image path.
func MakePkgPartMap(installRoot string, partitionMap map[string]string) map[string]string {
	out := make(map[string]string)
	for part, relPath := range partitionMap {
		out[part] = filepath.Join(installRoot, relPath)
	}
	return out
}

// GlobalBlobInstallRoot returns the install root for a blob package name.
func GlobalBlobInstallRoot(baseDir, pkgName string) string {
	return filepath.Join(baseDir, "blob", pkgName)
}

// InstallBlobPackage downloads distfiles, unpacks to install root.
func InstallBlobPackage(cfg *RepoConfig, bm *BoundManifest, cacheDir, installRoot string) error {
	if bm.Blob == nil {
		return fmt.Errorf("not a blob package")
	}
	if err := os.RemoveAll(installRoot); err != nil {
		return err
	}
	if err := os.MkdirAll(installRoot, 0755); err != nil {
		return err
	}
	for _, dfName := range bm.Blob.Distfiles {
		var decl *DistfileDecl
		for i := range bm.Distfiles {
			if bm.Distfiles[i].Name == dfName {
				decl = &bm.Distfiles[i]
				break
			}
		}
		if decl == nil {
			return fmt.Errorf("distfile %s not found in manifest", dfName)
		}
		path, err := EnsureDistfile(cfg, *decl, cacheDir)
		if err != nil {
			return err
		}
		if err := UnpackOrSymlink(*decl, path, installRoot); err != nil {
			return err
		}
	}
	return nil
}
