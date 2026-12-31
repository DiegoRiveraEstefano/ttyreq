package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/dsl"
)

const reqExt = ".ttyreq"

// FileRepository implements domain.WorkspaceRepository on the local filesystem.
type FileRepository struct {
	rootDir string
}

// NewFileRepository creates a repository backed by rootDir.
func NewFileRepository(rootDir string) *FileRepository {
	return &FileRepository{rootDir: rootDir}
}

func (r *FileRepository) RootDir() string {
	return r.rootDir
}

func (r *FileRepository) workspaceFile() string {
	return filepath.Join(r.rootDir, WorkspaceFileName)
}

func (r *FileRepository) orgsDir() string {
	return filepath.Join(r.rootDir, "orgs")
}

func (r *FileRepository) orgDir(orgSlug string) (string, error) {
	if err := ValidateSlug(orgSlug); err != nil {
		return "", err
	}
	return filepath.Join(r.orgsDir(), orgSlug), nil
}

func (r *FileRepository) projDir(orgSlug, projSlug string) (string, error) {
	od, err := r.orgDir(orgSlug)
	if err != nil {
		return "", err
	}
	if err := ValidateSlug(projSlug); err != nil {
		return "", err
	}
	return filepath.Join(od, "projects", projSlug), nil
}

func (r *FileRepository) envFile(orgSlug, projSlug, envSlug string) (string, string, error) {
	pd, err := r.projDir(orgSlug, projSlug)
	if err != nil {
		return "", "", err
	}
	if err := ValidateSlug(envSlug); err != nil {
		return "", "", err
	}
	dir := filepath.Join(pd, "environments")
	return filepath.Join(dir, envSlug+reqExt), filepath.Join(dir, envSlug+".secret"+reqExt), nil
}

func (r *FileRepository) requestsDir(orgSlug, projSlug string) (string, error) {
	pd, err := r.projDir(orgSlug, projSlug)
	if err != nil {
		return "", err
	}
	return filepath.Join(pd, "requests"), nil
}

func (r *FileRepository) requestFile(orgSlug, projSlug, relID string) (string, string, string, error) {
	cleanRel, err := ValidateRelPath(relID)
	if err != nil || cleanRel == "" {
		return "", "", "", fmt.Errorf("%w: %q", domain.ErrInvalidPath, relID)
	}
	rd, err := r.requestsDir(orgSlug, projSlug)
	if err != nil {
		return "", "", "", err
	}
	folder := ""
	slug := cleanRel
	if idx := strings.LastIndexByte(cleanRel, '/'); idx >= 0 {
		folder = cleanRel[:idx]
		slug = cleanRel[idx+1:]
	}
	if err := ValidateSlug(slug); err != nil {
		return "", "", "", err
	}
	return filepath.Join(rd, filepath.FromSlash(cleanRel)+reqExt), folder, slug, nil
}

func (r *FileRepository) scriptsDir(scope, orgSlug, projSlug string) (string, error) {
	switch scope {
	case "org":
		od, err := r.orgDir(orgSlug)
		if err != nil {
			return "", err
		}
		return filepath.Join(od, "scripts"), nil
	case "project":
		pd, err := r.projDir(orgSlug, projSlug)
		if err != nil {
			return "", err
		}
		return filepath.Join(pd, "scripts"), nil
	default:
		return "", fmt.Errorf("%w: invalid script scope %q", domain.ErrValidation, scope)
	}
}

func (r *FileRepository) LoadWorkspace() (*domain.Workspace, error) {
	data, err := os.ReadFile(r.workspaceFile())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &domain.Workspace{
				RootDir: r.rootDir,
				Name:    filepath.Base(r.rootDir),
				Version: "1",
				Logging: domain.DefaultLoggingConfig(),
			}, nil
		}
		return nil, err
	}
	ws, err := dsl.ParseWorkspace(string(data))
	if err != nil {
		return nil, err
	}
	ws.RootDir = r.rootDir
	return ws, nil
}

