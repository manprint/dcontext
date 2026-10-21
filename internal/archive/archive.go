// Package archive owns dcontext's portable environment archive policy.
//
// The package deliberately keeps tar and zstd streaming. Validation is a
// complete first pass; extraction only starts after the complete stream has
// been consumed and free space has been checked.
package archive

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/unix"

	"dcontext/internal/registry"
)

const (
	maxEntries   = 1 << 20
	maxEnvJSON   = 1 << 20
	tarBlockSize = int64(512)
)

var (
	ErrSourceChanged       = errors.New("archive source changed: source identity mismatch")
	ErrArchivePath         = errors.New("archive path escapes root")
	ErrArchiveType         = errors.New("archive type is not allowed")
	ErrMetadataUnsupported = errors.New("archive metadata unsupported")
)

// SourceIdentity is the immutable identity checked after the caller acquired
// its environment lock and immediately before archive output begins.
type SourceIdentity struct {
	Device          uint64
	Inode           uint64
	Size            int64
	ModTimeUnixNano int64
	EnvJSONSHA256   string
}

// CaptureSourceIdentity snapshots directory identity and authoritative
// env.json bytes. It uses Lstat for the directory and never follows metadata
// links while reading the archive source.
func CaptureSourceIdentity(sourceDir string) (SourceIdentity, error) {
	info, err := os.Lstat(sourceDir)
	if err != nil {
		return SourceIdentity{}, err
	}
	if !info.IsDir() {
		return SourceIdentity{}, fmt.Errorf("archive source is not a directory: %s", sourceDir)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return SourceIdentity{}, fmt.Errorf("archive source identity unavailable: %s", sourceDir)
	}
	env, err := os.ReadFile(filepath.Join(sourceDir, "env.json"))
	if err != nil {
		return SourceIdentity{}, err
	}
	hash := sha256.Sum256(env)
	return SourceIdentity{
		Device:          uint64(st.Dev),
		Inode:           uint64(st.Ino),
		Size:            info.Size(),
		ModTimeUnixNano: info.ModTime().UnixNano(),
		EnvJSONSHA256:   hex.EncodeToString(hash[:]),
	}, nil
}

// ByteRequirement is the exact checked accounting used by SpaceChecker.
// PAXBytes, XattrBytes, ACLBytes, and MetadataBytes are deliberately exposed
// so tests and callers can explain a low-space decision without a hidden
// safety margin.
type ByteRequirement struct {
	PayloadBytes  int64
	PAXBytes      int64
	XattrBytes    int64
	ACLBytes      int64
	MetadataBytes int64
	Total         int64
}

// SpaceChecker checks the actual filesystem that will contain stageDir.
type SpaceChecker interface {
	Check(target string, required int64) error
}

type statfsSpaceChecker struct{}

// NewStatfsSpaceChecker returns the production statfs-backed checker.
func NewStatfsSpaceChecker() SpaceChecker { return statfsSpaceChecker{} }

func (statfsSpaceChecker) Check(target string, required int64) error {
	var stat unix.Statfs_t
	statTarget := target
	if _, err := os.Stat(statTarget); errors.Is(err, os.ErrNotExist) {
		statTarget = filepath.Dir(statTarget)
	}
	if err := unix.Statfs(statTarget, &stat); err != nil {
		return fmt.Errorf("stat archive space target %s: %w", target, err)
	}
	if stat.Bsize <= 0 || stat.Bavail > uint64(math.MaxInt64)/uint64(stat.Bsize) {
		return fmt.Errorf("archive space arithmetic overflow: available blocks=%d block-size=%d", stat.Bavail, stat.Bsize)
	}
	available := int64(stat.Bavail * uint64(stat.Bsize))
	if available < required {
		return fmt.Errorf("insufficient archive space: required=%d available=%d target=%s", required, available, target)
	}
	return nil
}

// Inspection is the result of a complete, non-mutating archive pass.
type Inspection struct {
	RootName        string
	Env             registry.Env
	Required        ByteRequirement
	EntryCount      int
	ArchiveIdentity string
}

