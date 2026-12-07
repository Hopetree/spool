package tool

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	// PackageFormat identifies a Spool tool archive.
	PackageFormat = "spool-tool"
	// PackageFormatVersion is the supported metadata version.
	PackageFormatVersion = 1

	maxPackageMetadataBytes = 1 << 20
	maxPackageScriptBytes   = 1 << 20
)

var toolIDRe = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

// HostRef describes a default execution host in a portable package. The ID is
// preferred on import; the name is the fallback when the ID does not exist.
type HostRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Package is a parsed tool version archive.
type Package struct {
	FormatVersion int
	ExportedAt    string
	SpoolVersion  string

	ToolID      string
	Name        string
	Category    string
	Description string
	Enabled     bool

	VersionNo    int
	Type         string
	Interpreter  string
	Content      string
	TimeoutSec   int
	Sudo         bool
	ChangeNote   string
	ContentHash  string
	Params       []Param
	DefaultHosts []HostRef
}

type packageMetadata struct {
	Format        string `json:"format"`
	FormatVersion int    `json:"format_version"`
	ExportedAt    string `json:"exported_at"`
	SpoolVersion  string `json:"spool_version"`

	Tool struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Category    string `json:"category"`
		Description string `json:"description"`
		Enabled     bool   `json:"enabled"`
	} `json:"tool"`

	Version struct {
		VersionNo    int       `json:"version_no"`
		Type         string    `json:"type"`
		Interpreter  string    `json:"interpreter"`
		TimeoutSec   int       `json:"timeout_sec"`
		Sudo         bool      `json:"sudo"`
		ChangeNote   string    `json:"change_note"`
		ContentHash  string    `json:"content_hash"`
		ScriptFile   string    `json:"script_file"`
		Params       []Param   `json:"params"`
		DefaultHosts []HostRef `json:"default_hosts"`
	} `json:"version"`
}

func scriptFileName(toolType string) string {
	switch toolType {
	case "shell":
		return "script.sh"
	case "python":
		return "script.py"
	default:
		return ""
	}
}

func sanitizePackageName(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" {
		return "tool"
	}
	runes := []rune(out)
	if len(runes) > 60 {
		out = string(runes[:60])
	}
	return out
}