func (r *FileRepository) SaveWorkspace(ws *domain.Workspace) error {
	if err := os.MkdirAll(r.rootDir, 0o755); err != nil {
		return err
	}
	ws.RootDir = r.rootDir
	return os.WriteFile(r.workspaceFile(), []byte(dsl.FormatWorkspace(ws)), 0o644)
}

func (r *FileRepository) ListOrganizations() ([]*domain.Organization, error) {
	entries, err := os.ReadDir(r.orgsDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []*domain.Organization
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		org, err := r.GetOrganization(entry.Name())
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			return nil, err
		}
		out = append(out, org)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (r *FileRepository) GetOrganization(slug string) (*domain.Organization, error) {
	od, err := r.orgDir(slug)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(od, "org.ttyreq"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: org %q", domain.ErrNotFound, slug)
		}
		return nil, err
	}
	org, err := dsl.ParseOrganization(string(data))
	if err != nil {
		return nil, err
	}
	org.Slug = slug
	if org.Name == "" {
		org.Name = slug
	}
	return org, nil
}

func (r *FileRepository) SaveOrganization(org *domain.Organization) error {
	if org.Slug == "" {
		org.Slug = Slugify(org.Name)
	}
	od, err := r.orgDir(org.Slug)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(od, "projects"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(od, "scripts"), 0o755); err != nil {
		return err
	}
	if org.Name == "" {
		org.Name = org.Slug
	}
	return os.WriteFile(filepath.Join(od, "org.ttyreq"), []byte(dsl.FormatOrganization(org)), 0o644)
}

func (r *FileRepository) DeleteOrganization(slug string) error {
	od, err := r.orgDir(slug)
	if err != nil {
		return err
	}
	if _, err := os.Stat(od); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: org %q", domain.ErrNotFound, slug)
	}
	return os.RemoveAll(od)
}

func (r *FileRepository) ListProjects(orgSlug string) ([]*domain.Project, error) {
	od, err := r.orgDir(orgSlug)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(od, "projects"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []*domain.Project
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		proj, err := r.GetProject(orgSlug, entry.Name())
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			return nil, err
		}
		out = append(out, proj)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (r *FileRepository) GetProject(orgSlug, projectSlug string) (*domain.Project, error) {
	pd, err := r.projDir(orgSlug, projectSlug)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(pd, "project.ttyreq"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: project %q/%q", domain.ErrNotFound, orgSlug, projectSlug)
		}
		return nil, err
	}
	proj, err := dsl.ParseProject(string(data))
	if err != nil {
		return nil, err
	}
	proj.OrgSlug = orgSlug
	proj.Slug = projectSlug
	if proj.Name == "" {
		proj.Name = projectSlug
	}
	return proj, nil
}

func (r *FileRepository) SaveProject(proj *domain.Project) error {
	if proj.Slug == "" {
		proj.Slug = Slugify(proj.Name)
	}
	pd, err := r.projDir(proj.OrgSlug, proj.Slug)
	if err != nil {
		return err
	}
	for _, sub := range []string{"environments", "requests", "scripts"} {
		if err := os.MkdirAll(filepath.Join(pd, sub), 0o755); err != nil {
			return err
		}
	}
	if proj.Name == "" {
		proj.Name = proj.Slug
	}
	return os.WriteFile(filepath.Join(pd, "project.ttyreq"), []byte(dsl.FormatProject(proj)), 0o644)
}

func (r *FileRepository) DeleteProject(orgSlug, projectSlug string) error {
	pd, err := r.projDir(orgSlug, projectSlug)
	if err != nil {
		return err
	}
	if _, err := os.Stat(pd); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: project %q/%q", domain.ErrNotFound, orgSlug, projectSlug)
	}
	return os.RemoveAll(pd)
}