// Pack writes one validated <rootName>/ tree as PAX tar over a streaming zstd
// encoder. No environment-sized memory buffer is used.
func Pack(sourceDir, rootName string, expected SourceIdentity, out io.Writer) error {
	if err := validateArchiveRootName(rootName); err != nil {
		return err
	}
	// The authoritative env.json is validated against the root name before a
	// single byte is produced; its contents are not otherwise needed here.
	if _, err := readAuthoritativeEnv(sourceDir, rootName); err != nil {
		return err
	}
	if err := verifyExpectedIdentity(sourceDir, expected); err != nil {
		return err
	}
	// This second check is intentionally adjacent to encoder creation. The
	// first archive byte is emitted only after it passes below.
	if err := verifyExpectedIdentity(sourceDir, expected); err != nil {
		return err
	}
	enc, err := zstd.NewWriter(out)
	if err != nil {
		return fmt.Errorf("create zstd encoder: %w", err)
	}
	// Every early return below has to release the encoder's worker goroutines
	// and buffer pool. Closing is idempotent through this helper, so the
	// success path can still close explicitly and report the error.
	encClosed := false
	closeEnc := func() error {
		if encClosed {
			return nil
		}
		encClosed = true
		return enc.Close()
	}
	defer func() { _ = closeEnc() }()
	tw := tar.NewWriter(enc)
	first := true
	write := func(h *tar.Header, file *os.File) error {
		if first {
			if err := verifyExpectedIdentity(sourceDir, expected); err != nil {
				return err
			}
			first = false
		}
		if err := tw.WriteHeader(h); err != nil {
			return fmt.Errorf("write archive header %q: %w", h.Name, err)
		}
		if file != nil {
			if _, err := io.Copy(tw, file); err != nil {
				return fmt.Errorf("write archive payload %q: %w", h.Name, err)
			}
		}
		return nil
	}

	rootInfo, err := os.Lstat(sourceDir)
	if err != nil {
		return err
	}
	rootHeader, err := headerFor(sourceDir, rootName+"/", rootInfo, nil)
	if err != nil {
		return err
	}
	if err := write(rootHeader, nil); err != nil {
		return err
	}
	hardlinks := make(map[fileIdentity]string)
	err = filepath.WalkDir(sourceDir, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if current == sourceDir {
			return nil
		}
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 && !isWhiteout(info) {
			// Special files (device nodes, sockets, FIFOs) inside the dind
			// storage are runtime artifacts — docker's volumes backing block
			// device and the like — not portable environment content. The
			// dind daemon recreates them on the next start, so skip them
			// instead of failing the whole export. Overlay whiteouts (0:0
			// character devices) are the exception: they are layer content
			// recording a deletion, and dropping them resurrects deleted
			// files in every image and container layer after import.
			return nil
		}
		rel, err := filepath.Rel(sourceDir, current)
		if err != nil {
			return err
		}
		name := rootName + "/" + filepath.ToSlash(rel)
		var link *string
		var file *os.File
		if info.Mode().IsRegular() {
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				key := fileIdentity{device: uint64(st.Dev), inode: uint64(st.Ino)}
				if prior, exists := hardlinks[key]; exists {
					link = &prior
				} else {
					hardlinks[key] = name
					file, err = os.Open(current)
					if err != nil {
						return err
					}
				}
			} else {
				file, err = os.Open(current)
				if err != nil {
					return err
				}
			}
		}
		h, err := headerFor(current, name, info, link)
		if err != nil {
			if file != nil {
				_ = file.Close()
			}
			return err
		}
		if h.Typeflag == tar.TypeSymlink {
			if err := validateLink(name, h.Linkname, rootName, false); err != nil {
				return err
			}
		}
		err = write(h, file)
		if file != nil {
			_ = file.Close()
		}
		return err
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("close tar archive: %w", err)
	}
	if err := closeEnc(); err != nil {
		return fmt.Errorf("close zstd archive: %w", err)
	}
	return verifyExpectedIdentity(sourceDir, expected)
}

type fileIdentity struct{ device, inode uint64 }

// isWhiteout reports whether info is an overlayfs whiteout: a character
// device with device number 0:0. Both docker's overlay2 driver and the
// containerd overlayfs snapshotter record a deleted lower-layer path this way.
func isWhiteout(info os.FileInfo) bool {
	if info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Rdev == 0
}

func isWhiteoutHeader(h *tar.Header) bool {
	return h.Typeflag == tar.TypeChar && h.Devmajor == 0 && h.Devminor == 0
}