func writeTarEntry(tw *tar.Writer, name string, data []byte) error {
	header := &tar.Header{
		Name:     name,
		Mode:     0o644,
		Size:     int64(len(data)),
		ModTime:  time.Now(),
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

// BuildPackage serializes one tool version into a tar.gz archive. hostNames is
// used to add a human-readable fallback for default host references.
func BuildPackage(detail Detail, hostNames map[string]string, spoolVersion string) ([]byte, string, error) {
	scriptFile := scriptFileName(detail.Version.Type)
	if scriptFile == "" {
		return nil, "", invalid("工具类型不支持导出")
	}
	meta := packageMetadata{
		Format:        PackageFormat,
		FormatVersion: PackageFormatVersion,
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		SpoolVersion:  spoolVersion,
	}
	meta.Tool.ID = detail.ID
	meta.Tool.Name = detail.Name
	meta.Tool.Category = detail.Category
	meta.Tool.Description = detail.Description
	meta.Tool.Enabled = detail.Enabled
	meta.Version.VersionNo = detail.Version.VersionNo
	meta.Version.Type = detail.Version.Type
	meta.Version.Interpreter = detail.Version.Interpreter
	meta.Version.TimeoutSec = detail.Version.TimeoutSec
	meta.Version.Sudo = detail.Version.Sudo
	meta.Version.ChangeNote = detail.Version.ChangeNote
	meta.Version.ContentHash = detail.Version.ContentHash
	meta.Version.ScriptFile = scriptFile
	meta.Version.Params = detail.Version.Params
	meta.Version.DefaultHosts = make([]HostRef, 0, len(detail.HostParam.DefaultHostIDs))
	for _, id := range detail.HostParam.DefaultHostIDs {
		name := strings.TrimSpace(hostNames[id])
		if name == "" {
			name = id
		}
		meta.Version.DefaultHosts = append(meta.Version.DefaultHosts, HostRef{ID: id, Name: name})
	}

	metadata, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, "", fmt.Errorf("marshal package metadata: %w", err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := writeTarEntry(tw, "tool.json", metadata); err != nil {
		return nil, "", fmt.Errorf("write metadata: %w", err)
	}
	if err := writeTarEntry(tw, scriptFile, []byte(detail.Version.Content)); err != nil {
		return nil, "", fmt.Errorf("write script: %w", err)
	}
	if err := tw.Close(); err != nil {
		return nil, "", fmt.Errorf("close tar: %w", err)
	}
	if err := gz.Close(); err != nil {
		return nil, "", fmt.Errorf("close gzip: %w", err)
	}
	filename := fmt.Sprintf("%s-v%d.tar.gz", sanitizePackageName(detail.Name), detail.VersionNo)
	return buf.Bytes(), filename, nil
}

// ParsePackage validates and decodes a tar.gz tool archive.
func ParsePackage(r io.Reader) (*Package, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, invalid("不是有效的 tar.gz 工具包")
	}
	defer gz.Close()

	files := map[string][]byte{}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalid("读取工具包失败：" + err.Error())
		}
		name := header.Name
		if name != path.Base(name) || name == "." || name == ".." || strings.Contains(name, "\\") {
			return nil, invalid("工具包包含非法文件路径")
		}
		if header.Typeflag != tar.TypeReg {
			return nil, invalid("工具包只能包含普通文件")
		}
		if name != "tool.json" && name != "script.sh" && name != "script.py" {
			return nil, invalid("工具包包含未知文件：" + name)
		}
		if _, exists := files[name]; exists {
			return nil, invalid("工具包包含重复文件：" + name)
		}
		limit := int64(maxPackageMetadataBytes)
		if name != "tool.json" {
			limit = maxPackageScriptBytes
		}
		if header.Size > limit {
			return nil, invalid("工具包文件过大：" + name)
		}
		data, err := io.ReadAll(io.LimitReader(tr, limit+1))
		if err != nil {
			return nil, invalid("读取工具包文件失败：" + err.Error())
		}
		if int64(len(data)) > limit {
			return nil, invalid("工具包文件过大：" + name)
		}
		files[name] = data
	}

	metadataBytes, ok := files["tool.json"]
	if !ok {
		return nil, invalid("工具包缺少 tool.json")
	}
	var meta packageMetadata
	if err := json.Unmarshal(metadataBytes, &meta); err != nil {
		return nil, invalid("tool.json 格式不正确")
	}
	if meta.Format != PackageFormat || meta.FormatVersion != PackageFormatVersion {
		return nil, invalid("不支持的导入包格式")
	}
	if !toolIDRe.MatchString(meta.Tool.ID) {
		return nil, invalid("工具 ID 格式不正确")
	}
	scriptFile := scriptFileName(meta.Version.Type)
	if scriptFile == "" {
		return nil, invalid("工具类型必须是 shell 或 python")
	}
	if meta.Version.ScriptFile != scriptFile {
		return nil, invalid("脚本文件名与工具类型不匹配")
	}
	content, ok := files[scriptFile]
	if !ok {
		return nil, invalid("工具包缺少脚本文件 " + scriptFile)
	}
	sum := sha256.Sum256(content)
	hash := hex.EncodeToString(sum[:])
	if meta.Version.ContentHash == "" || !strings.EqualFold(hash, meta.Version.ContentHash) {
		return nil, invalid("脚本哈希与元数据不匹配")
	}
	if meta.Version.VersionNo < 1 {
		return nil, invalid("版本号必须大于 0")
	}
	if len(meta.Version.DefaultHosts) > 100 {
		return nil, invalid("默认主机不能超过 100 台")
	}
	return &Package{
		FormatVersion: meta.FormatVersion,
		ExportedAt:    meta.ExportedAt,
		SpoolVersion:  meta.SpoolVersion,
		ToolID:        meta.Tool.ID,
		Name:          meta.Tool.Name,
		Category:      meta.Tool.Category,
		Description:   meta.Tool.Description,
		Enabled:       meta.Tool.Enabled,
		VersionNo:     meta.Version.VersionNo,
		Type:          meta.Version.Type,
		Interpreter:   meta.Version.Interpreter,
		Content:       string(content),
		TimeoutSec:    meta.Version.TimeoutSec,
		Sudo:          meta.Version.Sudo,
		ChangeNote:    meta.Version.ChangeNote,
		ContentHash:   meta.Version.ContentHash,
		Params:        meta.Version.Params,
		DefaultHosts:  meta.Version.DefaultHosts,
	}, nil
}

func (p *Package) toInput(hostIDs []string) Input {
	return Input{
		Name: p.Name, Category: p.Category, Description: p.Description,
		Type: p.Type, Interpreter: p.Interpreter, Content: p.Content,
		Params: p.Params, HostParam: HostParam{DefaultHostIDs: hostIDs},
		TimeoutSec: p.TimeoutSec, Sudo: p.Sudo, ChangeNote: p.ChangeNote,
		VersionNo: p.VersionNo,
	}
}
