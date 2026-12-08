package main

import (
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/go-scopy/go-scopy/internal/config"
	"github.com/go-scopy/go-scopy/internal/core"
	"github.com/go-scopy/go-scopy/internal/desktop"
	"github.com/go-scopy/go-scopy/internal/tools"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/singleinstance"
	"github.com/vivaui/viva/ui"
)

func main() {
	if tools.RunAppMetaWorker(os.Args[1:]) {
		return
	}
	dir := flag.String("data-dir", "", "configuration directory (defaults to the user config directory)")
	root := flag.String("tools-root", "", "directory containing tools/scrcpy (defaults to executable directory)")
	flag.Parse()
	launches := make(chan struct{}, 1)
	claim, primary, err := singleinstance.SingleInstance("dev.goscopy.desktop", os.Args[1:], func([]string) {
		select {
		case launches <- struct{}{}:
		default:
		}
	})
	if err != nil {
		log.Printf("single instance: %v", err)
		return
	}
	if !primary {
		return
	}
	defer claim.Close()
	if *dir == "" {
		value, err := config.Directory()
		if err != nil {
			log.Fatal(err)
		}
		*dir = value
	}
	if err := os.MkdirAll(*dir, 0700); err != nil {
		log.Fatal(err)
	}
	if file, err := os.OpenFile(filepath.Join(*dir, "startup.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600); err == nil {
		defer file.Close()
		log.SetOutput(io.MultiWriter(os.Stderr, file))
	}
	// GUI builds may have no stderr console. Keep runtime crash stacks separate
	// from ordinary logs; SetCrashOutput duplicates the descriptor internally.
	if file, err := os.OpenFile(filepath.Join(*dir, "crash.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600); err == nil {
		if err := debug.SetCrashOutput(file, debug.CrashOptions{}); err != nil {
			log.Printf("configure crash log: %v", err)
		}
		file.Close()
	}
	if *root == "" {
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		*root = filepath.Dir(exe)
	}
	backend, err := core.New(*dir, *root)
	if err != nil {
		log.Print(err)
		return
	}
	defer backend.Close()
	shell := desktop.New(backend)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-launches:
				shell.RequestShow()
			case <-done:
				return
			}
		}
	}()
	var canvas ui.Canvas
	if err = app.RunApplication(func(application *app.Application) error {
		shell.SetApplication(application)
		window, err := application.OpenWindow(shell.Config(), &canvas)
		if err != nil {
			return err
		}
		shell.BindMainWindow(window)
		// Collect results that completed before the window bound its invalidator.
		shell.Wake()
		return nil
	}); err != nil {
		log.Print(err)
	}
}
