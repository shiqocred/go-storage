package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var ErrInvalidPath = errors.New("invalid storage path")

var safeSegment = regexp.MustCompile(`[^a-zA-Z0-9._=-]+`)

type Filesystem struct {
	root string
}

func NewFilesystem(root string) (*Filesystem, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	return &Filesystem{root: abs}, nil
}

func (fs *Filesystem) Root() string {
	return fs.root
}

func (fs *Filesystem) Store(folder, id, originalName, contentType string, body io.Reader) (StoredFile, error) {
	folder = CleanFolder(folder)
	if folder == "" || strings.TrimSpace(id) == "" {
		return StoredFile{}, ErrInvalidPath
	}

	storedName := BuildStoredName(id, originalName, contentType)
	relativePath := filepath.Join(folder, storedName)
	absolutePath, err := fs.safeJoin(relativePath)
	if err != nil {
		return StoredFile{}, err
	}
	if err := os.MkdirAll(filepath.Dir(absolutePath), 0o755); err != nil {
		return StoredFile{}, fmt.Errorf("create target folder: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(absolutePath), storedName+"-*.uploading")
	if err != nil {
		return StoredFile{}, fmt.Errorf("create temporary upload file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	size, err := io.Copy(tmp, body)
	if err != nil {
		return StoredFile{}, fmt.Errorf("write uploaded stream: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return StoredFile{}, fmt.Errorf("sync uploaded file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return StoredFile{}, fmt.Errorf("close uploaded file: %w", err)
	}
	if err := os.Rename(tmpPath, absolutePath); err != nil {
		return StoredFile{}, fmt.Errorf("finalize uploaded file: %w", err)
	}

	return StoredFile{Folder: folder, StoredName: storedName, RelativePath: relativePath, AbsolutePath: absolutePath, Size: size}, nil
}

func (fs *Filesystem) Open(relativePath string) (*os.File, error) {
	path, err := fs.safeJoin(relativePath)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (fs *Filesystem) Delete(relativePath string) error {
	path, err := fs.safeJoin(relativePath)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete file: %w", err)
	}
	return nil
}

func (fs *Filesystem) safeJoin(relativePath string) (string, error) {
	cleaned := filepath.Clean(relativePath)
	if cleaned == "." || filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") || strings.Contains(cleaned, string(filepath.Separator)+".."+string(filepath.Separator)) {
		return "", ErrInvalidPath
	}
	path := filepath.Join(fs.root, cleaned)
	if !strings.HasPrefix(path, fs.root+string(filepath.Separator)) && path != fs.root {
		return "", ErrInvalidPath
	}
	return path, nil
}

func CleanFolder(folder string) string {
	parts := strings.FieldsFunc(folder, func(r rune) bool { return r == '/' || r == '\\' })
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		segment := CleanSegment(part)
		if segment != "" && segment != "." && segment != ".." {
			clean = append(clean, segment)
		}
	}
	return filepath.Join(clean...)
}

func CleanSegment(value string) string {
	value = strings.TrimSpace(value)
	value = safeSegment.ReplaceAllString(value, "-")
	value = strings.Trim(value, ".-")
	return value
}

func BuildStoredName(id, originalName, contentType string) string {
	id = CleanSegment(id)
	ext := strings.ToLower(filepath.Ext(originalName))
	if ext == "" {
		ext = extensionFromContentType(contentType)
	}
	return id + ext
}

func extensionFromContentType(contentType string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0])) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "application/pdf":
		return ".pdf"
	default:
		return ""
	}
}

type StoredFile struct {
	Folder       string
	StoredName   string
	RelativePath string
	AbsolutePath string
	Size         int64
}
