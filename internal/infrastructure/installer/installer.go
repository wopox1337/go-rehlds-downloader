package installer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/ulikunitz/xz"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Execute runs every operation of the install plan in order against the target
// tree described by ictx. Operations whose OS filter does not match the build
// target OS are skipped. Extract operations read from ictx.ArchivePath.
func Execute(ctx context.Context, plan entity.InstallPlan, ictx entity.InstallContext) (resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_apply_plan", true)
	defer func() { endSpan(resultErr) }()
	if err := plan.Validate(); err != nil {
		port.Observe(ctx, "install_plan_error", 0, 1, 1)
		return err
	}
	if err := ctx.Err(); err != nil || len(plan) == 0 {
		return err
	}
	root, err := openInstallRoot(ictx.Build.TargetDir)
	if err != nil {
		return fmt.Errorf("open install root: %w", err)
	}
	defer root.Close()
	for _, op := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		if op.OS != "" && string(ictx.Build.TargetOS) != string(op.OS) {
			slog.Debug("skipping install op due to OS mismatch", "op", op.Kind, "op_os", op.OS, "target", ictx.Build.TargetOS)
			continue
		}
		started := time.Now()
		opCtx, endOp := port.BeginSpan(ctx, "op_"+string(op.Kind), false)
		opErr := executeOp(opCtx, root, op, ictx)
		endOp(opErr)
		if err := opErr; err != nil {
			if ctx.Err() == nil {
				phase := "install_fs_error"
				switch op.Kind {
				case entity.OpExtract:
					phase = "extract_error"
				case entity.OpPatch:
					phase = "patch_error"
				}
				port.Observe(ctx, phase, time.Since(started), 1, 1)
			}
			return fmt.Errorf("%s op: %w", op.Kind, err)
		}
	}
	return nil
}

// targetName converts a catalog or archive-relative path to the host syntax.
// Reject ambiguous cross-platform separators and parent components before any
// normalization so joins cannot silently change the intended destination.
func targetName(name string, allowRoot bool) (string, error) {
	if name == "" || strings.ContainsAny(name, `\:`) {
		return "", fmt.Errorf("invalid install path %q", name)
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("invalid install path %q", name)
		}
	}
	local := filepath.FromSlash(name)
	if !filepath.IsLocal(local) || !allowRoot && filepath.Clean(local) == "." {
		return "", fmt.Errorf("invalid install path %q", name)
	}
	return filepath.Clean(local), nil
}

func openInstallRoot(target string) (*os.Root, error) {
	if target == "" {
		return nil, fmt.Errorf("install root is empty")
	}
	target, err := filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	parent, name := filepath.Dir(target), filepath.Base(target)
	if parent == target {
		return nil, fmt.Errorf("cannot install into a filesystem root")
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fi, err := root.Lstat(name)
	if os.IsNotExist(err) {
		if err := root.Mkdir(name, 0o755); err != nil && !os.IsExist(err) {
			return nil, err
		}
		fi, err = root.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("install root must be a directory, not a link or file")
	}
	return root.OpenRoot(name)
}

func executeOp(ctx context.Context, root *os.Root, op entity.InstallOp, ictx entity.InstallContext) error {
	renderPath := func(raw string, allowRoot bool) (string, error) {
		rendered, err := renderTemplate(raw, ictx.Build)
		if err != nil {
			return "", err
		}
		return targetName(rendered, allowRoot)
	}
	switch op.Kind {
	case entity.OpExtract:
		if ictx.ArchivePath == "" {
			return fmt.Errorf("extract requires the archive of the source being installed")
		}
		from, err := renderTemplate(op.From, ictx.Build)
		if err != nil {
			return err
		}
		toDir := strings.HasSuffix(op.To, "/")
		to, err := renderPath(op.To, toDir)
		if err != nil {
			return err
		}
		return extractArchive(ctx, root, ictx.ArchivePath, from, to, toDir)
	case entity.OpMakeExecutable:
		name, err := renderPath(op.Path, false)
		if err != nil {
			return err
		}
		return makeExecutable(root, name)
	case entity.OpCreateDir, entity.OpDelete:
		name, err := renderPath(op.Path, op.Kind == entity.OpCreateDir)
		if err != nil {
			return err
		}
		if op.Kind == entity.OpCreateDir {
			return root.MkdirAll(name, 0o755)
		}
		return root.RemoveAll(name)
	case entity.OpCopy, entity.OpMove:
		src, err := renderPath(op.From, false)
		if err != nil {
			return err
		}
		intoDir := strings.HasSuffix(op.To, "/")
		dst, err := renderPath(op.To, intoDir)
		if err != nil {
			return err
		}
		if intoDir {
			dst = filepath.Join(dst, filepath.Base(src))
		}
		return copyOrMove(ctx, root, src, dst, op.Kind == entity.OpMove)
	case entity.OpPatch:
		name, err := renderPath(op.File, false)
		if err != nil {
			return err
		}
		return patchFile(ctx, root, name, op)
	default:
		return fmt.Errorf("unsupported install op %q", op.Kind)
	}
}

func makeExecutable(root *os.Root, name string) error {
	fi, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("make_executable target %q is not a regular file", name)
	}
	return root.Chmod(name, fi.Mode().Perm()|0o111)
}

