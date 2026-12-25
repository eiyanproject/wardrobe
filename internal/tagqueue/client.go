package tagqueue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

var (
	// ErrDown: nobody answers, so this says nothing about the photo.
	ErrDown = errors.New("the tagger cannot be reached")
	// ErrUnreadable: another try would end the same.
	ErrUnreadable = errors.New("the tagger cannot read this photo")
)

// Client talks to the tagger container.
type Client struct{ URL string }

// tagTime is over the tagger's own limit of 30 s for a job.
const tagTime = 40 * time.Second

func (c Client) Tag(ctx context.Context, kind string, photo []byte) (domain.Tags, error) {
	ctx, cancel := context.WithTimeout(ctx, tagTime)
	defer cancel()
	res, err := c.send(ctx, http.MethodPost, "/tag?kind="+kind, photo)
	if err != nil {
		return domain.Tags{}, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnprocessableEntity:
		return domain.Tags{}, ErrUnreadable
	default:
		return domain.Tags{}, fmt.Errorf("the tagger answered %d", res.StatusCode)
	}
	var t domain.Tags
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t); err != nil {
		return domain.Tags{}, fmt.Errorf("the tagger's answer: %w", err)
	}
	return t, nil
}

// Cutout gives the garment without its background as WebP, or nil when that
// does not work out for this photo.
func (c Client) Cutout(ctx context.Context, photo []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, tagTime)
	defer cancel()
	res, err := c.send(ctx, http.MethodPost, "/cutout", photo)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(res.Body, 1<<20))
	case http.StatusNoContent:
		return nil, nil
	case http.StatusUnprocessableEntity:
		return nil, ErrUnreadable
	}
	return nil, fmt.Errorf("the tagger answered %d", res.StatusCode)
}

func (c Client) Healthy(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	res, err := c.send(ctx, http.MethodGet, "/healthz", nil)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func (c Client) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" { // also a name that is not known
		return nil, fmt.Errorf("%w: %w", ErrDown, err)
	}
	return res, err
}
