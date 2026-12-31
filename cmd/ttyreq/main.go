package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/application"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/assertions"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/httpclient"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/logger"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/scripting"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/storage"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/template"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/tui"
)

const version = "0.1.0"

func main() {
	dirFlag := flag.String("dir", "", "workspace directory (defaults to TTYREQ_DIR, nearest ttyreq.ttyreq, or ~/.ttyreq)")
	initFlag := flag.Bool("init", false, "initialize starter workspace and exit")
	runFlag := flag.String("run", "", "execute a request by relative ID (e.g. examples/health-get) headlessly")
	orgFlag := flag.String("org", "", "organization slug override for --run")
	projFlag := flag.String("project", "", "project slug override for --run")
	envFlag := flag.String("env", "", "environment slug override for --run")
	logFlag := flag.Bool("log", false, "persist response snapshot log during --run")
	verFlag := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *verFlag {
		fmt.Printf("ttyreq v%s\n", version)
		return
	}

	var rootDir string
	var err error
	if *initFlag && *dirFlag == "" {
		cwd, cwdErr := os.Getwd()
		if cwdErr != nil {
			fatal(cwdErr)
		}
		rootDir, err = filepath.Abs(cwd)
	} else {
		rootDir, err = storage.DiscoverWorkspaceDir(*dirFlag)
	}
	if err != nil {
		fatal(err)
	}

	repo := storage.NewFileRepository(rootDir)
	wsSvc := application.NewWorkspaceService(repo)
	ws, err := wsSvc.EnsureInitialized()
	if err != nil {
		fatal(err)
	}

	if *initFlag {
		fmt.Printf("Initialized ttyreq workspace at %s\n", rootDir)
		return
	}

	reqSvc := application.NewRequestService(repo)
	resolver := template.NewResolver()
	httpExec := httpclient.NewClient(30 * time.Second)
	luaEng := scripting.NewLuaEngine(5 * time.Second)
	assertEval := assertions.NewEvaluator(resolver)
	respLogger := logger.NewFileLogger(rootDir, ws.Logging.Dir, ws.Logging.MaxBodyBytes)
	execSvc := application.NewExecutionService(repo, wsSvc, resolver, httpExec, luaEng, assertEval, respLogger)

	if *runFlag != "" {
		org := firstNonEmpty(*orgFlag, ws.ActiveOrg)
		proj := firstNonEmpty(*projFlag, ws.ActiveProject)
		env := firstNonEmpty(*envFlag, ws.ActiveEnv)
		req, err := reqSvc.GetRequest(org, proj, *runFlag)
		if err != nil {
			fatal(err)
		}
		saveLog := *logFlag || ws.Logging.Enabled
		result := execSvc.ExecuteRequest(context.Background(), req, env, saveLog)
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", result.Error)
			os.Exit(1)
		}
		fmt.Printf("%s %s -> %s (%dms, %d bytes)\n",
			result.Resolved.Method,
			result.Resolved.URL,
			result.Response.Status,
			result.Response.Duration.Milliseconds(),
			result.Response.SizeBytes,
		)
		for _, logLine := range result.Logs {
			fmt.Printf("  [%s] %s: %s\n", logLine.Source, logLine.Level, logLine.Message)
		}
		passed, failed := result.TestCounts()
		for _, tr := range result.Tests {
			mark := "PASS"
			if !tr.Passed {
				mark = "FAIL"
			}
			fmt.Printf("  %s [%s] %s", mark, tr.Source, tr.Name)
			if !tr.Passed && tr.Message != "" {
				fmt.Printf(" — %s", tr.Message)
			}
			fmt.Println()
		}
		if len(result.Response.Body) > 0 {
			fmt.Println("\n" + string(result.Response.Body))
		}
		if result.SavedLogPath != "" {
			fmt.Printf("\nSaved response log: %s\n", result.SavedLogPath)
		}
		if passed+failed > 0 {
			fmt.Printf("Tests: %d passed, %d failed\n", passed, failed)
		}
		if failed > 0 {
			os.Exit(1)
		}
		return
	}

	app := tui.NewApp(ws, wsSvc, reqSvc, execSvc)
	p := tea.NewProgram(app)
	if _, err := p.Run(); err != nil {
		fatal(err)
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "ttyreq: %v\n", err)
	os.Exit(1)
}