func headerFor(name, archiveName string, info os.FileInfo, hardlink *string) (*tar.Header, error) {
	xattrs, err := readXattrs(name)
	if err != nil {
		return nil, err
	}
	// Convert the Go FileMode special bits (1<<20/1<<22/1<<23) to the
	// syscall sticky/setgid/setuid bits (0o1000/0o2000/0o4000) expected in
	// tar headers. OR-ing the raw Go bits in would produce modes like
	// 5243389 that PAX cannot encode (e.g. postgres' drwxrwsr-t data dirs).
	mode := int64(info.Mode().Perm())
	if info.Mode()&os.ModeSetuid != 0 {
		mode |= 0o4000
	}
	if info.Mode()&os.ModeSetgid != 0 {
		mode |= 0o2000
	}
	if info.Mode()&os.ModeSticky != 0 {
		mode |= 0o1000
	}
	h := &tar.Header{
		Name:       archiveName,
		Mode:       mode,
		Size:       info.Size(),
		ModTime:    info.ModTime(),
		Format:     tar.FormatPAX,
		PAXRecords: make(map[string]string, len(xattrs)),
	}
	if info.IsDir() && !strings.HasSuffix(h.Name, "/") {
		h.Name += "/"
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		h.Uid = int(st.Uid)
		h.Gid = int(st.Gid)
		h.AccessTime = time.Unix(st.Atim.Sec, st.Atim.Nsec)
		h.ChangeTime = time.Unix(st.Ctim.Sec, st.Ctim.Nsec)
	}
	if info.IsDir() {
		h.Typeflag = tar.TypeDir
		h.Size = 0
	} else if info.Mode()&os.ModeSymlink != 0 {
		h.Typeflag = tar.TypeSymlink
		h.Size = 0
		link, err := os.Readlink(name)
		if err != nil {
			return nil, err
		}
		h.Linkname = link
	} else if isWhiteout(info) {
		// Only 0:0 whiteouts reach here (Pack skips every other device), so
		// Devmajor/Devminor stay zero.
		h.Typeflag = tar.TypeChar
		h.Size = 0
	} else if hardlink != nil {
		h.Typeflag = tar.TypeLink
		h.Linkname = *hardlink
		h.Size = 0
	} else {
		h.Typeflag = tar.TypeReg
	}
	keys := make([]string, 0, len(xattrs))
	for key := range xattrs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		h.PAXRecords["SCHILY.xattr."+key] = string(xattrs[key])
	}
	return h, nil
}

// Inspect fully consumes one zstd/tar stream and performs all validation
// without touching the filesystem.
func Inspect(in io.Reader) (Inspection, error) {
	rawHash := sha256.New()
	dec, err := zstd.NewReader(io.TeeReader(in, rawHash))
	if err != nil {
		return Inspection{}, fmt.Errorf("archive invalid: create zstd decoder: %w", err)
	}
	defer dec.Close()
	tr := tar.NewReader(dec)
	var result Inspection
	seen := make(map[string]entryInfo)
	var envData []byte
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Inspection{}, fmt.Errorf("archive invalid: %w", err)
		}
		if result.EntryCount >= maxEntries {
			return Inspection{}, fmt.Errorf("archive invalid: too many entries")
		}
		if err := validateHeader(h, result.RootName, seen); err != nil {
			return Inspection{}, err
		}
		if result.RootName == "" {
			result.RootName = strings.TrimSuffix(h.Name, "/")
		}
		if _, exists := seen[h.Name]; exists {
			return Inspection{}, fmt.Errorf("archive invalid: duplicate entry %q", h.Name)
		}
		seen[h.Name] = entryInfo{typ: h.Typeflag}
		result.EntryCount++
		if err := accountHeader(&result.Required, h); err != nil {
			return Inspection{}, err
		}
		if h.Name == result.RootName+"/env.json" {
			if h.Typeflag != tar.TypeReg || h.Size > maxEnvJSON {
				return Inspection{}, fmt.Errorf("archive invalid: env.json is not a bounded regular file")
			}
			var buf bytes.Buffer
			if _, err := io.CopyN(&buf, tr, h.Size); err != nil {
				return Inspection{}, fmt.Errorf("archive invalid: read env.json: %w", err)
			}
			envData = append(envData[:0], buf.Bytes()...)
			continue
		}
		if h.Typeflag == tar.TypeReg && h.Size > 0 {
			if _, err := io.CopyN(io.Discard, tr, h.Size); err != nil {
				return Inspection{}, fmt.Errorf("archive invalid: read %q: %w", h.Name, err)
			}
		}
	}
	if _, err := io.Copy(io.Discard, dec); err != nil {
		return Inspection{}, fmt.Errorf("archive invalid: zstd stream: %w", err)
	}
	if result.RootName == "" {
		return Inspection{}, fmt.Errorf("archive invalid: missing environment root")
	}
	if _, ok := seen[result.RootName+"/"]; !ok {
		return Inspection{}, fmt.Errorf("archive invalid: missing environment root")
	}
	if len(envData) == 0 {
		return Inspection{}, fmt.Errorf("archive invalid: missing env.json")
	}
	if err := json.Unmarshal(envData, &result.Env); err != nil {
		return Inspection{}, fmt.Errorf("archive invalid: env.json: %w", err)
	}
	if err := validateEnv(result.Env, result.RootName); err != nil {
		return Inspection{}, err
	}
	result.ArchiveIdentity = hex.EncodeToString(rawHash.Sum(nil))
	result.Required.Total, err = sumRequirement(result.Required)
	if err != nil {
		return Inspection{}, err
	}
	return result, nil
}

