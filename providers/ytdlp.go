package providers

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Ytdlp struct {
	Path string
}

func NewYtdlpProvider(path string) Ytdlp {
	return Ytdlp{
		Path: path,
	}
}

func (ytdlp *Ytdlp) GetFormatAuto(rurl string, proxyUrl string, onProgress func()) (int, error) {
	var outputBuf bytes.Buffer
	cmd := exec.Command(
		ytdlp.Path,
		"-F",
		"--proxy", proxyUrl,
		"--js-runtimes", "bun",
		rurl,
	)
	cmd.Stdout = &outputBuf
	cmd.Stderr = &outputBuf

	if err := cmd.Start(); err != nil {
		return FILE_OTHER, err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

loop:
	for {
		select {
		case err := <-done:
			if err != nil {
				log.Println(outputBuf.String())
				return FILE_OTHER, err
			}
			break loop
		default:
			onProgress()
			time.Sleep(100 * time.Millisecond)
		}
	}

	outputBufStr := outputBuf.String()

	audioMatch := strings.Contains(outputBufStr, "audio only")
	videoMatch := strings.Contains(outputBufStr, "video only")

	if audioMatch && !videoMatch {
		return FILE_AUDIO, nil
	}

	if videoMatch {
		return FILE_VIDEO, nil
	}

	return FILE_OTHER, nil
}

func (ytdlp *Ytdlp) Process(rurl string, proxyUrl string, fileType int, onProgress func()) (ProviderResult, error) {
	var result ProviderResult

	tempDir, err := os.MkdirTemp("", "ytdpl-video-*")
	result.TempPath = tempDir

	if err != nil {
		return result, err
	}
	var outputBuf bytes.Buffer

	var cmd *exec.Cmd

	switch fileType {
	case FILE_VIDEO:
		cmd = exec.Command(
			ytdlp.Path,
			"-f", "bestvideo[height<=1080][ext=mp4]+bestaudio[ext=m4a]/best[height<=1080][ext=mp4]/best",
			"--merge-output-format", "mp4",
			"--recode-video", "mp4",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", "bun",
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	case FILE_AUDIO:
		cmd = exec.Command(
			ytdlp.Path,
			"-f", "bestaudio/best",
			"--extract-audio",
			"--audio-format", "mp3",
			"--audio-quality", "0",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", "bun",
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	default:
		return result, errors.New("Unknown file type")
	}

	cmd.Stdout = &outputBuf
	cmd.Stderr = &outputBuf
	if err := cmd.Start(); err != nil {
		return result, err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

loop:
	for {
		select {
		case err := <-done:
			if err != nil {
				log.Println("Command failed. Log output:")
				log.Println(outputBuf.String())
				return result, err
			}
			break loop
		default:
			onProgress()
			time.Sleep(100 * time.Millisecond)
		}
	}

	files, err := os.ReadDir(tempDir)

	if err != nil {
		return result, err
	}
	if len(files) <= 0 {
		return result, errors.New("its dissapeared")
	}

	result.TempPath = fmt.Sprintf("%s/%s", tempDir, files[0].Name())

	return result, nil
}
