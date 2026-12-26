package api

import (
	"context"
	"fmt"
	"io"
	"net/url"
)

func (c *Client) ListScratch(ctx context.Context, team, game, path string) ([]ScratchObject, error) {
	var objects []ScratchObject
	endpoint := fmt.Sprintf("%s/file/game/%s/%s/scratch/%s", c.baseURL, url.PathEscape(team), url.PathEscape(game), url.PathEscape(path))
	if err := c.getJSON(ctx, endpoint, &objects); err != nil {
		return nil, fmt.Errorf("list scratch: %w", err)
	}
	return objects, nil
}

func (c *Client) InitUpload(ctx context.Context, body FileUploadBody) (*UploadResponse, error) {
	var resp UploadResponse
	if err := c.postJSON(ctx, c.baseURL+"/file/upload", body, &resp); err != nil {
		return nil, fmt.Errorf("init upload: %w", err)
	}
	if resp.URL == "" {
		return nil, fmt.Errorf("init upload: Studio returned no upload URL")
	}
	return &resp, nil
}

func (c *Client) InitMultiUpload(ctx context.Context, body FileMultiUploadBody) (*MultiUploadInitResponse, error) {
	var resp MultiUploadInitResponse
	if err := c.postJSON(ctx, c.baseURL+"/file/multiupload", body, &resp); err != nil {
		return nil, fmt.Errorf("init multiupload: %w", err)
	}
	if resp.Key == "" || resp.UploadID == "" || len(resp.Parts) == 0 || len(resp.Parts) != len(body.Parts) {
		return nil, fmt.Errorf("init multiupload: incomplete Studio response (%d of %d parts)", len(resp.Parts), len(body.Parts))
	}
	// The browser pairs response entries with slices by position. Requests
	// and completion always use the worker's one-based part numbers.
	zeroBased := resp.Parts[0].Number == 0
	seen := make([]bool, len(body.Parts))
	for i := range resp.Parts {
		part := &resp.Parts[i]
		if zeroBased {
			part.Number++
		}
		index := part.Number - 1
		if index < 0 || index >= len(body.Parts) || seen[index] {
			return nil, fmt.Errorf("init multiupload: invalid or duplicate part %d", part.Number)
		}
		seen[index] = true
		if part.Size != body.Parts[index].Size || (!part.Complete && part.URL == "") {
			return nil, fmt.Errorf("init multiupload: invalid size or missing URL for part %d", part.Number)
		}
	}
	return &resp, nil
}

func (c *Client) CompleteMultiUpload(ctx context.Context, body FileCompleteBody) (*CompleteResponse, error) {
	var resp CompleteResponse
	if err := c.postJSON(ctx, c.baseURL+"/file/complete", body, &resp); err != nil {
		return nil, fmt.Errorf("complete multiupload: %w", err)
	}
	return &resp, nil
}

func (c *Client) CopyFile(ctx context.Context, team, game, pathFrom, pathTo string) (*CopyResponse, error) {
	var resp CopyResponse
	body := map[string]string{
		"team":     team,
		"game":     game,
		"pathFrom": pathFrom,
		"pathTo":   pathTo,
	}
	if err := c.postJSON(ctx, c.baseURL+"/file/copy", body, &resp); err != nil {
		return nil, fmt.Errorf("copy file: %w", err)
	}
	return &resp, nil
}

func (c *Client) MultiCopy(ctx context.Context, body FileMulticopyBody) (*MultiUploadInitResponse, error) {
	var resp MultiUploadInitResponse
	if err := c.postJSON(ctx, c.baseURL+"/file/multicopy", body, &resp); err != nil {
		return nil, fmt.Errorf("multicopy: %w", err)
	}
	return &resp, nil
}

func (c *Client) DeleteFiles(ctx context.Context, team, game string, paths []string) (*DeleteResponse, error) {
	var resp DeleteResponse
	body := DeleteBody{Team: team, Game: game, Paths: paths}
	if err := c.postJSON(ctx, c.baseURL+"/file/delete", body, &resp); err != nil {
		return nil, fmt.Errorf("delete files: %w", err)
	}
	return &resp, nil
}

func (c *Client) PublishMath(ctx context.Context, team, game string) (*PublishResponse, error) {
	var resp PublishResponse
	body := PublishBody{Team: team, Game: game}
	if err := c.postJSON(ctx, c.baseURL+"/file/publish/math", body, &resp); err != nil {
		return nil, fmt.Errorf("publish math: %w", err)
	}
	return &resp, nil
}

func (c *Client) PublishFront(ctx context.Context, team, game string) (*PublishResponse, error) {
	var resp PublishResponse
	body := PublishBody{Team: team, Game: game}
	if err := c.postJSON(ctx, c.baseURL+"/file/publish/front", body, &resp); err != nil {
		return nil, fmt.Errorf("publish front: %w", err)
	}
	return &resp, nil
}

func (c *Client) Publish(ctx context.Context, team, game, kind string) (*PublishResult, error) {
	endpoint := fmt.Sprintf("%s/file/publish/%s", c.baseURL, kind)
	body := PublishBody{Team: team, Game: game}
	result := PublishResult{Version: -1}
	if err := c.postJSONNoTimeout(ctx, endpoint, body, &result); err != nil {
		return nil, fmt.Errorf("publish %s: %w", kind, err)
	}
	if result.IsError() {
		result.Version = 0
	} else if result.Version < 0 {
		return nil, fmt.Errorf("publish %s: Studio returned no version", kind)
	}
	return &result, nil
}

func (c *Client) UploadToS3(ctx context.Context, presignedURL string, body io.Reader, size int64, contentType string, onRead func(int64), onBodySent func()) error {
	return c.putReader(ctx, presignedURL, body, size, contentType, onRead, onBodySent)
}
