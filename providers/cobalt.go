package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type CobaltRequest struct {
	Url             string `json:"url"`
	AudioBitrate    string `json:"audioBitrate"`
	AudioFormat     string `json:"audioFormat"`
	DownloadMode    string `json:"downloadMode"`
	FilenameStyle   string `json:"filenameStyle"`
	VideoQuality    string `json:"videoQuality"`
	DisableMetadata bool   `json:"disableMetadata"`
	AlwaysProxy     bool   `json:"alwaysProxy"`
	LocalProcessing string `json:"localProcessing"`
}

type CobaltPickerResponse struct {
	Type  string `json:"type"`
	Url   string `json:"url"`
	Thumb string `json:"thumb"`
}

type CobaltResponse struct {
	Status   string                 `json:"status"`
	Url      string                 `json:"url"`
	Filename string                 `json:"filename"`
	Picker   []CobaltPickerResponse `json:"picker"`
}

type Cobalt struct {
	Client  *http.Client
	Address string
}

func NewCobaltProvider(addr string, client *http.Client) Cobalt {
	return Cobalt{
		Client:  client,
		Address: addr,
	}
}

func (cobalt *Cobalt) Process(rurl string, _ string) (ProviderResult, context.CancelFunc, error) {
	var result ProviderResult

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

	cobaltRequest := CobaltRequest{
		Url:             rurl,
		AudioBitrate:    "128",
		AudioFormat:     "mp3",
		DownloadMode:    "auto",
		FilenameStyle:   "basic",
		VideoQuality:    "1080",
		DisableMetadata: false,
		AlwaysProxy:     false,
		LocalProcessing: "disabled",
	}
	reqBody, err := json.Marshal(cobaltRequest)

	if err != nil {
		return result, cancel, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cobalt.Address, bytes.NewBuffer(reqBody))

	if err != nil {
		return result, cancel, err
	}

	req.Header.Add("Accept", "application/json")
	req.Header.Add("Content-Type", "application/json")

	res, err := cobalt.Client.Do(req)

	if err != nil {
		return result, cancel, err
	}

	bodyBytes, err := io.ReadAll(res.Body)
	if err != nil {
		return result, cancel, err
	}

	var cobaltResponse CobaltResponse

	err = json.Unmarshal(bodyBytes, &cobaltResponse)

	if err != nil {
		return result, cancel, err
	}
	if cobaltResponse.Status == "error" {
		return result, cancel, errors.New("Cobalt API Error")
	}
	res.Body.Close()

	var url string
	switch cobaltResponse.Status {
	case "picker":
		url = cobaltResponse.Picker[0].Url
	case "tunnel", "redirect":
		url = cobaltResponse.Url
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return result, cancel, err
	}

	res, err = cobalt.Client.Do(req)

	if err != nil {
		return result, cancel, err
	}

	result.ContentType = res.Header.Get("Content-Type")
	result.Filename = cobaltResponse.Filename
	result.Reader = res.Body

	return result, cancel, nil
}
