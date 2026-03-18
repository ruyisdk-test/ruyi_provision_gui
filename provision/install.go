package provision

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// UnpackOrSymlink extracts (or symlinks) a distfile to installRoot.
func UnpackOrSymlink(distfilePath, installRoot string) error {
	if err := os.MkdirAll(installRoot, 0755); err != nil {
		return err
	}
	base := filepath.Base(distfilePath)
	if strings.HasSuffix(base, ".tar.gz") || strings.HasSuffix(base, ".tgz") {
		return untarGz(distfilePath, installRoot)
	}
	if strings.HasSuffix(base, ".tar") {
		return untar(distfilePath, installRoot)
	}
	dest := filepath.Join(installRoot, base)
	// Try symlink first, fall back to copy if it fails (e.g., on Windows without admin)
	err := os.Symlink(distfilePath, dest)
	if err != nil {
		// Symlink failed, try copying instead
		return copyFile(distfilePath, dest)
	}
	return nil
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

func untarGz(gzPath, dest string) error {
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
	return untarStream(gr, dest)
}

func untar(tarPath, dest string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return untarStream(f, dest)
}

func untarStream(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		p := filepath.Join(dest, filepath.Clean(h.Name))
		if h.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(p, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		f, err := os.Create(p)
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
		if err := UnpackOrSymlink(path, installRoot); err != nil {
			return err
		}
	}
	return nil
}
