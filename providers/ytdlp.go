package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Ytdlp struct {
	Path string
}

type YtdlpMetadata struct {
	Author   string  `json:"author"`
	Title    string  `json:"title"`
	FileSize float64 `json:"size"`
}

func NewYtdlpProvider(path string) Ytdlp {
	return Ytdlp{
		Path: path,
	}
}

const JS_RUNTIME = "bun"

func (ytdlp *Ytdlp) GetMetadata(rurl string, proxyUrl string, onProgress func()) (YtdlpMetadata, error) {
	var meta YtdlpMetadata

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		ctx,
		ytdlp.Path,
		"--print", "{\"author\": %(uploader)j, \"title\": %(title)j, \"size\": %(requested_formats.0.filesize+requested_formats.1.filesize)d}",
		"--skip-download",
		"--proxy", proxyUrl,
		"--js-runtimes", JS_RUNTIME,
		rurl,
	)

	var output bytes.Buffer

	cmd.Stdout = &output
	cmd.Stderr = &output

	if err := cmd.Start(); err != nil {
		return meta, err
	}

	err := waitForCmd(cmd.Wait, 100*time.Millisecond, onProgress)

	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(output.Bytes(), &meta); err != nil {
		return meta, err
	}

	return meta, nil
}

func (ytdlp *Ytdlp) GetFormatAuto(rurl string, proxyUrl string, onProgress func()) (int, error) {
	meta, _ := ytdlp.GetMetadata(rurl, proxyUrl, onProgress)

	if meta.FileSize >= MAX_FILE_SIZE {
		return FILE_NONE, nil
	}

	if strings.HasSuffix(meta.Author, "- Topic") {
		return FILE_AUDIO, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var outputBuf bytes.Buffer
	cmd := exec.CommandContext(
		ctx,
		ytdlp.Path,
		"-F",
		"--playlist-items", "0",
		"--no-playlist",
		"--proxy", proxyUrl,
		"--js-runtimes", JS_RUNTIME,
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
		return FILE_OTHER, nil // gallery dl doesnt support audio/video playlists anyways, so whatever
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

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	switch fileType {
	case FILE_VIDEO:
		cmd = exec.CommandContext(
			ctx,
			ytdlp.Path,
			"-f", "bestvideo[height<=1080][ext=mp4]+bestaudio[ext=m4a]/best[height<=1080][ext=mp4]/best",
			"--merge-output-format", "mp4",
			"--recode-video", "mp4",
			"--no-playlist",
			"--max-filesize", "100M",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", JS_RUNTIME,
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	case FILE_AUDIO:
		cmd = exec.CommandContext(
			ctx,
			ytdlp.Path,
			"-f", "bestaudio/best",
			"--extract-audio",
			"--no-playlist",
			"--max-filesize", "100M",
			"--audio-format", "mp3",
			"--audio-quality", "0",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", JS_RUNTIME,
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	case FILE_MAYBE_GIF:
		cmd = exec.CommandContext(
			ctx,
			ytdlp.Path,
			"-f", "bestvideo/best",
			"--recode-video", "gif",
			"--no-playlist",
			"--max-filesize", "100M",
			"--restrict-filenames",
			"--proxy", proxyUrl,
			"--js-runtimes", JS_RUNTIME,
			"-o", fmt.Sprintf("%s/%%(title)s.%%(ext)s", tempDir),
			rurl,
		)
	default:
		return result, errors.New("Unknown file type")
	}

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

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
		log.Println(output.String())
		return result, errors.New("its dissapeared")
	}

	result.TempPath = fmt.Sprintf("%s/%s", tempDir, files[0].Name())

	return result, nil
}
