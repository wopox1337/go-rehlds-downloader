package installer

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// Execute runs every operation of the install plan in order against the target
// tree described by ictx. Operations whose OS filter does not match the build
// target OS are skipped. Extract operations read from ictx.ArchivePath.
func Execute(ctx context.Context, plan entity.InstallPlan, ictx entity.InstallContext) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	for _, op := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		if op.OS != "" && string(ictx.Build.TargetOS) != string(op.OS) {
			slog.Debug("skipping install op due to OS mismatch", "op", op.Kind, "op_os", op.OS, "target", ictx.Build.TargetOS)
			continue
		}
		if err := executeOp(ctx, op, ictx); err != nil {
			return fmt.Errorf("%s op: %w", op.Kind, err)
		}
	}
	return nil
}

func executeOp(ctx context.Context, op entity.InstallOp, ictx entity.InstallContext) error {
	switch op.Kind {
	case entity.OpExtract:
		return executeExtract(ctx, op, ictx)
	case entity.OpCreateDir:
		return executeCreateDir(op, ictx)
	case entity.OpCopy:
		return executeCopy(op, ictx, false)
	case entity.OpMove:
		return executeCopy(op, ictx, true)
	case entity.OpDelete:
		return executeDelete(op, ictx)
	case entity.OpPatch:
		return executePatch(op, ictx)
	default:
		return fmt.Errorf("unsupported install op %q", op.Kind)
	}
}

// renderTemplate renders a Go template expression against the build context.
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

// executeCreateDir creates a directory under the target tree.
func executeCreateDir(op entity.InstallOp, ictx entity.InstallContext) error {
	path, err := renderTemplate(op.Path, ictx.Build)
	if err != nil {
		return err
	}
	dir := filepath.Join(ictx.Build.TargetDir, filepath.FromSlash(path))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}
	slog.Info("created directory", "path", dir)
	return nil
}

// executeCopy copies (or, when move is set, moves) a file or directory within
// the target tree.
func executeCopy(op entity.InstallOp, ictx entity.InstallContext, move bool) error {
	from, err := renderTemplate(op.From, ictx.Build)
	if err != nil {
		return err
	}
	to, err := renderTemplate(op.To, ictx.Build)
	if err != nil {
		return err
	}
	src := filepath.Join(ictx.Build.TargetDir, filepath.FromSlash(from))
	dst := filepath.Join(ictx.Build.TargetDir, filepath.FromSlash(to))
	if strings.HasSuffix(op.To, "/") || strings.HasSuffix(op.To, "\\") {
		dst = filepath.Join(dst, filepath.Base(src))
	}

	if move {
		if err := movePath(src, dst); err != nil {
			return err
		}
		slog.Info("moved", "from", src, "to", dst)
		return nil
	}
	if err := copyPath(src, dst); err != nil {
		return err
	}
	slog.Info("copied", "from", src, "to", dst)
	return nil
}

// executeDelete removes a file or directory from the target tree.
func executeDelete(op entity.InstallOp, ictx entity.InstallContext) error {
	path, err := renderTemplate(op.Path, ictx.Build)
	if err != nil {
		return err
	}
	target := filepath.Join(ictx.Build.TargetDir, filepath.FromSlash(path))
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("delete %s: %w", target, err)
	}
	slog.Info("deleted", "path", target)
	return nil
}

// executeExtract extracts files matching the op's from glob out of the archive
// being installed into the op's to destination under the target tree.
func executeExtract(ctx context.Context, op entity.InstallOp, ictx entity.InstallContext) error {
	if ictx.ArchivePath == "" {
		return fmt.Errorf("extract requires the archive of the source being installed")
	}
	fromPattern, err := renderTemplate(op.From, ictx.Build)
	if err != nil {
		return err
	}
	toPath, err := renderTemplate(op.To, ictx.Build)
	if err != nil {
		return err
	}
	target := filepath.Join(ictx.Build.TargetDir, filepath.FromSlash(toPath))
	isToDir := strings.HasSuffix(op.To, "/") || strings.HasSuffix(op.To, "\\")
	return extractArchive(ctx, ictx.ArchivePath, fromPattern, target, isToDir)
}

