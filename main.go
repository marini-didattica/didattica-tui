package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"didattica-tui/internal/app"
	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
)

const version = "0.1.0"

func main() {
	rootFlag := flag.String("root", "", "materiale repository root (default: cwd, then ../materiale)")
	configFlag := flag.String("config", "", "config file (default: $XDG_CONFIG_HOME/didattica-tui/config.toml)")
	printConfig := flag.Bool("print-config", false, "print the config path and file, then exit")
	check := flag.Bool("check", false, "load the materiale snapshot, print a summary, then exit")
	showVersion := flag.Bool("version", false, "print the version, then exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("didattica-tui", version)
		return
	}

	configPath := *configFlag
	if configPath == "" {
		defaultPath, err := config.DefaultPath()
		if err != nil {
			fatal(err)
		}
		configPath = defaultPath
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fatal(err)
	}

	if *printConfig {
		fmt.Println("# config:", configPath)
		content, err := os.ReadFile(configPath)
		if err != nil {
			fatal(err)
		}
		fmt.Print(string(content))
		return
	}

	root, err := resolveRoot(*rootFlag)
	if err != nil {
		fatal(err)
	}

	if *check {
		state, err := materiale.Load(root, cfg.Bun, cfg.Typst)
		if err != nil {
			fatal(err)
		}
		fmt.Printf(
			"root: %s\ntests: %d\ncohorts: %d\nissues: %d\n",
			root, len(state.Tests), len(state.Cohorts), len(state.Issues),
		)
		for _, issue := range state.Issues {
			fmt.Println("-", issue)
		}
		return
	}

	r := runner.New(cfg, root)
	defer r.Close()

	program := tea.NewProgram(
		app.New(cfg, root, r),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := program.Run(); err != nil {
		fatal(err)
	}
}

func resolveRoot(flagRoot string) (string, error) {
	if flagRoot != "" {
		expanded, err := expandHome(flagRoot)
		if err != nil {
			return "", err
		}
		abs, err := filepath.Abs(expanded)
		if err != nil {
			return "", err
		}
		if err := materiale.ValidateRoot(abs); err != nil {
			return "", err
		}
		return abs, nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if err := materiale.ValidateRoot(cwd); err == nil {
		return cwd, nil
	}

	// Convenient when developing from the sibling didattica-tui directory.
	sibling := filepath.Join(filepath.Dir(cwd), "materiale")
	if err := materiale.ValidateRoot(sibling); err == nil {
		return sibling, nil
	}

	return "", fmt.Errorf(
		"esegui didattica-tui dalla root di materiale oppure passa --root <materiale>",
	)
}

func expandHome(value string) (string, error) {
	if value == "~" {
		return os.UserHomeDir()
	}
	if strings.HasPrefix(value, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, value[2:]), nil
	}
	return value, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "didattica-tui:", err)
	os.Exit(1)
}
