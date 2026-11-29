package gitops

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os/exec"
)

// ServeInfoRefs implements Git Smart HTTP GET /<owner>/<repo>.git/info/refs?service=git-upload-pack|git-receive-pack.
func ServeInfoRefs(w http.ResponseWriter, r *http.Request, repoPath string) {
	service := r.URL.Query().Get("service")
	if service != "git-upload-pack" && service != "git-receive-pack" {
		http.Error(w, "unsupported git service", http.StatusForbidden)
		return
	}
	sub := service[4:] // "upload-pack" or "receive-pack"
	cmd := exec.CommandContext(r.Context(), "git", sub, "--stateless-rpc", "--advertise-refs", repoPath)
	out, err := cmd.Output()
	if err != nil {
		http.Error(w, "git advertise-refs failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", fmt.Sprintf("application/x-%s-advertisement", service))
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	pkt := fmt.Sprintf("# service=%s\n", service)
	pktLine := fmt.Sprintf("%04x%s0000", len(pkt)+4, pkt)
	_, _ = w.Write([]byte(pktLine))
	_, _ = w.Write(out)
}

// ServeServiceRPC implements Git Smart HTTP POST /<owner>/<repo>.git/git-upload-pack or git-receive-pack.
func ServeServiceRPC(w http.ResponseWriter, r *http.Request, repoPath, service string, onReceive func()) {
	if service != "git-upload-pack" && service != "git-receive-pack" {
		http.Error(w, "unsupported git service", http.StatusForbidden)
		return
	}
	sub := service[4:]

	var body io.Reader = r.Body
	if r.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			http.Error(w, "invalid gzip body", http.StatusBadRequest)
			return
		}
		defer gz.Close()
		body = gz
	}

	cmd := exec.CommandContext(r.Context(), "git", sub, "--stateless-rpc", repoPath)
	cmd.Stdin = body

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := cmd.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", fmt.Sprintf("application/x-%s-result", service))
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, stdout)

	if err := cmd.Wait(); err == nil && service == "git-receive-pack" && onReceive != nil {
		go onReceive()
	}
}
