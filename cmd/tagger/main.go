// Command tagger names clothes on photos and reads labels, for the app.
//
//	tagger serve    HTTP on :8090
//	tagger worker   the model process, started by serve when there is work
//	tagger cutout   one photo in, the garment without background out, then it ends
//	tagger health   exit 0 when the running tagger answers (Docker's check)
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eiyanproject/wardrobe/internal/obs"
	"github.com/eiyanproject/wardrobe/internal/tagger"
)

const (
	addr    = ":8090"
	library = "/usr/lib/libonnxruntime.so.1"
)

func main() {
	log := obs.NewLogger(os.Stderr).With("part", "tagger")
	err := errors.New("say serve, worker or health")
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "serve":
			w := &tagger.Worker{Command: []string{os.Args[0], "worker"}, Idle: 5 * time.Minute, Limit: 30 * time.Second}
			defer w.Stop()
			log.Info("started", "addr", addr)
			err = serve(tagger.NewServer(w, tagger.ReadText, tagger.CutOut, log))
		case "worker":
			err = work()
		case "cutout":
			if err = tagger.CutOne(library, "/model/u2netp.onnx", os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err) // for the process that asked
				os.Exit(tagger.ExitCode(err))
			}
		case "health":
			err = health()
		}
	}
	if err != nil {
		log.Error("stopped", "err", err.Error())
		os.Exit(1)
	}
}

func work() error {
	m, err := tagger.OpenModel(library, "/model/vision_model_int8.onnx")
	if err != nil {
		return err
	}
	return tagger.Work(os.Stdin, os.Stdout, m.Look)
}

func health() error {
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://127.0.0.1" + addr + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %d", res.StatusCode)
	}
	return nil
}

func serve(h http.Handler) error {
	// The longest wait: a job before this one, then this one.
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 90 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	bye, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(bye); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil // a photo that was being looked at is asked for again by the app
}
