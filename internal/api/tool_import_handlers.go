package api

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/tool"
)

const maxToolPackageBytes = 10 << 20

func readToolPackageFile(c *gin.Context) (*tool.Package, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxToolPackageBytes)
	file, err := c.FormFile("file")
	if err != nil {
		return nil, &tool.ValidationError{Message: "请上传 tar.gz 工具包（字段名 file）"}
	}
	if file.Size > maxToolPackageBytes {
		return nil, &tool.ValidationError{Message: "工具包不能超过 10MB"}
	}
	f, err := file.Open()
	if err != nil {
		return nil, &tool.ValidationError{Message: "无法读取上传的工具包"}
	}
	defer f.Close()
	pkg, err := tool.ParsePackage(f)
	if err != nil {
		return nil, err
	}
	return pkg, nil
}

func resolveImportHosts(ctx context.Context, hosts *host.Service, refs []tool.HostRef) ([]string, []string, error) {
	ids := make([]string, 0, len(refs))
	warnings := []string{}
	seen := map[string]bool{}
	for _, ref := range refs {
		var found *host.Host
		id := strings.TrimSpace(ref.ID)
		name := strings.TrimSpace(ref.Name)
		if id != "" {
			h, err := hosts.Get(ctx, id)
			if err == nil {
				found = h
			} else if !errors.Is(err, host.ErrNotFound) {
				return nil, nil, fmt.Errorf("resolve import host: %w", err)
			}
		}
		if found == nil && name != "" {
			h, err := hosts.GetByName(ctx, name)
			if err == nil {
				found = h
			} else if !errors.Is(err, host.ErrNotFound) {
				return nil, nil, fmt.Errorf("resolve import host by name: %w", err)
			}
		}
		if found == nil {
			label := name
			if label == "" {
				label = id
			}
			warnings = append(warnings, fmt.Sprintf("默认主机 %q 不存在，已从导入配置中移除", label))
			continue
		}
		if !seen[found.ID] {
			seen[found.ID] = true
			ids = append(ids, found.ID)
		}
	}
	return ids, warnings, nil
}

func exportToolHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		detail, err := d.Tools.Get(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeToolError(c, err)
			return
		}
		hostNames := map[string]string{}
		for _, id := range detail.HostParam.DefaultHostIDs {
			if h, err := d.Hosts.Get(c.Request.Context(), id); err == nil {
				hostNames[id] = h.Name
			}
		}
		data, filename, err := tool.BuildPackage(*detail, hostNames, d.Version)
		if err != nil {
			writeToolError(c, err)
			return
		}
		u := currentUser(c)
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "tool.export",
			ResourceType: "tool", ResourceID: detail.ID, ResourceName: detail.Name,
			Summary: map[string]any{"version": detail.VersionNo},
		})
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		c.Data(http.StatusOK, "application/gzip", data)
	}
}

func previewToolImportHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		pkg, err := readToolPackageFile(c)
		if err != nil {
			writeToolError(c, err)
			return
		}
		hostIDs, warnings, err := resolveImportHosts(c.Request.Context(), d.Hosts, pkg.DefaultHosts)
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "解析默认主机失败", nil)
			return
		}
		preview, err := d.Tools.PreviewImport(c.Request.Context(), pkg, hostIDs, warnings)
		if err != nil {
			writeToolError(c, err)
			return
		}
		ok(c, preview)
	}
}

func importToolHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		pkg, err := readToolPackageFile(c)
		if err != nil {
			writeToolError(c, err)
			return
		}
		hostIDs, warnings, err := resolveImportHosts(c.Request.Context(), d.Hosts, pkg.DefaultHosts)
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "解析默认主机失败", nil)
			return
		}
		u := currentUser(c)
		detail, created, err := d.Tools.Import(c.Request.Context(), pkg, hostIDs, u.ID)
		if err != nil {
			writeToolError(c, err)
			return
		}
		action := "updated"
		if created {
			action = "created"
		}
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "tool.import",
			ResourceType: "tool", ResourceID: detail.ID, ResourceName: detail.Name,
			Summary: map[string]any{"action": action, "version": detail.VersionNo},
		})
		ok(c, gin.H{
			"action": action, "tool_id": detail.ID, "name": detail.Name,
			"version_no": detail.VersionNo, "warnings": warnings,
		})
	}
}