type entryInfo struct{ typ byte }

func validateHeader(h *tar.Header, root string, seen map[string]entryInfo) error {
	if h == nil || h.Name == "" || strings.ContainsRune(h.Name, '\x00') || path.IsAbs(h.Name) {
		return ErrArchivePath
	}
	clean := path.Clean(h.Name)
	if clean != h.Name && clean+"/" != h.Name {
		return ErrArchivePath
	}
	parts := strings.Split(strings.TrimSuffix(h.Name, "/"), "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return ErrArchivePath
		}
	}
	if root == "" {
		if h.Typeflag != tar.TypeDir || !strings.HasSuffix(h.Name, "/") || len(parts) != 1 {
			return fmt.Errorf("archive invalid: first entry must be one root directory")
		}
		if err := validateArchiveRootName(parts[0]); err != nil {
			return err
		}
	} else {
		prefix := root + "/"
		if h.Name != prefix && !strings.HasPrefix(h.Name, prefix) {
			return fmt.Errorf("archive invalid: multiple roots")
		}
	}
	if h.Name == root+"/" || (root == "" && h.Typeflag == tar.TypeDir) {
		if h.Typeflag != tar.TypeDir {
			return ErrArchiveType
		}
	} else if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeSymlink && h.Typeflag != tar.TypeLink && !isWhiteoutHeader(h) {
		// Device nodes other than the 0:0 overlay whiteout stay forbidden:
		// an archive must never be able to plant a usable device node.
		return ErrArchiveType
	}
	if h.Typeflag == tar.TypeSymlink {
		if err := validateLink(h.Name, h.Linkname, root, false); err != nil {
			return err
		}
	}
	if h.Typeflag == tar.TypeLink {
		target, err := linkTarget(h.Name, h.Linkname, root)
		if err != nil {
			return err
		}
		prior, ok := seen[target]
		if !ok || prior.typ != tar.TypeReg {
			return fmt.Errorf("archive invalid: hardlink target %q is not an earlier regular file", h.Linkname)
		}
	}
	if h.Typeflag == tar.TypeReg && h.Size < 0 {
		return fmt.Errorf("archive invalid: negative file size")
	}
	if err := validatePAXMetadata(h.PAXRecords); err != nil {
		return err
	}
	if root != "" {
		for ancestor := parentArchivePath(h.Name, root); ancestor != root+"/"; ancestor = parentArchivePath(ancestor, root) {
			if prior, ok := seen[ancestor]; ok && prior.typ == tar.TypeSymlink {
				return fmt.Errorf("archive invalid: path traverses symlink %q", ancestor)
			}
			if ancestor == root+"/" {
				break
			}
		}
	}
	return nil
}

func validatePAXMetadata(records map[string]string) error {
	for key, value := range records {
		if key == "SCHILY.acl.access" || key == "SCHILY.acl.default" {
			return metadataUnsupported("textual ACL record " + key)
		}
		if strings.HasPrefix(key, "SCHILY.xattr.system.posix_acl_") {
			if err := validateACL([]byte(value)); err != nil {
				return metadataUnsupported(fmt.Sprintf("invalid ACL xattr %q: %v", strings.TrimPrefix(key, "SCHILY.xattr."), err))
			}
		}
	}
	return nil
}