// extractArchive copies matching entries of a .zip/.tar/.tar.gz archive into
// the target destination, preserving the from-glob relative structure when the
// destination is a directory.
func extractArchive(ctx context.Context, archivePath, fromPattern, toPath string, isToDir bool) error {
	lower := strings.ToLower(archivePath)
	isZip := strings.HasSuffix(lower, ".zip")
	isTarGz := strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
	isTar := strings.HasSuffix(lower, ".tar") && !isTarGz

	if !isZip && !isTarGz && !isTar {
		return fmt.Errorf("unsupported archive format: %s", archivePath)
	}

	if err := os.MkdirAll(filepath.Dir(toPath), 0o755); err != nil {
		return fmt.Errorf("create target dir %s: %w", filepath.Dir(toPath), err)
	}

	if isZip {
		return extractZip(ctx, archivePath, fromPattern, toPath, isToDir)
	}
	return extractTar(ctx, archivePath, fromPattern, toPath, isToDir, isTarGz)
}

func extractZip(ctx context.Context, archivePath, fromPattern, toPath string, isToDir bool) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip %s: %w", archivePath, err)
	}
	defer r.Close()

	for _, f := range r.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		// skip directories, since we only want file content extraction
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		if !matchesArchiveEntry(name, fromPattern) {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("open zip file %s: %w", f.Name, err)
		}

		destination := archiveDestination(name, fromPattern, toPath, isToDir)
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			rc.Close()
			return fmt.Errorf("create destination dir %s: %w", filepath.Dir(destination), err)
		}

		out, err := os.Create(destination)
		if err != nil {
			rc.Close()
			return fmt.Errorf("create destination %s: %w", destination, err)
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return fmt.Errorf("copy to %s: %w", destination, err)
		}
		out.Close()
		rc.Close()
		slog.Info("extracted file from archive", "file", name, "to", destination)
	}
	return nil
}

func extractTar(ctx context.Context, archivePath, fromPattern, toPath string, isToDir, isTarGz bool) error {
	var fileReader io.Reader
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open archive %s: %w", archivePath, err)
	}
	defer f.Close()

	if isTarGz {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("open gzip %s: %w", archivePath, err)
		}
		defer gz.Close()
		fileReader = gz
	} else {
		fileReader = f
	}

	tr := tar.NewReader(fileReader)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar %s: %w", archivePath, err)
		}

		if hdr.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(hdr.Name)
		if !matchesArchiveEntry(name, fromPattern) {
			continue
		}

		destination := archiveDestination(name, fromPattern, toPath, isToDir)
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return fmt.Errorf("create destination dir %s: %w", filepath.Dir(destination), err)
		}

		out, err := os.Create(destination)
		if err != nil {
			return fmt.Errorf("create destination %s: %w", destination, err)
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return fmt.Errorf("copy to %s: %w", destination, err)
		}
		out.Close()
		slog.Info("extracted file from archive", "file", name, "to", destination)
	}
	return nil
}

// matchesArchiveEntry reports whether an archive entry matches the from glob,
// falling back to a substring match on the glob prefix so patterns like
// "addons/amxmodx/*" match nested entries such as "addons/amxmodx/configs/modules.ini".
func matchesArchiveEntry(name, fromPattern string) bool {
	matched, err := filepath.Match(fromPattern, name)
	if err == nil && matched {
		return true
	}
	return strings.Contains(name, strings.TrimRight(fromPattern, "*"))
}

// archiveDestination resolves where a matched archive entry lands: inside the
// toPath directory preserving the relative structure, or exactly at toPath for
// a single-file destination.
func archiveDestination(name, fromPattern, toPath string, isToDir bool) string {
	if !isToDir {
		return toPath
	}
	relName := extractRelativeName(name, fromPattern)
	if relName == "" {
		relName = filepath.Base(name)
	}
	return filepath.Join(toPath, filepath.FromSlash(relName))
}

func extractRelativeName(name, fromPattern string) string {
	if strings.Contains(fromPattern, "*") {
		prefix := strings.SplitN(fromPattern, "*", 2)[0]
		if strings.HasPrefix(name, prefix) {
			return strings.TrimPrefix(name, prefix)
		}
	}
	return filepath.Base(name)
}

