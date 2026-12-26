package main

import (
	"compress/gzip"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
)

func hasDashboard() bool {
	return dashboardAssets["index.html"].Gzip != "" && notifierDigest != ""
}
func packedNotifier() []byte {
	data, err := base64.StdEncoding.DecodeString(notifierArchive)
	if err != nil {
		return nil
	}
	return data
}

func serveDashboard(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/dashboard/")
	if name == "" {
		name = "index.html"
	}
	entry, exists := dashboardAssets[name]
	if !exists {
		http.NotFound(w, r)
		return
	}
	var input io.Reader = base64.NewDecoder(base64.StdEncoding, strings.NewReader(entry.Gzip))
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Content-Type", entry.MIME)
	acceptsGzip := false
	for _, coding := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		if strings.TrimSpace(coding) == "gzip" {
			acceptsGzip = true
			break
		}
	}
	if acceptsGzip {
		w.Header().Set("Content-Encoding", "gzip")
	} else {
		plain, err := gzip.NewReader(input)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		defer plain.Close()
		input = plain
	}
	io.Copy(w, input)
}