func parentArchivePath(name, root string) string {
	trimmed := strings.TrimSuffix(name, "/")
	parent := path.Dir(trimmed)
	if parent == "." || parent == root {
		return root + "/"
	}
	return parent + "/"
}

// validateLink rejects symlink targets that could escape the environment
// root. Relative targets must stay beneath root (linkTarget). Absolute
// targets are rootfs-anchored: the environment tree is consumed as a
// container root (the dind data directory), so /bin/busybox resolves inside
// the rootfs exactly as in an OCI image layer. Extraction creates symlinks
// verbatim and never follows them (os.Root + the ancestor-symlink check), so
// an absolute target cannot escape the stage root — non-canonical spellings
// like /usr/share/zoneinfo//UTC (a real Debian /etc/localtime target) are
// equally rootfs-anchored and safe.
func validateLink(name, target, root string, hard bool) error {
	if target == "" || strings.ContainsRune(target, '\x00') {
		return fmt.Errorf("archive invalid: unsafe link target %q", target)
	}
	if path.IsAbs(target) {
		return nil
	}
	_, err := linkTarget(name, target, root)
	if err != nil {
		return err
	}
	_ = hard
	return nil
}

func linkTarget(name, target, root string) (string, error) {
	var candidate string
	if target == root || strings.HasPrefix(target, root+"/") {
		candidate = target
	} else {
		candidate = path.Join(path.Dir(strings.TrimSuffix(name, "/")), target)
	}
	clean := path.Clean(candidate)
	if clean != candidate || (clean != root && !strings.HasPrefix(clean, root+"/")) {
		return "", fmt.Errorf("archive invalid: link target escapes root")
	}
	return clean, nil
}

func accountHeader(req *ByteRequirement, h *tar.Header) error {
	if err := add(&req.MetadataBytes, tarBlockSize); err != nil {
		return err
	}
	if err := add(&req.MetadataBytes, int64(len(h.Name))); err != nil {
		return err
	}
	if err := add(&req.MetadataBytes, int64(len(h.Linkname))); err != nil {
		return err
	}
	if h.Typeflag == tar.TypeReg {
		if err := add(&req.PayloadBytes, h.Size); err != nil {
			return err
		}
	}
	for key, value := range h.PAXRecords {
		encoded := paxRecordSize(key, value)
		if err := add(&req.PAXBytes, encoded); err != nil {
			return err
		}
		if strings.HasPrefix(key, "SCHILY.xattr.") {
			if strings.HasSuffix(key, "system.posix_acl_access") || strings.HasSuffix(key, "system.posix_acl_default") {
				if err := add(&req.ACLBytes, int64(len(value))); err != nil {
					return err
				}
			} else if err := add(&req.XattrBytes, int64(len(value))); err != nil {
				return err
			}
		}
	}
	return nil
}

func paxRecordSize(key, value string) int64 {
	base := len(key) + len(value) + 3 // space + '=' + newline + one length digit
	length := base
	for {
		next := len(key) + len(value) + 3 + len(fmt.Sprint(length))
		if next == length {
			return int64(next)
		}
		length = next
	}
}

func checkedAdd(dst *int64, value int64) (int64, error) {
	if value < 0 || *dst > math.MaxInt64-value {
		return 0, fmt.Errorf("archive size arithmetic overflow")
	}
	*dst += value
	return *dst, nil
}

func add(dst *int64, value int64) error { _, err := checkedAdd(dst, value); return err }

func sumRequirement(req ByteRequirement) (int64, error) {
	var total int64
	for _, term := range []int64{req.PayloadBytes, req.PAXBytes, req.XattrBytes, req.ACLBytes, req.MetadataBytes} {
		if err := add(&total, term); err != nil {
			return 0, err
		}
	}
	return total, nil
}

