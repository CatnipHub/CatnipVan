package qq

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

const (
	qqFileImage = 1
	qqFileVideo = 2
	qqFileVoice = 3
	qqFileOther = 4

	qqUploadHardLimit   = 200 * 1024 * 1024
	qqUploadChunkThresh = 5 * 1024 * 1024
	qqMd5TenMB          = 10002432
)

func qqFileTypeFromSeg(segType string) int {
	switch segType {
	case "video":
		return qqFileVideo
	case "record", "audio":
		return qqFileVoice
	case "file":
		return qqFileOther
	default:
		return qqFileImage
	}
}

func qqSegTypeFromFileType(code int) string {
	switch code {
	case qqFileVideo:
		return "video"
	case qqFileVoice:
		return "record"
	case qqFileOther:
		return "file"
	default:
		return "image"
	}
}

func mediaSource(seg *message.Segment) string {
	if seg == nil {
		return ""
	}
	for _, k := range []string{"url", "file", "path"} {
		if v, ok := seg.Data[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func mediaPlaceholder(typ string) string {
	switch typ {
	case "image":
		return "[图片]"
	case "video":
		return "[视频]"
	case "record", "audio":
		return "[语音]"
	default:
		return "[文件]"
	}
}

func findMediaSeg(chain message.Chain) *message.Segment {
	for i := range chain {
		switch chain[i].Type {
		case "image", "video", "record", "audio", "file":
			return &chain[i]
		}
	}
	return nil
}

func uploadSourceFromParams(params map[string]any) string {
	if s := paramStr(params, "url", "file", "path"); s != "" {
		return s
	}
	return ""
}

func (a *Adapter) uploadMediaAPI(ctx context.Context, targetType, openid, source, segType string, params map[string]any) (any, error) {
	if openid == "" {
		return nil, fmt.Errorf("qq: upload missing target openid")
	}
	if targetType != "group" && targetType != "c2c" {
		return nil, fmt.Errorf("qq: upload unsupported target %s", targetType)
	}
	if ft, ok := params["file_type"].(float64); ok {
		segType = qqSegTypeFromFileType(int(ft))
	} else if ft, ok := params["file_type"].(int); ok {
		segType = qqSegTypeFromFileType(ft)
	}
	fileInfo, err := a.uploadMedia(ctx, targetType, openid, source, segType, params)
	if err != nil {
		return nil, err
	}
	if fileInfo == "" {
		return nil, fmt.Errorf("qq: upload returned empty file_info")
	}
	return map[string]any{"file_info": fileInfo}, nil
}

func (a *Adapter) uploadMedia(ctx context.Context, targetType, targetOpenid, source, segType string, extra map[string]any) (string, error) {
	if targetType != "group" && targetType != "c2c" {
		return "", fmt.Errorf("qq: media upload only for group/c2c")
	}
	var endpoint string
	if targetType == "group" {
		endpoint = "/v2/groups/" + encPath(targetOpenid) + "/files"
	} else {
		endpoint = "/v2/users/" + encPath(targetOpenid) + "/files"
	}
	fileType := qqFileTypeFromSeg(segType)
	fileName := paramStr(extra, "file_name", "name")
	if fileName == "" {
		fileName = "file"
	}

	var localPath string
	var tempPath string
	defer func() {
		if tempPath != "" {
			_ = os.Remove(tempPath)
		}
	}()

	if raw, ok := extra["file_data"]; ok && raw != nil {
		data, err := bytesFromAny(raw)
		if err != nil {
			return "", err
		}
		if len(data) == 0 {
			return "", fmt.Errorf("qq: empty file_data")
		}
		if len(data) > qqUploadHardLimit {
			return "", fmt.Errorf("qq: file exceeds 200MB limit")
		}
		if fileName == "file" {
			fileName = "upload.bin"
		}
		if len(data) > qqUploadChunkThresh {
			f, err := os.CreateTemp("", "catnipvan-qq-*")
			if err != nil {
				return "", err
			}
			tempPath = f.Name()
			if _, err := f.Write(data); err != nil {
				f.Close()
				return "", err
			}
			f.Close()
			return a.uploadChunked(ctx, targetType, targetOpenid, tempPath, fileName, fileType, int64(len(data)))
		}
		return a.uploadSmall(ctx, endpoint, fileType, fileName, data, "")
	}

	if source == "" {
		return "", fmt.Errorf("qq: upload missing url/file/file_data")
	}
	if strings.HasPrefix(source, "base64://") {
		data, err := base64.StdEncoding.DecodeString(source[len("base64://"):])
		if err != nil {
			return "", fmt.Errorf("qq: invalid base64 media: %w", err)
		}
		return a.uploadMedia(ctx, targetType, targetOpenid, "", segType, map[string]any{
			"file_data": data, "file_name": fileName,
		})
	}

	if st, err := os.Stat(source); err == nil && !st.IsDir() {
		localPath = source
		fileName = filepath.Base(source)
		if st.Size() > qqUploadHardLimit {
			return "", fmt.Errorf("qq: file exceeds 200MB limit")
		}
		if st.Size() > qqUploadChunkThresh {
			return a.uploadChunked(ctx, targetType, targetOpenid, localPath, fileName, fileType, st.Size())
		}
		data, err := os.ReadFile(localPath)
		if err != nil {
			return "", err
		}
		return a.uploadSmall(ctx, endpoint, fileType, fileName, data, source)
	}

	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		if u, err := url.Parse(source); err == nil && u.Path != "" {
			if base := path.Base(u.Path); base != "" && base != "/" {
				fileName = base
			}
		}
		dl, err := a.downloadRemoteMedia(ctx, source)
		if err != nil {
			return a.uploadSmall(ctx, endpoint, fileType, fileName, nil, source)
		}
		tempPath = dl.path
		if dl.size > qqUploadChunkThresh {
			return a.uploadChunked(ctx, targetType, targetOpenid, dl.path, dl.fileName, fileType, dl.size)
		}
		data, err := os.ReadFile(dl.path)
		if err != nil {
			return "", err
		}
		return a.uploadSmall(ctx, endpoint, fileType, dl.fileName, data, source)
	}

	return "", fmt.Errorf("qq: unsupported media source")
}

func (a *Adapter) uploadSmall(ctx context.Context, endpoint string, fileType int, fileName string, data []byte, urlFallback string) (string, error) {
	body := map[string]any{
		"file_type":     fileType,
		"srv_send_msg":  false,
		"file_name":     fileName,
	}
	if len(data) > 0 {
		body["file_data"] = base64.StdEncoding.EncodeToString(data)
	} else if urlFallback != "" {
		body["url"] = urlFallback
	} else {
		return "", fmt.Errorf("qq: no upload payload")
	}
	out, err := a.openapi(ctx, http.MethodPost, endpoint, body)
	if err != nil && len(data) > 0 && urlFallback != "" {
		out, err = a.openapi(ctx, http.MethodPost, endpoint, map[string]any{
			"file_type": fileType, "srv_send_msg": false, "file_name": fileName, "url": urlFallback,
		})
	}
	if err != nil {
		return "", err
	}
	fi, _ := out["file_info"].(string)
	if fi == "" {
		return "", fmt.Errorf("qq: upload missing file_info in response")
	}
	return fi, nil
}

type downloadedMedia struct {
	path     string
	size     int64
	fileName string
}

func (a *Adapter) downloadRemoteMedia(ctx context.Context, rawURL string) (*downloadedMedia, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CatnipVan/1.0")
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("http %d", res.StatusCode)
	}
	f, err := os.CreateTemp("", "catnipvan-qq-*")
	if err != nil {
		return nil, err
	}
	tmp := f.Name()
	var n int64
	buf := make([]byte, 64*1024)
	for {
		nr, er := res.Body.Read(buf)
		if nr > 0 {
			n += int64(nr)
			if n > qqUploadHardLimit {
				f.Close()
				os.Remove(tmp)
				return nil, fmt.Errorf("media exceeds 200MB")
			}
			if _, ew := f.Write(buf[:nr]); ew != nil {
				f.Close()
				os.Remove(tmp)
				return nil, ew
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			f.Close()
			os.Remove(tmp)
			return nil, er
		}
	}
	f.Close()
	if n == 0 {
		os.Remove(tmp)
		return nil, fmt.Errorf("empty download")
	}
	name := filepath.Base(rawURL)
	if q := strings.Index(name, "?"); q >= 0 {
		name = name[:q]
	}
	if name == "" || name == "." {
		name = "file"
	}
	return &downloadedMedia{path: tmp, size: n, fileName: name}, nil
}

func (a *Adapter) uploadChunked(ctx context.Context, targetType, targetOpenid, filePath, fileName string, fileType int, fileSize int64) (string, error) {
	scope := "groups"
	if targetType == "c2c" {
		scope = "users"
	}
	preparePath := fmt.Sprintf("/v2/%s/%s/upload_prepare", scope, encPath(targetOpenid))
	partFinishPath := fmt.Sprintf("/v2/%s/%s/upload_part_finish", scope, encPath(targetOpenid))
	completePath := fmt.Sprintf("/v2/%s/%s/files", scope, encPath(targetOpenid))

	md5Hex, sha1Hex, md5TenHex, err := fileHashes(filePath, fileSize)
	if err != nil {
		return "", err
	}
	prepare, err := a.openapi(ctx, http.MethodPost, preparePath, map[string]any{
		"file_type": fileType,
		"file_name": fileName,
		"file_size": fileSize,
		"md5":       md5Hex,
		"sha1":      sha1Hex,
		"md5_10m":   md5TenHex,
	})
	if err != nil {
		return "", err
	}
	uploadID := fmt.Sprint(prepare["upload_id"])
	blockSizeF, _ := prepare["block_size"].(float64)
	blockSize := int(blockSizeF)
	partsRaw, _ := prepare["parts"].([]any)
	if uploadID == "" || blockSize <= 0 || len(partsRaw) == 0 {
		return "", fmt.Errorf("qq: invalid upload_prepare response")
	}

	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	client := &http.Client{Timeout: 120 * time.Second}
	for _, item := range partsRaw {
		part, ok := item.(map[string]any)
		if !ok {
			return "", fmt.Errorf("qq: bad upload part")
		}
		idxF, _ := part["index"].(float64)
		idx := int(idxF)
		presigned, _ := part["presigned_url"].(string)
		if presigned == "" || idx <= 0 {
			return "", fmt.Errorf("qq: bad presigned_url")
		}
		offset := int64(idx-1) * int64(blockSize)
		length := int64(blockSize)
		if offset+length > fileSize {
			length = fileSize - offset
		}
		buf := make([]byte, length)
		if _, err := f.ReadAt(buf, offset); err != nil {
			return "", err
		}
		partMD5 := md5.Sum(buf)
		putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, presigned, bytes.NewReader(buf))
		if err != nil {
			return "", err
		}
		putReq.ContentLength = length
		putRes, err := client.Do(putReq)
		if err != nil {
			return "", err
		}
		putRes.Body.Close()
		if putRes.StatusCode < 200 || putRes.StatusCode >= 300 {
			return "", fmt.Errorf("qq: upload part http %d", putRes.StatusCode)
		}
		_, err = a.openapi(ctx, http.MethodPost, partFinishPath, map[string]any{
			"upload_id":   uploadID,
			"part_index":  idx,
			"block_size":  length,
			"md5":         hex.EncodeToString(partMD5[:]),
		})
		if err != nil {
			return "", err
		}
	}
	out, err := a.openapi(ctx, http.MethodPost, completePath, map[string]any{"upload_id": uploadID})
	if err != nil {
		return "", err
	}
	fi, _ := out["file_info"].(string)
	if fi == "" {
		return "", fmt.Errorf("qq: chunked upload missing file_info")
	}
	return fi, nil
}

func fileHashes(filePath string, size int64) (md5Hex, sha1Hex, md5TenHex string, err error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", "", "", err
	}
	defer f.Close()
	hMD5 := md5.New()
	hSHA1 := sha1.New()
	hTen := md5.New()
	var consumed int64
	buf := make([]byte, 64*1024)
	needTen := size > qqMd5TenMB
	for {
		n, er := f.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			hMD5.Write(chunk)
			hSHA1.Write(chunk)
			if needTen {
				remain := qqMd5TenMB - consumed
				if remain > 0 {
					if int64(n) <= remain {
						hTen.Write(chunk)
					} else {
						hTen.Write(chunk[:remain])
					}
				}
			}
			consumed += int64(n)
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return "", "", "", er
		}
	}
	md5Hex = hex.EncodeToString(hMD5.Sum(nil))
	sha1Hex = hex.EncodeToString(hSHA1.Sum(nil))
	if needTen {
		md5TenHex = hex.EncodeToString(hTen.Sum(nil))
	} else {
		md5TenHex = md5Hex
	}
	return md5Hex, sha1Hex, md5TenHex, nil
}

func bytesFromAny(v any) ([]byte, error) {
	switch t := v.(type) {
	case []byte:
		return t, nil
	case string:
		if strings.HasPrefix(t, "base64://") {
			return base64.StdEncoding.DecodeString(t[len("base64://"):])
		}
		if b, err := base64.StdEncoding.DecodeString(t); err == nil {
			return b, nil
		}
		return []byte(t), nil
	default:
		return nil, fmt.Errorf("qq: unsupported file_data type %T", v)
	}
}