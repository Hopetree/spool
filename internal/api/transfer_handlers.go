package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/store"
	"github.com/Hopetree/spool/internal/transfer"
)

func writeTransferError(c *gin.Context, err error) {
	var ve *transfer.ValidationError
	switch {
	case errors.As(err, &ve):
		fail(c, http.StatusBadRequest, "validation_failed", ve.Message, nil)
	case errors.Is(err, transfer.ErrNotFound):
		fail(c, http.StatusNotFound, "not_found", "传输记录不存在", nil)
	default:
		slog.Error("transfer failed", "err", err)
		fail(c, http.StatusBadGateway, "transfer_failed", "传输失败，请稍后重试", nil)
	}
}

func uploadTransferHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		maxBytes := int64(d.Cfg.Transfer.MaxUploadMB) * 1024 * 1024
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+1024*1024)
		if err := c.Request.ParseMultipartForm(16 << 20); err != nil {
			fail(c, http.StatusBadRequest, "validation_failed", "文件过大或请求格式不正确", nil)
			return
		}
		files := c.Request.MultipartForm.File["file"]
		if len(files) == 0 {
			fail(c, http.StatusBadRequest, "validation_failed", "请选择要上传的文件", nil)
			return
		}
		header := files[0]
		hostIDs := []string{}
		_ = json.Unmarshal([]byte(c.PostForm("host_ids")), &hostIDs)
		remoteDir := c.PostForm("remote_dir")
		if remoteDir == "" {
			fail(c, http.StatusBadRequest, "validation_failed", "请填写远端目录", nil)
			return
		}

		src, err := header.Open()
		if err != nil {
			fail(c, http.StatusBadRequest, "validation_failed", "读取上传文件失败", nil)
			return
		}
		defer src.Close()
		tmpDir := filepath.Join(d.Cfg.DataDir, "tmp")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "创建临时目录失败", nil)
			return
		}
		tmpPath := filepath.Join(tmpDir, "transfer-"+store.NewULID()+".bin")
		dst, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "创建临时文件失败", nil)
			return
		}
		written, copyErr := io.Copy(dst, src)
		_ = dst.Close()
		if copyErr != nil {
			_ = os.Remove(tmpPath)
			fail(c, http.StatusBadRequest, "validation_failed", "文件过大或读取失败", nil)
			return
		}
		if written > maxBytes {
			_ = os.Remove(tmpPath)
			fail(c, http.StatusBadRequest, "validation_failed", fmt.Sprintf("文件超过上限（%d MB）", d.Cfg.Transfer.MaxUploadMB), nil)
			return
		}
		u := currentUser(c)
		createParents := c.PostForm("create_parents") != "false"
		tr, err := d.Transfers.CreateUpload(c.Request.Context(), transfer.UploadRequest{
			FilePath: tmpPath, FileName: header.Filename, Size: written, HostIDs: hostIDs,
			RemoteDir: remoteDir, RemoteName: c.PostForm("remote_name"), Mode: c.PostForm("mode"),
			Overwrite: c.PostForm("overwrite"), CreateParents: createParents, ActorID: u.ID,
		})
		if err != nil {
			_ = os.Remove(tmpPath)
			writeTransferError(c, err)
			return
		}
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "transfer.upload",
			ResourceType: "transfer", ResourceID: tr.ID, ResourceName: tr.FileName,
			Summary: map[string]any{"hosts": tr.TargetTotal, "remote_dir": remoteDir, "size": tr.SizeBytes},
		})
		c.JSON(http.StatusCreated, tr)
	}
}

func listTransfersHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		f := transfer.ListFilter{
			Keyword:   c.Query("keyword"),
			Direction: c.Query("direction"),
			Status:    c.Query("status"),
		}
		f.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
		f.PageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
		f.From, _ = strconv.ParseInt(c.Query("from"), 10, 64)
		f.To, _ = strconv.ParseInt(c.Query("to"), 10, 64)
		items, total, err := d.Transfers.List(c.Request.Context(), f)
		if err != nil {
			writeTransferError(c, err)
			return
		}
		if f.Page < 1 {
			f.Page = 1
		}
		if f.PageSize < 1 || f.PageSize > 100 {
			f.PageSize = 20
		}
		ok(c, pageResponse{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize})
	}
}

func getTransferHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		tr, targets, err := d.Transfers.Get(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeTransferError(c, err)
			return
		}
		ok(c, gin.H{"transfer": tr, "targets": targets})
	}
}

func cancelTransferHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := currentUser(c)
		if err := d.Transfers.Cancel(c.Request.Context(), c.Param("id")); err != nil {
			writeTransferError(c, err)
			return
		}
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "transfer.cancel",
			ResourceType: "transfer", ResourceID: c.Param("id"),
		})
		c.Status(http.StatusNoContent)
	}
}

func streamDownload(c *gin.Context, d Deps, dl *transfer.Download) {
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": dl.FileName}))
	c.Header("X-Spool-Transfer-ID", dl.TransferID)
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Length", strconv.FormatInt(dl.Size, 10))
	c.Status(http.StatusOK)

	buf := make([]byte, 32*1024)
	var written int64
	lastUpdate := time.Now()
	var copyErr error
	for {
		n, readErr := dl.Reader.Read(buf)
		if n > 0 {
			if _, writeErr := c.Writer.Write(buf[:n]); writeErr != nil {
				copyErr = writeErr
				break
			}
			written += int64(n)
			if time.Since(lastUpdate) > 400*time.Millisecond {
				dl.Progress(written)
				lastUpdate = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			copyErr = readErr
			break
		}
	}
	dl.Close(copyErr)
	u := currentUser(c)
	writeAudit(c, d, audit.Entry{
		ActorID: u.ID, ActorName: u.Username, Action: "transfer.download",
		ResourceType: "transfer", ResourceID: dl.TransferID, ResourceName: dl.FileName,
		Summary: map[string]any{"host_id": dl.HostID, "path": dl.RemotePath, "size": dl.Size, "ok": copyErr == nil},
	})
}

type prepareDownloadInput struct {
	HostID string `json:"host_id"`
	Path   string `json:"path"`
}

func prepareDownloadHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in prepareDownloadInput
		if err := c.ShouldBindJSON(&in); err != nil {
			fail(c, http.StatusBadRequest, "validation_failed", "请求格式不正确", nil)
			return
		}
		hostID := strings.TrimSpace(in.HostID)
		remotePath := strings.TrimSpace(in.Path)
		if hostID == "" || remotePath == "" {
			fail(c, http.StatusBadRequest, "validation_failed", "请提供主机和远端路径", nil)
			return
		}
		u := currentUser(c)
		tr, err := d.Transfers.PrepareDownload(c.Request.Context(), hostID, remotePath, u.ID)
		if err != nil {
			writeTransferError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"transfer":     tr,
			"download_url": "/api/v1/transfers/" + tr.ID + "/download",
		})
	}
}

func downloadPreparedTransferHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := currentUser(c)
		dl, err := d.Transfers.OpenPreparedDownload(c.Request.Context(), c.Param("id"), u.ID)
		if err != nil {
			writeTransferError(c, err)
			return
		}
		streamDownload(c, d, dl)
	}
}

func headPreparedTransferHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		tr, _, err := d.Transfers.Get(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeTransferError(c, err)
			return
		}
		u := currentUser(c)
		if tr.Direction != "download" || tr.CreatedBy != u.ID {
			fail(c, http.StatusNotFound, "not_found", "传输记录不存在", nil)
			return
		}
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": tr.FileName}))
		c.Header("X-Spool-Transfer-ID", tr.ID)
		c.Header("Content-Type", "application/octet-stream")
		c.Header("Content-Length", strconv.FormatInt(tr.SizeBytes, 10))
		c.Status(http.StatusOK)
	}
}

func downloadTransferHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		hostID := c.Query("host_id")
		remotePath := c.Query("path")
		if hostID == "" || remotePath == "" {
			fail(c, http.StatusBadRequest, "validation_failed", "请提供主机和远端路径", nil)
			return
		}
		u := currentUser(c)
		dl, err := d.Transfers.OpenDownload(c.Request.Context(), hostID, remotePath, u.ID)
		if err != nil {
			writeTransferError(c, err)
			return
		}
		streamDownload(c, d, dl)
	}
}