func (r *FileRepository) ListEnvironments(orgSlug, projectSlug string) ([]*domain.Environment, error) {
	pd, err := r.projDir(orgSlug, projectSlug)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(pd, "environments"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []*domain.Environment
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, reqExt) || strings.HasSuffix(name, ".secret"+reqExt) {
			continue
		}
		slug := strings.TrimSuffix(name, reqExt)
		env, err := r.GetEnvironment(orgSlug, projectSlug, slug)
		if err != nil {
			return nil, err
		}
		out = append(out, env)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (r *FileRepository) GetEnvironment(orgSlug, projectSlug, envSlug string) (*domain.Environment, error) {
	mainPath, secretPath, err := r.envFile(orgSlug, projectSlug, envSlug)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(mainPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: env %q", domain.ErrNotFound, envSlug)
		}
		return nil, err
	}
	env, err := dsl.ParseEnvironment(string(data))
	if err != nil {
		return nil, err
	}
	env.OrgSlug = orgSlug
	env.ProjectSlug = projectSlug
	env.Slug = envSlug
	if env.Name == "" {
		env.Name = envSlug
	}

	secretVals := make(map[string]domain.KeyValue)
	if secData, err := os.ReadFile(secretPath); err == nil {
		parsedSecrets, parseErr := dsl.ParseSecrets(string(secData))
		if parseErr != nil {
			return nil, parseErr
		}
		for _, kv := range parsedSecrets {
			secretVals[kv.Key] = kv
		}
	}

	seen := make(map[string]bool)
	for _, k := range env.SecretKeys {
		seen[k] = true
		if kv, ok := secretVals[k]; ok {
			env.Variables = append(env.Variables, kv)
		} else {
			env.Variables = append(env.Variables, domain.KeyValue{
				Key:     k,
				Value:   "",
				Enabled: true,
				Secret:  true,
			})
		}
	}
	for k, kv := range secretVals {
		if !seen[k] {
			env.SecretKeys = append(env.SecretKeys, k)
			env.Variables = append(env.Variables, kv)
		}
	}
	return env, nil
}

func (r *FileRepository) SaveEnvironment(env *domain.Environment) error {
	if env.Slug == "" {
		env.Slug = Slugify(env.Name)
	}
	mainPath, secretPath, err := r.envFile(env.OrgSlug, env.ProjectSlug, env.Slug)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(mainPath), 0o755); err != nil {
		return err
	}
	if env.Name == "" {
		env.Name = env.Slug
	}

	var secrets []domain.KeyValue
	for _, kv := range env.Variables {
		if kv.Secret && kv.Key != "" {
			secrets = append(secrets, kv)
		}
	}

	if err := os.WriteFile(mainPath, []byte(dsl.FormatEnvironment(env)), 0o644); err != nil {
		return err
	}
	if len(secrets) > 0 {
		return os.WriteFile(secretPath, []byte(dsl.FormatSecrets(secrets)), 0o600)
	}
	// Remove stale secret file if no secrets remain.
	if err := os.Remove(secretPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (r *FileRepository) DeleteEnvironment(orgSlug, projectSlug, envSlug string) error {
	mainPath, secretPath, err := r.envFile(orgSlug, projectSlug, envSlug)
	if err != nil {
		return err
	}
	if err := os.Remove(mainPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: env %q", domain.ErrNotFound, envSlug)
		}
		return err
	}
	_ = os.Remove(secretPath)
	return nil
}

func (r *FileRepository) ListRequests(orgSlug, projectSlug string) ([]*domain.Request, error) {
	rd, err := r.requestsDir(orgSlug, projectSlug)
	if err != nil {
		return nil, err
	}
	var out []*domain.Request
	err = filepath.WalkDir(rd, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), reqExt) {
			return nil
		}
		rel, relErr := filepath.Rel(rd, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(strings.TrimSuffix(rel, reqExt))
		req, loadErr := r.GetRequest(orgSlug, projectSlug, rel)
		if loadErr != nil {
			return loadErr
		}
		out = append(out, req)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Folder != out[j].Folder {
			return out[i].Folder < out[j].Folder
		}
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return out[i].Slug < out[j].Slug
	})
	return out, nil
}

