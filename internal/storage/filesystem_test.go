package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesystemStoreCreatesFolderAndWritesStream(t *testing.T) {
	fs, err := NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatalf("NewFilesystem() error = %v", err)
	}

	stored, err := fs.Store("products/product-1", "file123", "photo.png", "image/png", strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("Store() error = %v", err)
	}
	if stored.RelativePath != filepath.Join("products", "product-1", "file123.png") {
		t.Fatalf("unexpected relative path: %q", stored.RelativePath)
	}

	content, err := os.ReadFile(stored.AbsolutePath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != "hello" {
		t.Fatalf("unexpected content: %q", string(content))
	}
}