func renderTemplate(expr string, bc entity.BuildContext) (string, error) {
	tmpl, err := template.New("path").Parse(expr)
	if err != nil {
		return "", fmt.Errorf("parse template %q: %w", expr, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, bc); err != nil {
		return "", fmt.Errorf("execute template %q: %w", expr, err)
	}
	return buf.String(), nil
}

func extractArchive(ctx context.Context, root *os.Root, archive, pattern, to string, toDir bool) error {
	matched := 0
	writeEntry := func(name string, mode fs.FileMode, open func() (io.ReadCloser, error)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if mode.IsDir() {
			return nil
		}
		if _, err := targetName(name, false); err != nil {
			return fmt.Errorf("archive entry: %w", err)
		}
		if !matchesArchiveEntry(name, pattern) {
			return nil
		}
		if !mode.IsRegular() {
			return fmt.Errorf("archive entry %q is not a regular file", name)
		}
		matched++
		if !toDir && matched > 1 {
			return fmt.Errorf("archive pattern %q selected multiple files for one destination", pattern)
		}
		dest := to
		if toDir {
			relative, err := targetName(extractRelativeName(name, pattern), false)
			if err != nil {
				return err
			}
			dest = filepath.Join(to, relative)
		}
		reader, err := open()
		if err != nil {
			return err
		}
		defer reader.Close()
		return replaceFile(ctx, root, dest, mode.Perm()&0o755, reader)
	}

	lower := strings.ToLower(archive)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		reader, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer reader.Close()
		for _, file := range reader.File {
			if err := writeEntry(file.Name, file.Mode(), file.Open); err != nil {
				return err
			}
		}
	case strings.HasSuffix(lower, ".tar"), strings.HasSuffix(lower, ".tar.gz"),
		strings.HasSuffix(lower, ".tgz"), strings.HasSuffix(lower, ".tar.xz"):
		file, err := os.Open(archive)
		if err != nil {
			return err
		}
		defer file.Close()
		var stream io.Reader = contextReader{ctx, file}
		var bounded *io.LimitedReader
		switch {
		case strings.HasSuffix(lower, ".tar.xz"):
			// xz -9 uses a 64 MiB dictionary. Limit decode memory and
			// the unpacked stream, allowing room for complete server trees.
			decoded, err := (xz.ReaderConfig{DictCap: 64 << 20, SingleStream: true}).NewReader(stream)
			if err != nil {
				return err
			}
			bounded = &io.LimitedReader{R: decoded, N: 4<<30 + 1}
			stream = bounded
		case !strings.HasSuffix(lower, ".tar"):
			gz, err := gzip.NewReader(file)
			if err != nil {
				return err
			}
			defer gz.Close()
			stream = gz
		}
		reader := tar.NewReader(contextReader{ctx, stream})
		for {
			h, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if err := writeEntry(h.Name, h.FileInfo().Mode(), func() (io.ReadCloser, error) {
				return io.NopCloser(reader), nil
			}); err != nil {
				return err
			}
		}
		// Read the compressed stream to EOF so its integrity trailer is checked.
		if _, err := io.Copy(io.Discard, contextReader{ctx, stream}); err != nil {
			return err
		}
		if bounded != nil && bounded.N == 0 {
			return fmt.Errorf("unpacked xz archive exceeds 4 GiB")
		}
	default:
		return fmt.Errorf("unsupported archive format: %s", archive)
	}
	return ctx.Err()
}

