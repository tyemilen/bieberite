package providers

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"time"
)

type GalleryDl struct {
	Path string
}

func NewGalleryDlProvider(path string) GalleryDl {
	return GalleryDl{
		Path: path,
	}
}

func (gallerydl *GalleryDl) Process(rurl string, proxyUrl string, _fileType int, onProgress func()) (ProviderResult, error) {
	var result ProviderResult

	tempDir, err := os.MkdirTemp("", "gallerydl-something-*")
	result.TempPath = tempDir

	if err != nil {
		return result, err
	}

	cmd := exec.Command(
		gallerydl.Path,
		"--proxy", proxyUrl,
		"--range", "1-1",
		"-o", fmt.Sprintf("base-directory=%s", tempDir),
		"-o", "extractor.directory=[]",
		rurl,
	)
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

	log.Println(result.TempPath)
	return result, nil
}
