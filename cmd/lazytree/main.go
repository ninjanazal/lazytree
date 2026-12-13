package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/eurico-martins/lazytree/internal/config"
	"github.com/eurico-martins/lazytree/internal/git"
	"github.com/eurico-martins/lazytree/internal/ui"
	"github.com/eurico-martins/lazytree/internal/update"
)

const usage = `lazytree - a terminal UI for exploring Git history

Usage:
  lazytree [path]      open the repository containing path (default: .)
  lazytree update      replace this binary with the latest release
  lazytree --version
  lazytree --help

Press ? inside lazytree for key bindings. Optional config:
~/.config/lazytree/config.toml (see the README). Set update_check = false
there to stop the startup check for new releases.
`

// version is set at release time (-ldflags "-X main.version=v0.1.0").
var version = "dev"

func main() {
	repoPath := "."
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Println("lazytree", version)
			return
		case "--help", "-h", "help":
			fmt.Print(usage)
			return
		case "update":
			if err := runUpdate(); err != nil {
				fmt.Fprintf(os.Stderr, "lazytree: %v\n", err)
				os.Exit(1)
			}
			return
		}
		repoPath = os.Args[1]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	root, err := git.ResolveRepo(ctx, repoPath)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lazytree: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lazytree: %v\n", err)
		os.Exit(1)
	}
	switch cfg.Theme {
	case "light":
		lipgloss.SetHasDarkBackground(false)
	case "dark":
		lipgloss.SetHasDarkBackground(true)
	}

	if err := ui.ApplyKeys(cfg.Keys); err != nil {
		fmt.Fprintf(os.Stderr, "lazytree: config [keys]: %v\n", err)
		os.Exit(1)
	}
	if err := ui.ApplyColors(cfg.Colors, cfg.LaneColors); err != nil {
		fmt.Fprintf(os.Stderr, "lazytree: config [colors]: %v\n", err)
		os.Exit(1)
	}

	runner := &git.Runner{RepoPath: root}
	opts := optionsFrom(cfg)
	if cfg.UpdateCheck {
		opts.CheckUpdate = updateChecker(version)
	}
	model := ui.NewAppWithOptions(runner, opts)

	p := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "lazytree: %v\n", err)
		os.Exit(1)
	}
}

// optionsFrom maps the loaded config onto the UI's options.
func optionsFrom(cfg config.Config) ui.Options {
	return ui.Options{
		FetchInterval: cfg.FetchInterval,
		ShowAll:       cfg.ShowAll,
		HideTags:      cfg.HideTags,
		HideRemotes:   cfg.HideRemotes,
		HideRefs:      cfg.HideRefs,
		Layout:        cfg.Layout,
	}
}

// updateChecker returns the startup check for a newer release, or nil for
// builds that can't be compared ("dev").
func updateChecker(current string) func(ctx context.Context) (string, error) {
	if _, ok := update.ParseVersion(current); !ok {
		return nil
	}
	return func(ctx context.Context) (string, error) {
		rel, err := update.Latest(ctx, http.DefaultClient, update.APIBase, update.Repo)
		if err != nil || !update.IsNewer(current, rel.Tag) {
			return "", err
		}
		return rel.Tag, nil
	}
}

// runUpdate implements `lazytree update`.
func runUpdate() error {
	if _, ok := update.ParseVersion(version); !ok {
		fmt.Printf("lazytree %s is a development build; it can't be updated in place\n", version)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client := &http.Client{}
	rel, err := update.Latest(ctx, client, update.APIBase, update.Repo)
	if err != nil {
		return err
	}
	if !update.IsNewer(version, rel.Tag) {
		fmt.Printf("lazytree %s is up to date\n", version)
		return nil
	}
	fmt.Printf("updating lazytree %s -> %s\n", version, rel.Tag)
	if err := update.Apply(ctx, client, rel, exe); err != nil {
		return err
	}
	fmt.Printf("updated %s to %s\n", exe, rel.Tag)
	return nil
}