func (r *FileRepository) GetRequest(orgSlug, projectSlug, relID string) (*domain.Request, error) {
	fullPath, folder, slug, err := r.requestFile(orgSlug, projectSlug, relID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: request %q", domain.ErrNotFound, relID)
		}
		return nil, err
	}
	req, err := dsl.ParseRequest(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fullPath, err)
	}
	req.OrgSlug = orgSlug
	req.ProjectSlug = projectSlug
	req.Folder = folder
	req.Slug = slug
	req.FilePath = fullPath
	if req.Name == "" {
		req.Name = slug
	}
	return req, nil
}

func (r *FileRepository) SaveRequest(req *domain.Request) error {
	if req.Slug == "" {
		req.Slug = Slugify(req.Name)
	}
	cleanFolder, err := ValidateRelPath(req.Folder)
	if err != nil {
		return err
	}
	req.Folder = cleanFolder
	fullPath, _, _, err := r.requestFile(req.OrgSlug, req.ProjectSlug, req.RelID())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}
	req.FilePath = fullPath
	if req.Name == "" {
		req.Name = req.Slug
	}
	return os.WriteFile(fullPath, []byte(dsl.FormatRequest(req)), 0o644)
}

func (r *FileRepository) DeleteRequest(orgSlug, projectSlug, relID string) error {
	fullPath, _, _, err := r.requestFile(orgSlug, projectSlug, relID)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: request %q", domain.ErrNotFound, relID)
		}
		return err
	}
	rd, _ := r.requestsDir(orgSlug, projectSlug)
	cleanupEmptyDirs(filepath.Dir(fullPath), rd)
	return nil
}

func (r *FileRepository) CloneRequest(orgSlug, projectSlug, relID, newName string) (*domain.Request, error) {
	orig, err := r.GetRequest(orgSlug, projectSlug, relID)
	if err != nil {
		return nil, err
	}
	clone := orig.Clone()
	if strings.TrimSpace(newName) == "" {
		clone.Name = orig.Name + " (Copy)"
	} else {
		clone.Name = strings.TrimSpace(newName)
	}

	baseSlug := Slugify(orig.Slug + "-copy")
	if strings.TrimSpace(newName) != "" {
		baseSlug = Slugify(newName)
	}
	candidate := baseSlug
	for i := 2; ; i++ {
		testRel := candidate
		if clone.Folder != "" {
			testRel = clone.Folder + "/" + candidate
		}
		fullPath, _, _, err := r.requestFile(orgSlug, projectSlug, testRel)
		if err != nil {
			return nil, err
		}
		if _, statErr := os.Stat(fullPath); errors.Is(statErr, os.ErrNotExist) {
			clone.Slug = candidate
			break
		}
		candidate = fmt.Sprintf("%s-%d", baseSlug, i)
	}
	if err := r.SaveRequest(clone); err != nil {
		return nil, err
	}
	return clone, nil
}

