package providers

import (
	"io"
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
	FILE_OTHER
)
