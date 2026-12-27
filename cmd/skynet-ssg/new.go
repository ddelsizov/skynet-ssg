package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ddelsizov/skynet-ssg/internal/model"
)

func newCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "new",
		Short: "Create a post or page",
	}
	for _, c := range []struct{ kind, dir string }{{"post", "_posts"}, {"page", "pages"}} {
		var draft bool
		sub := &cobra.Command{
			Use:   c.kind + " <title> [source-dir]",
			Short: fmt.Sprintf("Create a %s in %s/ and print its path", c.kind, c.dir),
			Args:  cobra.RangeArgs(1, 2),
			RunE: func(cmd *cobra.Command, args []string) error {
				sourceDir := "."
				if len(args) > 1 {
					sourceDir = args[1]
				}
				if _, err := os.Stat(sourceDir); err != nil {
					return fmt.Errorf("new: %w", err)
				}
				path, err := createPage(filepath.Join(sourceDir, c.dir), c.kind, args[0], draft)
				if err != nil {
					return fmt.Errorf("new: %w", err)
				}
				fmt.Fprintln(cmd.OutOrStdout(), path)
				return nil
			},
		}
		sub.Flags().BoolVarP(&draft, "draft", "d", false, "leave it out of the site until you remove the draft line")
		cmd.AddCommand(sub)
	}
	return cmd
}

// createPage writes a Markdown file for a new post or page. Posts get the
// current time as their date.
//
// The file name comes from model.TagSlug, not from the slugify of the parser:
// a file name must be safe on every file system (no ":", "?", '"', ...),
// while the parser derives the address from whatever name the file already
// has. The two can therefore differ for the same title; both are stable on
// their own.
func createPage(dir, layout, title string, draft bool) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", fmt.Errorf("the title is empty")
	}
	if strings.ContainsAny(title, `/\`) {
		return "", fmt.Errorf("the title cannot contain / or \\")
	}
	path := filepath.Join(dir, model.TagSlug(title)+".md")
	if exists(path) {
		return "", fmt.Errorf("there is already a %s with this name in %s", layout, dir)
	}
	text := fmt.Sprintf("---\ntitle: %q\n", title)
	if layout == "post" {
		text += "date: " + time.Now().Format(time.RFC3339) + "\n"
	}
	text += "layout: " + layout + "\n"
	if draft {
		text += "draft: true\n"
	}
	text += "---\n\nWrite here.\n"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(text), 0644)
}

// exists reports whether there is a file for the page at path, a Markdown file,
// or a YAML file with the same name.
func exists(path string) bool {
	for _, p := range []string{path, strings.TrimSuffix(path, ".md") + ".yaml"} {
		if _, err := os.Lstat(p); err == nil {
			return true
		}
	}
	return false
}