// Extract validates a stream, checks space, then extracts to stageDir. A
// seekable reader is rewound between passes; a generic reader is spooled to a
// temporary sibling file, never to an archive-sized memory buffer.
func Extract(in io.Reader, stageDir string, checker SpaceChecker) error {
	if checker == nil {
		checker = NewStatfsSpaceChecker()
	}
	var seeker io.ReadSeeker
	if rs, ok := in.(io.ReadSeeker); ok {
		seeker = rs
	} else {
		parent := filepath.Dir(stageDir)
		spool, err := os.CreateTemp(parent, ".archive-spool-*")
		if err != nil {
			return err
		}
		spoolName := spool.Name()
		defer os.Remove(spoolName)
		if _, err := io.Copy(spool, in); err != nil {
			_ = spool.Close()
			return err
		}
		if err := spool.Sync(); err != nil {
			_ = spool.Close()
			return err
		}
		if _, err := spool.Seek(0, io.SeekStart); err != nil {
			_ = spool.Close()
			return err
		}
		seeker = spool
		defer spool.Close()
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		return err
	}
	inspection, err := Inspect(seeker)
	if err != nil {
		return err
	}
	target := stageDir
	stageExists := false
	if _, err := os.Stat(stageDir); err == nil {
		stageExists = true
		if !mustBeEmptyDir(stageDir) {
			return fmt.Errorf("archive stage is not empty: %s", stageDir)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := checker.Check(target, inspection.Required.Total); err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return err
	}
	if !stageExists {
		if err := os.MkdirAll(stageDir, 0o700); err != nil {
			return err
		}
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := extractPass(seeker, stageDir, inspection); err != nil {
		return err
	}
	return nil
}

func mustBeEmptyDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 0
}

func extractPass(in io.Reader, stageDir string, inspection Inspection) error {
	dec, err := zstd.NewReader(in)
	if err != nil {
		return fmt.Errorf("archive invalid: create zstd decoder: %w", err)
	}
	defer dec.Close()
	tr := tar.NewReader(dec)
	root, err := os.OpenRoot(stageDir)
	if err != nil {
		return err
	}
	defer root.Close()
	directories := make([]*tar.Header, 0)
	seen := make(map[string]entryInfo)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("archive invalid during extraction: %w", err)
		}
		if err := validateHeader(h, inspection.RootName, seen); err != nil {
			return err
		}
		seen[h.Name] = entryInfo{typ: h.Typeflag}
		if h.Name == inspection.RootName+"/" {
			directories = append(directories, cloneHeader(h))
			continue
		}
		rel := strings.TrimPrefix(h.Name, inspection.RootName+"/")
		if rel == h.Name || rel == "" {
			return ErrArchivePath
		}
		if parent := path.Dir(rel); parent != "." {
			parentArchive := inspection.RootName + "/" + parent + "/"
			if prior, ok := seen[parentArchive]; !ok || prior.typ != tar.TypeDir {
				return fmt.Errorf("archive invalid: parent directory %q is missing", parent)
			}
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := root.Mkdir(rel, os.FileMode(h.Mode)&0o777); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			directories = append(directories, cloneHeader(h))
		case tar.TypeReg:
			f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, os.FileMode(h.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.CopyN(f, tr, h.Size); err != nil {
				_ = f.Close()
				return fmt.Errorf("extract %q: %w", h.Name, err)
			}
			if err := f.Close(); err != nil {
				return err
			}
			if err := applyMetadata(filepath.Join(stageDir, rel), h); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := root.Symlink(h.Linkname, rel); err != nil {
				return err
			}
			if err := applyMetadata(filepath.Join(stageDir, rel), h); err != nil {
				return err
			}
		case tar.TypeChar:
			// validateHeader admits only 0:0 whiteouts.
			if err := mknodWhiteout(root, rel); err != nil {
				return fmt.Errorf("extract %q: %w", h.Name, err)
			}
			if err := applyMetadata(filepath.Join(stageDir, rel), h); err != nil {
				return err
			}
		case tar.TypeLink:
			target, err := linkTarget(h.Name, h.Linkname, inspection.RootName)
			if err != nil {
				return err
			}
			targetRel := strings.TrimPrefix(target, inspection.RootName+"/")
			if err := root.Link(targetRel, rel); err != nil {
				return err
			}
			if err := applyMetadata(filepath.Join(stageDir, rel), h); err != nil {
				return err
			}
		default:
			return ErrArchiveType
		}
	}
	if _, err := io.Copy(io.Discard, dec); err != nil {
		return fmt.Errorf("archive invalid during extraction: zstd stream: %w", err)
	}
	for i := len(directories) - 1; i >= 0; i-- {
		h := directories[i]
		rel := ""
		if h.Name != inspection.RootName+"/" {
			rel = strings.TrimPrefix(strings.TrimSuffix(h.Name, "/"), inspection.RootName+"/")
		}
		metadataPath := stageDir
		if rel != "" {
			metadataPath = filepath.Join(stageDir, rel)
		}
		if err := applyMetadata(metadataPath, h); err != nil {
			return err
		}
	}
	return nil
}

