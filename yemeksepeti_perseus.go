package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"regexp"
)

func Get_yemeksepeti_perseus() (string, string, string) {
	url := "https://www.yemeksepeti.com/restaurants/new?lat=0&lng=0&vertical=restaurants"

	client := &http.Client{}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		panic(err)
	}

	// Header'lar
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Accept-Language", "tr-TR,tr;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Connection", "keep-alive")

	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	var reader io.ReadCloser
	if resp.Header.Get("Content-Encoding") == "gzip" {
		reader, err = gzip.NewReader(resp.Body)
		if err != nil {
			panic(err)
		}
		defer reader.Close()
	} else {
		reader = resp.Body
	}

	bodyBytes, err := io.ReadAll(reader)
	if err != nil {
		panic(err)
	}
	body := string(bodyBytes)

	regex_perseus_client_id := regexp.MustCompile(`"perseusClientId":"([^"]+)"`)
	regex_perseus_session_id := regexp.MustCompile(`"perseusSessionId":"([^"]+)"`)
	regex_dps_session_id := regexp.MustCompile(`"dpsSessionId":"([^"]+)"`)

	return regex_perseus_client_id.FindStringSubmatch(body)[1], regex_perseus_session_id.FindStringSubmatch(body)[1], regex_dps_session_id.FindStringSubmatch(body)[1]
}
