package providers

import (
	"io"
	"time"
)

type ProviderResult struct {
	TempPath string
	Reader   io.ReadCloser
}

type Provider interface {
	Process(url string, proxyUrl string, fileType int, onProgress func()) (ProviderResult, error)
}

const (
	FILE_AUDIO = iota + 1
	FILE_VIDEO
	FILE_MAYBE_GIF
	FILE_OTHER
	FILE_NONE
)
const MAX_FILE_SIZE = 100 * 1024 * 1024

func waitForCmd(wait func() error, interval time.Duration, onProgress func()) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	done := make(chan error, 1)
	go func() {
		done <- wait()
	}()

	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			onProgress()
		}
	}
}