func cloneHeader(h *tar.Header) *tar.Header {
	copyHeader := *h
	copyHeader.PAXRecords = make(map[string]string, len(h.PAXRecords))
	for key, value := range h.PAXRecords {
		copyHeader.PAXRecords[key] = value
	}
	return &copyHeader
}

func applyMetadata(name string, h *tar.Header) error {
	if err := unix.Lchown(name, h.Uid, h.Gid); err != nil {
		return metadataUnsupported(fmt.Sprintf("chown %q: %v", name, err))
	}
	if err := applyXattrs(name, h.PAXRecords); err != nil {
		return err
	}
	if h.Typeflag != tar.TypeSymlink {
		// Convert syscall-style tar mode bits (0o4000/0o2000/0o1000) to Go
		// FileMode bits (1<<23/1<<22/1<<20) — os.Chmod only understands the
		// latter and would otherwise drop setuid/setgid/sticky.
		mode := os.FileMode(h.Mode) & os.ModePerm
		if h.Mode&0o4000 != 0 {
			mode |= os.ModeSetuid
		}
		if h.Mode&0o2000 != 0 {
			mode |= os.ModeSetgid
		}
		if h.Mode&0o1000 != 0 {
			mode |= os.ModeSticky
		}
		if err := os.Chmod(name, mode); err != nil {
			return metadataUnsupported(fmt.Sprintf("mode %q: %v", name, err))
		}
	}
	access := h.AccessTime
	if access.IsZero() {
		access = h.ModTime
	}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, name, []unix.Timespec{unix.NsecToTimespec(access.UnixNano()), unix.NsecToTimespec(h.ModTime.UnixNano())}, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return metadataUnsupported(fmt.Sprintf("timestamps %q: %v", name, err))
	}
	return nil
}

func validateArchiveRootName(name string) error {
	if name == "." || name == ".." || name == "" {
		return fmt.Errorf("archive invalid: unsafe root name %q", name)
	}
	if len(name) > 63 || !archiveNamePattern.MatchString(name) || strings.HasPrefix(name, "dcontext-") {
		return fmt.Errorf("archive invalid: unsafe root name %q", name)
	}
	return nil
}

var archiveNamePattern = regexp.MustCompile(`^[a-z0-9._-]+$`)

func validateEnv(env registry.Env, root string) error {
	if env.SchemaVersion != registry.EnvSchemaVersion {
		return fmt.Errorf("archive invalid: unsupported env schema %q", env.SchemaVersion)
	}
	if env.Name != root {
		return fmt.Errorf("archive invalid: env.json name %q does not match root %q", env.Name, root)
	}
	if err := validateArchiveRootName(env.Name); err != nil {
		return err
	}
	return nil
}

func readAuthoritativeEnv(sourceDir, root string) (registry.Env, error) {
	info, err := os.Lstat(filepath.Join(sourceDir, "env.json"))
	if err != nil {
		return registry.Env{}, err
	}
	if !info.Mode().IsRegular() {
		return registry.Env{}, fmt.Errorf("archive invalid: env.json must be a regular file")
	}
	data, err := os.ReadFile(filepath.Join(sourceDir, "env.json"))
	if err != nil {
		return registry.Env{}, err
	}
	var env registry.Env
	if err := json.Unmarshal(data, &env); err != nil {
		return registry.Env{}, fmt.Errorf("archive invalid: env.json: %w", err)
	}
	if err := validateEnv(env, root); err != nil {
		return registry.Env{}, err
	}
	return env, nil
}

func verifyExpectedIdentity(sourceDir string, expected SourceIdentity) error {
	if expected == (SourceIdentity{}) {
		return nil
	}
	actual, err := CaptureSourceIdentity(sourceDir)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSourceChanged, err)
	}
	if actual != expected {
		return ErrSourceChanged
	}
	return nil
}

func metadataUnsupported(detail string) error {
	return fmt.Errorf("%w: %s", ErrMetadataUnsupported, detail)
}
