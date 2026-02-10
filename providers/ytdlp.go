package providers

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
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
		"--playlist-items", "0",
		"--no-playlist",
		"--match-filter", "duration <= 600",
		"--proxy", proxyUrl,
		"--js-runtimes", "bun",
		rurl,
	)
	cmd.Stdout = &outputBuf
	cmd.Stderr = &outputBuf

	if err := cmd.Start(); err != nil {
		return FILE_OTHER, err
	}

	err := waitForCmd(cmd.Wait, 100*time.Millisecond, onProgress)

	if err != nil {
		return FILE_OTHER, err
	}

	outputBufStr := outputBuf.String()

	playlistMatch := strings.Contains(outputBufStr, "Downloading playlist")

	if playlistMatch {
		return FILE_NONE, nil
	}

	audioMatch := strings.Contains(outputBufStr, "audio only")
	videoMatch := strings.Contains(outputBufStr, "video only")

	if audioMatch && !videoMatch {
		return FILE_AUDIO, nil
	}

	if videoMatch {
		return FILE_VIDEO, nil
	}

	re := regexp.MustCompile(`mp4.*unknown.*unknown.*unknown`)
	maybeGif := re.Match(outputBuf.Bytes())

	if maybeGif {
		return FILE_MAYBE_GIF, nil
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

	var cmd *exec.Cmd

	switch fileType {
	case FILE_VIDEO:
		cmd = exec.Command(
			ytdlp.Path,
			"-f", "bestvideo[height<=1080][ext=mp4]+bestaudio[ext=m4a]/best[height<=1080][ext=mp4]/best",
			"--merge-output-format", "mp4",
			"--recode-video", "mp4",
			"--no-playlist",
			"--match-filter", "duration <= 600",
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
			"--no-playlist",
			"--match-filter", "duration <= 600",
			"--audio-format", "mp3",
			"--audio-quality", "0",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", "bun",
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	case FILE_MAYBE_GIF:
		cmd = exec.Command(
			ytdlp.Path,
			"-f", "bestvideo/best",
			"--recode-video", "gif",
			"--no-playlist",
			"--match-filter", "duration <= 600",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", "bun",
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	default:
		return result, errors.New("Unknown file type")
	}
	if err := cmd.Start(); err != nil {
		if fileType == FILE_MAYBE_GIF {
			return ytdlp.Process(rurl, proxyUrl, FILE_VIDEO, onProgress)
		}
		return result, err
	}
	err = waitForCmd(cmd.Wait, 100*time.Millisecond, onProgress)

	if err != nil {
		return result, err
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