// executePatch applies one patch operation to a config file under the target
// tree.
func executePatch(op entity.InstallOp, ictx entity.InstallContext) error {
	file, err := renderTemplate(op.File, ictx.Build)
	if err != nil {
		return err
	}
	filePath := filepath.Join(ictx.Build.TargetDir, filepath.FromSlash(file))

	switch op.Action {
	case entity.PatchAppendUnique:
		return appendUnique(filePath, op.Value)
	case entity.PatchReplaceOrAdd:
		return replaceOrAdd(filePath, op.Key, op.Value)
	default:
		return fmt.Errorf("unknown patch action %q", op.Action)
	}
}

func appendUnique(filePath, value string) error {
	// ensure dir exists
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return fmt.Errorf("create dir for %s: %w", filePath, err)
	}

	existing := map[string]bool{}
	if f, err := os.Open(filePath); err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			existing[s.Text()] = true
		}
	}

	lines := strings.Split(value, "\n")
	toAppend := []string{}
	for _, line := range lines {
		if line == "" {
			continue
		}
		if !existing[line] {
			toAppend = append(toAppend, line)
		}
	}
	if len(toAppend) == 0 {
		return nil
	}

	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open file %s: %w", filePath, err)
	}
	defer f.Close()
	for _, line := range toAppend {
		if _, err := f.WriteString(line + "\n"); err != nil {
			return fmt.Errorf("write file %s: %w", filePath, err)
		}
	}
	return nil
}

// isKeySeparator reports whether the byte after a matched key is a valid
// separator, so "gamedll" does not clobber a "gamedll_linux" line.
func isKeySeparator(b byte) bool {
	return b == ' ' || b == '\t'
}

// readConfigLines reads an existing config file line by line. The file
// handle is closed before the function returns: on Windows an open read
// handle blocks later rename/remove of the same file ("sharing violation"),
// so callers must release it before writing the file back.
func readConfigLines(filePath string) ([]string, error) {
	f, err := os.OpenFile(filePath, os.O_RDONLY|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open file %s: %w", filePath, err)
	}
	defer f.Close()

	var lines []string
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("read file %s: %w", filePath, err)
		}
		if lineStr := strings.TrimRight(line, "\n"); lineStr != "" {
			lines = append(lines, lineStr)
		}
		if err == io.EOF {
			break
		}
	}
	return lines, nil
}

func replaceOrAdd(filePath, key, value string) error {
	// ensure dir exists
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return fmt.Errorf("create dir for %s: %w", filePath, err)
	}

	lines, err := readConfigLines(filePath)
	if err != nil {
		return err
	}
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, key) && (len(line) == len(key) || isKeySeparator(line[len(key)])) {
			lines[i] = fmt.Sprintf("%s %s", key, value)
			found = true
		}
	}
	if !found {
		lines = append(lines, fmt.Sprintf("%s %s", key, value))
	}

	// write back
	tmp := filePath + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return fmt.Errorf("write temp file %s: %w", tmp, err)
	}
	if err := replaceFile(tmp, filePath); err != nil {
		return fmt.Errorf("replace file %s: %w", filePath, err)
	}
	return nil
}

// replaceFile atomically replaces dst with the contents of src. On Unix
// os.Rename already overwrites an existing dst; on Windows it can fail with
// "Access is denied" / a sharing violation (e.g. when an old read handle was
// not released yet or the destination file is locked). When the direct
// rename fails and dst exists, fall back to removing dst first (both paths
// live in the same directory, so the remove+rename is safe and idempotent).
func replaceFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if _, statErr := os.Stat(dst); statErr != nil {
		return os.Rename(src, dst)
	}
	if err := os.Remove(dst); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// copyPath copies a file or a whole directory tree from src to dst.
func copyPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("stat %s: %w", src, err)
	}
	if info.IsDir() {
		return filepath.Walk(src, func(path string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(src, path)
			if err != nil {
				return err
			}
			target := filepath.Join(dst, rel)
			if fi.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			return copyFile(path, target)
		})
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create dir %s: %w", filepath.Dir(dst), err)
	}
	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("copy to %s: %w", dst, err)
	}
	return out.Close()
}

// movePath moves src to dst, falling back to copy+remove across filesystems.
func movePath(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyPath(src, dst); err != nil {
		return err
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("remove %s after move: %w", src, err)
	}
	return nil
}
