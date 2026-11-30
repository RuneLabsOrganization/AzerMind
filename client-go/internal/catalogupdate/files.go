// Package catalogupdate installs all four load-on-demand catalog packs as one
// offline operation. It never executes Lua or modifies the main addon.
package catalogupdate

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var packs = []string{"AzerMind_Data", "AzerMind_Data_ItemDetails", "AzerMind_Data_QuestDetails", "AzerMind_Data_World"}

const (
	maxBytes = 256 << 20
	maxFile  = 64 << 20
	maxFiles = 2048
)

func isPack(s string) bool {
	for _, p := range packs {
		if p == s {
			return true
		}
	}
	return false
}

func digestValid(s string) bool {
	data, err := hex.DecodeString(s)
	return err == nil && len(data) == sha256.Size && strings.ToLower(s) == s
}

func copyFile(src io.Reader, dest string, size int64) error {
	if size < 0 || size > maxFile {
		return fmt.Errorf("invalid catalog file size")
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(src, size+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n != size {
		return fmt.Errorf("catalog file length mismatch")
	}
	return nil
}

func extract(archive, expected, dest string) error {
	expected = strings.ToLower(expected)
	if !digestValid(expected) {
		return fmt.Errorf("expected the trusted addon archive SHA-256")
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > maxBytes {
		return fmt.Errorf("unsupported addon archive")
	}
	// A downloader can still hold the source open. Only unpack the exact bytes
	// hashed into this private staging file, even if the source path changes.
	staged, err := os.CreateTemp(dest, ".archive-")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	defer staged.Close()
	h := sha256.New()
	length, err := io.Copy(io.MultiWriter(h, staged), io.LimitReader(f, maxBytes+1))
	if err != nil {
		return err
	}
	if length > maxBytes || hex.EncodeToString(h.Sum(nil)) != expected {
		return fmt.Errorf("addon archive digest mismatch")
	}
	z, err := zip.NewReader(staged, length)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var bytes uint64
	for _, entry := range z.File {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
		if !isPack(parts[0]) {
			continue
		}
		local := strings.Join(parts, "/")
		if !fs.ValidPath(local) || !filepath.IsLocal(filepath.FromSlash(local)) || strings.ContainsAny(local, ":\x00") {
			return fmt.Errorf("invalid catalog member")
		}
		for _, part := range parts {
			if strings.TrimRight(part, ". ") != part {
				return fmt.Errorf("invalid catalog path component")
			}
		}
		if seen[strings.ToLower(local)] || len(seen) >= maxFiles {
			return fmt.Errorf("duplicate or excessive catalog members")
		}
		seen[strings.ToLower(local)] = true
		path := filepath.Join(dest, filepath.FromSlash(local))
		if entry.FileInfo().IsDir() {
			if err = os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}
		if len(parts) < 2 || !entry.Mode().IsRegular() || entry.UncompressedSize64 > maxFile {
			return fmt.Errorf("invalid catalog file")
		}
		bytes += entry.UncompressedSize64
		if bytes > maxBytes {
			return fmt.Errorf("catalog size limit exceeded")
		}
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		in, err := entry.Open()
		if err != nil {
			return err
		}
		err = copyFile(in, path, int64(entry.UncompressedSize64))
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// Tree IDs cover directory names, relative file names and contents, including
// the absence of a pack on a first install. Only the four owned roots are read.
func tree(root, destination string) (string, error) {
	hash := sha256.New()
	var count int
	var total int64
	for _, pack := range packs {
		base := filepath.Join(root, pack)
		info, err := os.Lstat(base)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("catalog pack is not a directory")
		}
		err = filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			label := filepath.ToSlash(rel)
			target := filepath.Join(destination, rel)
			count++
			if count > maxFiles {
				return fmt.Errorf("too many catalog files")
			}
			if entry.IsDir() {
				fmt.Fprintf(hash, "D %d %s\n", len(label), label)
				if destination != "" {
					return os.MkdirAll(target, 0755)
				}
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
			if !info.Mode().IsRegular() || info.Size() > maxFile || total > maxBytes {
				return fmt.Errorf("unsupported catalog member")
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			fileHash := sha256.New()
			if destination != "" {
				err = copyFile(io.TeeReader(f, fileHash), target, info.Size())
			} else {
				var n int64
				n, err = io.Copy(fileHash, io.LimitReader(f, info.Size()+1))
				if err == nil && n != info.Size() {
					return fmt.Errorf("catalog changed during verification")
				}
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(hash, "F %d %s %x\n", len(label), label, fileHash.Sum(nil))
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
