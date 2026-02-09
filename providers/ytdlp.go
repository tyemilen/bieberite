package providers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

type Ytdlp struct {
	Path string
}

func NewYtdlpProvider(path string) Ytdlp {
	return Ytdlp{
		Path: path,
	}
}

func (ytdlp *Ytdlp) Process(rurl string, proxyUrl string) (ProviderResult, context.CancelFunc, error) {
	noOpCancel := func() {}

	var result ProviderResult

	tempDir, err := os.MkdirTemp("", "ytdpl-video-*")
	result.TempPath = tempDir

	if err != nil {
		return result, noOpCancel, err
	}

	result.ContentType = "video"

	cmd := exec.Command(
		ytdlp.Path,
		"-f", "bestvideo[height<=1080]+bestaudio/best[height<=1080]",
		"-S", "res:1080,ext:mp4:m4a",
		"--restrict-filenames",
		"--proxy", proxyUrl,
		"--js-runtimes", "bun",
		"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
		rurl,
	)

	err = cmd.Run()

	if err != nil {
		return result, noOpCancel, err
	}

	files, err := os.ReadDir(tempDir)

	if err != nil {
		return result, noOpCancel, err
	}
	if len(files) <= 0 {
		return result, noOpCancel, errors.New("its dissapeared")
	}

	result.TempPath = fmt.Sprintf("%s/%s", tempDir, files[0].Name())
	return result, noOpCancel, nil
}
