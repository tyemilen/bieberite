package providers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

type GalleryDl struct {
	Path     string
	ConfPath string
}

func NewGalleryDlProvider(path string, conf string) GalleryDl {
	return GalleryDl{
		Path:     path,
		ConfPath: conf,
	}
}

func (gallerydl *GalleryDl) Process(rurl string, proxyUrl string, fileType int, onProgress func()) (ProviderResult, error) {
	var result ProviderResult

	tempDir, err := os.MkdirTemp("", "gallerydl-something-*")
	result.TempPath = tempDir

	if err != nil {
		return result, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(
		ctx,
		gallerydl.Path,
		"--proxy", proxyUrl,
		"-c", gallerydl.ConfPath,
		"--filesize-max", "100M",
		"--range", "1-1",
		"-o", fmt.Sprintf("base-directory=%s", tempDir),
		"-o", "extractor.directory=[]",
		rurl,
	)

	if err := cmd.Start(); err != nil {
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