// Match exact paths or globs using slash semantics on every host. A terminal
// wildcard after a directory prefix also matches deeper descendants.
func matchesArchiveEntry(name, pattern string) bool {
	if pattern == "**" {
		return true
	}
	matched, err := path.Match(pattern, name)
	return err == nil && (matched || strings.HasSuffix(pattern, "/*") &&
		strings.HasPrefix(name, strings.TrimSuffix(pattern, "*")))
}

func extractRelativeName(name, pattern string) string {
	if prefix, _, ok := strings.Cut(pattern, "*"); ok && strings.HasPrefix(name, prefix) {
		if relative := strings.TrimPrefix(name, prefix); relative != "" {
			return relative
		}
	}
	return path.Base(name)
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

// replaceFile never truncates the previous destination. Rename the fully
// written temporary file inside the same rooted directory instead.
func replaceFile(ctx context.Context, root *os.Root, name string, mode fs.FileMode, contents io.Reader) error {
	parent := filepath.Dir(name)
	if err := root.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	temporary := filepath.Join(parent, ".install-"+rand.Text())
	if mode == 0 {
		mode = 0o644
	}
	out, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	_, writeErr := io.Copy(out, contextReader{ctx, contents})
	closeErr := out.Close()
	if err := errors.Join(writeErr, closeErr, ctx.Err()); err != nil {
		return err
	}
	return root.Rename(temporary, name)
}

func patchFile(ctx context.Context, root *os.Root, name string, op entity.InstallOp) error {
	mode := fs.FileMode(0o644)
	var contents []byte
	info, err := root.Lstat(name)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("patch target %q is not a regular file", name)
		}
		mode = info.Mode().Perm()
		contents, err = root.ReadFile(name)
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(string(contents), "\n")
	switch op.Action {
	case entity.PatchAppendUnique:
		existing := make(map[string]bool, len(lines))
		for _, line := range lines {
			existing[strings.TrimSuffix(line, "\r")] = true
		}
		var addition strings.Builder
		for _, line := range strings.Split(op.Value, "\n") {
			if line == "" || existing[line] {
				continue
			}
			existing[line] = true
			addition.WriteString(line + "\n")
		}
		if addition.Len() == 0 {
			return nil
		}
		separator := ""
		if len(contents) > 0 && !bytes.HasSuffix(contents, []byte("\n")) {
			separator = "\n"
		}
		return replaceFile(ctx, root, name, mode, io.MultiReader(bytes.NewReader(contents), strings.NewReader(separator+addition.String())))
	case entity.PatchReplaceOrAdd:
		found := false
		for i, line := range lines {
			line = strings.TrimSuffix(line, "\r")
			if strings.HasPrefix(line, op.Key) && (len(line) == len(op.Key) || line[len(op.Key)] == ' ' || line[len(op.Key)] == '\t') {
				lines[i] = op.Key + " " + op.Value
				found = true
			}
		}
		result := strings.Join(lines, "\n")
		if !found {
			if result != "" && !strings.HasSuffix(result, "\n") {
				result += "\n"
			}
			result += op.Key + " " + op.Value + "\n"
		}
		return replaceFile(ctx, root, name, mode, strings.NewReader(result))
	default:
		return fmt.Errorf("unknown patch action %q", op.Action)
	}
}

func copyOrMove(ctx context.Context, root *os.Root, src, dst string, move bool) error {
	rel, err := filepath.Rel(src, dst)
	if err != nil || rel == "." || filepath.IsLocal(rel) {
		return fmt.Errorf("cannot copy or move %q into itself", src)
	}
	copyEntry := func(name, dest string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if info.IsDir() {
			return root.MkdirAll(dest, 0o755)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("copy source %q is not a regular file", name)
		}
		file, err := root.Open(name)
		if err != nil {
			return err
		}
		defer file.Close()
		return replaceFile(ctx, root, dest, info.Mode().Perm(), file)
	}
	srcSlash := filepath.ToSlash(src)
	err = fs.WalkDir(root.FS(), srcSlash, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(src, filepath.FromSlash(name))
		if err != nil {
			return err
		}
		return copyEntry(filepath.FromSlash(name), filepath.Join(dst, relative), info)
	})
	if err != nil || !move {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return root.RemoveAll(src)
}