func (r *FileRepository) MoveRequest(srcOrg, srcProject, relID, dstOrg, dstProject, dstFolder, newSlug string) (*domain.Request, error) {
	srcPath, _, srcSlug, err := r.requestFile(srcOrg, srcProject, relID)
	if err != nil {
		return nil, err
	}
	req, err := r.GetRequest(srcOrg, srcProject, relID)
	if err != nil {
		return nil, err
	}
	cleanFolder, err := ValidateRelPath(dstFolder)
	if err != nil {
		return nil, err
	}
	targetSlug := strings.TrimSpace(newSlug)
	if targetSlug == "" {
		targetSlug = srcSlug
	} else {
		targetSlug = Slugify(targetSlug)
	}
	if err := ValidateSlug(targetSlug); err != nil {
		return nil, err
	}

	dstRel := targetSlug
	if cleanFolder != "" {
		dstRel = cleanFolder + "/" + targetSlug
	}
	dstPath, _, _, err := r.requestFile(dstOrg, dstProject, dstRel)
	if err != nil {
		return nil, err
	}
	if srcPath == dstPath {
		return req, nil
	}
	if _, statErr := os.Stat(dstPath); statErr == nil {
		return nil, fmt.Errorf("%w: destination request %q already exists", domain.ErrAlreadyExists, dstRel)
	}

	req.OrgSlug = dstOrg
	req.ProjectSlug = dstProject
	req.Folder = cleanFolder
	req.Slug = targetSlug
	req.FilePath = dstPath

	if err := r.SaveRequest(req); err != nil {
		return nil, err
	}
	if err := os.Remove(srcPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	srcReqDir, _ := r.requestsDir(srcOrg, srcProject)
	cleanupEmptyDirs(filepath.Dir(srcPath), srcReqDir)
	return req, nil
}

func (r *FileRepository) ListScripts(scope, orgSlug, projSlug string) ([]*domain.ScriptFile, error) {
	dir, err := r.scriptsDir(scope, orgSlug, projSlug)
	if err != nil {
		return nil, err
	}
	var out []*domain.ScriptFile
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".lua") {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		out = append(out, &domain.ScriptFile{
			Scope:       scope,
			OrgSlug:     orgSlug,
			ProjectSlug: projSlug,
			Name:        strings.TrimSuffix(d.Name(), ".lua"),
			RelPath:     "scripts/" + filepath.ToSlash(rel),
			Content:     string(data),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

func (r *FileRepository) GetScript(scope, orgSlug, projSlug, relPath string) (*domain.ScriptFile, error) {
	fullPath, normalized, err := r.resolveScriptPath(scope, orgSlug, projSlug, relPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: script %q", domain.ErrNotFound, relPath)
		}
		return nil, err
	}
	return &domain.ScriptFile{
		Scope:       scope,
		OrgSlug:     orgSlug,
		ProjectSlug: projSlug,
		Name:        strings.TrimSuffix(filepath.Base(fullPath), ".lua"),
		RelPath:     normalized,
		Content:     string(data),
	}, nil
}

func (r *FileRepository) SaveScript(script *domain.ScriptFile) error {
	rel := script.RelPath
	if rel == "" {
		rel = "scripts/" + Slugify(script.Name) + ".lua"
	}
	fullPath, normalized, err := r.resolveScriptPath(script.Scope, script.OrgSlug, script.ProjectSlug, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}
	script.RelPath = normalized
	if script.Name == "" {
		script.Name = strings.TrimSuffix(filepath.Base(fullPath), ".lua")
	}
	return os.WriteFile(fullPath, []byte(script.Content), 0o644)
}

func (r *FileRepository) DeleteScript(scope, orgSlug, projSlug, relPath string) error {
	fullPath, _, err := r.resolveScriptPath(scope, orgSlug, projSlug, relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: script %q", domain.ErrNotFound, relPath)
		}
		return err
	}
	return nil
}

func (r *FileRepository) resolveScriptPath(scope, orgSlug, projSlug, relPath string) (fullPath, normalized string, err error) {
	clean, err := ValidateRelPath(relPath)
	if err != nil || clean == "" {
		return "", "", fmt.Errorf("%w: %q", domain.ErrInvalidPath, relPath)
	}
	baseDir, err := r.scriptsDir(scope, orgSlug, projSlug)
	if err != nil {
		return "", "", err
	}
	parent := filepath.Dir(baseDir) // org or project root
	if !strings.HasPrefix(clean, "scripts/") {
		clean = "scripts/" + clean
	}
	if !strings.HasSuffix(clean, ".lua") {
		clean += ".lua"
	}
	return filepath.Join(parent, filepath.FromSlash(clean)), clean, nil
}

func cleanupEmptyDirs(dir, stopAt string) {
	cleanStop := filepath.Clean(stopAt)
	for {
		cleanDir := filepath.Clean(dir)
		if cleanDir == cleanStop || len(cleanDir) <= len(cleanStop) {
			return
		}
		entries, err := os.ReadDir(cleanDir)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(cleanDir); err != nil {
			return
		}
		dir = filepath.Dir(cleanDir)
	}
}
