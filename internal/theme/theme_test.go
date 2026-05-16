package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWrite(t *testing.T) {
	const userCSS = "body { background: hotpink; } /* user theme */"

	tests := []struct {
		name          string
		setupUserCSS  bool
		wantUserCSS   bool
		wantNonEmpty  bool
	}{
		{
			name:         "user theme used when theme.css is present",
			setupUserCSS: true,
			wantUserCSS:  true,
			wantNonEmpty: true,
		},
		{
			name:         "embedded theme used when theme.css is absent",
			setupUserCSS: false,
			wantUserCSS:  false,
			wantNonEmpty: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sourceDir := t.TempDir()
			outputDir := t.TempDir()

			if tc.setupUserCSS {
				if err := os.WriteFile(filepath.Join(sourceDir, "theme.css"), []byte(userCSS), 0644); err != nil {
					t.Fatalf("setup: write theme.css: %v", err)
				}
			}

			if err := Write(sourceDir, outputDir); err != nil {
				t.Fatalf("Write() error: %v", err)
			}

			dest := filepath.Join(outputDir, "assets", "default.css")
			got, err := os.ReadFile(dest)
			if err != nil {
				t.Fatalf("read output: %v", err)
			}

			if tc.wantNonEmpty && len(got) == 0 {
				t.Error("output default.css is empty; want non-empty")
			}

			if tc.wantUserCSS {
				if string(got) != userCSS {
					t.Errorf("got css = %q; want %q", string(got), userCSS)
				}
			} else {
				// Embedded CSS must not equal the user-specific sentinel.
				if string(got) == userCSS {
					t.Errorf("got user css in output; want embedded default css")
				}
			}
		})
	}
}
