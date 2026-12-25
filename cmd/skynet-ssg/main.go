package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/ddelsizov/skynet-ssg/internal/builder"
	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/renderer"
)

// version is set at build time via -ldflags "-X main.version=x.y.z"
var version = "dev"

func main() {
	if err := rootCmd().ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:     "skynet-ssg",
		Short:   "A Jekyll-like static site generator",
		Version: version,

		SilenceErrors: true, // main prints the error
		SilenceUsage:  true, // a failed build is not a usage mistake
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(buildCmd())
	root.AddCommand(serveCmd())
	root.AddCommand(initCmd())
	return root
}

func buildCmd() *cobra.Command {
	var outputDir string

	cmd := &cobra.Command{
		Use:   "build [source-dir]",
		Short: "Build the static site",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sourceDir := "."
			if len(args) > 0 {
				sourceDir = args[0]
			}

			fmt.Fprintf(os.Stderr, "building %s → %s\n", sourceDir, outputDir)
			if _, err := buildSite(cmd.Context(), sourceDir, outputDir, false, os.Stderr); err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "done.")
			return nil
		},
	}

	cmd.Flags().StringVarP(&outputDir, "output", "o", "_site", "output directory")

	return cmd
}

// buildSite loads the configuration and templates and builds the site once.
func buildSite(ctx context.Context, sourceDir, outputDir string, preview bool, log io.Writer) (*config.SiteConfig, error) {
	cfg, err := config.Load(sourceDir)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if cfg.Title == "" {
		cfg.Title = "My Site"
	}
	r, err := renderer.NewHTMLRendererFromDir(filepath.Join(sourceDir, "templates"))
	if err != nil {
		return nil, fmt.Errorf("init renderer: %w", err)
	}
	return cfg, builder.NewSiteBuilder(parser.NewYAMLParser(), r).Build(ctx, builder.BuildOptions{
		SourceDir: sourceDir,
		OutputDir: outputDir,
		Config:    cfg,
		Preview:   preview,
		Log:       log,
	})
}

func initCmd() *cobra.Command {
	var siteName string

	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Scaffold a new skynet-ssg site",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}

			for _, d := range []string{dir + "/_posts", dir + "/pages"} {
				if err := os.MkdirAll(d, 0755); err != nil {
					return fmt.Errorf("init: create %s: %w", d, err)
				}
			}

			files := map[string]string{
				dir + "/site.yaml":               fmt.Sprintf("title: %q\nbase_url: \"http://localhost\"\nauthor: \"\"\n", siteName),
				dir + "/_posts/hello-world.yaml": "---\ntitle: \"Hello World\"\ndate: 2024-01-01\nlayout: post\ntags: [intro]\ncontent: |\n  Welcome to your new **skynet-ssg** site.\n",
				dir + "/pages/about.yaml":        "---\ntitle: \"About\"\nlayout: page\ncontent: |\n  This site is built with [skynet-ssg](https://github.com/ddelsizov/skynet-ssg).\n",
			}
			for path, content := range files {
				if _, err := os.Stat(path); err == nil {
					continue // already exists — do not overwrite
				}
				if err := os.WriteFile(path, []byte(content), 0644); err != nil {
					return fmt.Errorf("init: write %s: %w", path, err)
				}
			}

			fmt.Fprintf(os.Stderr, "initialized new site in %s\n", dir)
			return nil
		},
	}

	cmd.Flags().StringVarP(&siteName, "name", "n", "My Site", "site title written to site.yaml")
	return cmd
}
