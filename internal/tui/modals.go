package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalHelp
	modalOrgs
	modalProjects
	modalEnvs
	modalMiddlewares
	modalNewRequest
	modalCloneRequest
	modalMoveRequest
	modalRenameRequest
	modalConfirmDelete
)

type modalState struct {
	kind       modalKind
	cursor     int
	mode       string // "" | "create" | "vars" | "edit_script" | "auth"
	inputs     []textinput.Model
	fieldIdx   int
	kv         kvEditor
	scriptArea textarea.Model

	orgs     []*domain.Organization
	projects []*domain.Project
	envs     []*domain.Environment
	mwScope  string // "org" | "project"
	mwItems  []domain.MiddlewareRef
	mwTarget *domain.MiddlewareRef
	errMsg   string
}

func newModalState() modalState {
	inputs := make([]textinput.Model, 4)
	for i := range inputs {
		ti := textinput.New()
		ti.SetStyles(textinput.DefaultDarkStyles())
		ti.SetWidth(42)
		inputs[i] = ti
	}
	sa := textarea.New()
	sa.SetStyles(textarea.DefaultDarkStyles())
	sa.ShowLineNumbers = true
	return modalState{
		inputs:     inputs,
		kv:         newKVEditor(true, "No variables yet. Press 'a' to add."),
		scriptArea: sa,
		mwScope:    "org",
	}
}

func (m *modalState) resetInputs(placeholders ...string) {
	for i := range m.inputs {
		m.inputs[i].SetValue("")
		m.inputs[i].Blur()
		if i < len(placeholders) {
			m.inputs[i].Placeholder = placeholders[i]
		} else {
			m.inputs[i].Placeholder = ""
		}
	}
	m.fieldIdx = 0
	m.errMsg = ""
}

func (m *modalState) close() {
	m.kind = modalNone
	m.mode = ""
	m.errMsg = ""
	m.scriptArea.Blur()
	for i := range m.inputs {
		m.inputs[i].Blur()
	}
}

func defaultMiddlewareTemplate(name, scope string) string {
	return fmt.Sprintf(`-- %s-scoped Lua middleware: %s
-- Supports:
--   function intercept(req, next)  (recommended Axios-style interceptor)
--   function on_request(req, ctx)
--   function on_response(req, res, ctx)
function intercept(req, next)
  req.set_header("X-MW-%s", "active")
  log("running middleware %s")
  local res = next(req)
  return res
end
`, scope, name, name, name)
}

func (a *App) openHelpModal() {
	a.modal.kind = modalHelp
	a.modal.mode = ""
	a.modal.errMsg = ""
}

func (a *App) openOrgsModal() {
	a.modal.kind = modalOrgs
	a.modal.mode = ""
	a.modal.cursor = 0
	orgs, _ := a.wsSvc.ListOrganizations()
	a.modal.orgs = orgs
	for i, o := range orgs {
		if o.Slug == a.ws.ActiveOrg {
			a.modal.cursor = i
		}
	}
	a.modal.errMsg = ""
}

func (a *App) openProjectsModal() {
	a.modal.kind = modalProjects
	a.modal.mode = ""
	a.modal.cursor = 0
	projs, _ := a.wsSvc.ListProjects(a.ws.ActiveOrg)
	a.modal.projects = projs
	for i, p := range projs {
		if p.Slug == a.ws.ActiveProject {
			a.modal.cursor = i
		}
	}
	a.modal.errMsg = ""
}

func (a *App) openEnvsModal() {
	a.modal.kind = modalEnvs
	a.modal.mode = ""
	a.modal.cursor = 0
	envs, _ := a.wsSvc.ListEnvironments(a.ws.ActiveOrg, a.ws.ActiveProject)
	a.modal.envs = envs
	for i, e := range envs {
		if e.Slug == a.ws.ActiveEnv {
			a.modal.cursor = i
		}
	}
	a.modal.errMsg = ""
}

func (a *App) openMiddlewaresModal() {
	a.modal.kind = modalMiddlewares
	a.modal.mode = ""
	a.modal.cursor = 0
	a.reloadModalMiddlewares()
	a.modal.errMsg = ""
}

func (a *App) reloadModalMiddlewares() {
	if a.modal.mwScope == "project" && a.ws.ActiveProject != "" {
		if p, err := a.wsSvc.GetProject(a.ws.ActiveOrg, a.ws.ActiveProject); err == nil {
			a.modal.mwItems = append([]domain.MiddlewareRef(nil), p.Middlewares...)
			return
		}
	} else if a.ws.ActiveOrg != "" {
		if o, err := a.wsSvc.GetOrganization(a.ws.ActiveOrg); err == nil {
			a.modal.mwItems = append([]domain.MiddlewareRef(nil), o.Middlewares...)
			return
		}
	}
	a.modal.mwItems = nil
}

func (a *App) openNewRequestModal() tea.Cmd {
	a.modal.kind = modalNewRequest
	a.modal.mode = "create"
	a.modal.resetInputs("Request Name", "folder (optional)", "https://httpbin.org/get")
	a.modal.inputs[2].SetValue("{{base_url}}/")
	return a.modal.inputs[0].Focus()
}

func (a *App) openCloneRequestModal() tea.Cmd {
	sel := a.sidebar.SelectedRequest()
	if sel == nil {
		return nil
	}
	a.modal.kind = modalCloneRequest
	a.modal.mode = "create"
	a.modal.resetInputs("New name (blank for Copy)")
	a.modal.inputs[0].SetValue(sel.Name + " (Copy)")
	return a.modal.inputs[0].Focus()
}

func (a *App) openMoveRequestModal() tea.Cmd {
	sel := a.sidebar.SelectedRequest()
	if sel == nil {
		return nil
	}
	a.modal.kind = modalMoveRequest
	a.modal.mode = "create"
	a.modal.resetInputs("Target Org slug", "Target Project slug", "Target Folder", "New slug (optional)")
	a.modal.inputs[0].SetValue(sel.OrgSlug)
	a.modal.inputs[1].SetValue(sel.ProjectSlug)
	a.modal.inputs[2].SetValue(sel.Folder)
	a.modal.inputs[3].SetValue(sel.Slug)
	return a.modal.inputs[0].Focus()
}

func (a *App) openRenameRequestModal() tea.Cmd {
	sel := a.sidebar.SelectedRequest()
	if sel == nil {
		return nil
	}
	a.modal.kind = modalRenameRequest
	a.modal.mode = "create"
	a.modal.resetInputs("New Request Name")
	a.modal.inputs[0].SetValue(sel.Name)
	return a.modal.inputs[0].Focus()
}

func (a *App) openConfirmDeleteModal() {
	if a.sidebar.SelectedRequest() == nil {
		return
	}
	a.modal.kind = modalConfirmDelete
	a.modal.mode = ""
	a.modal.errMsg = ""
}

func (a *App) updateModal(msg tea.Msg) tea.Cmd {
	m := &a.modal

	// Special script textarea editor inside middleware modal.
	if m.kind == modalMiddlewares && m.mode == "edit_script" {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc":
				m.mode = ""
				m.scriptArea.Blur()
				return nil
			case "ctrl+s":
				if m.mwTarget != nil {
					sf := &domain.ScriptFile{
						Scope:       m.mwScope,
						OrgSlug:     a.ws.ActiveOrg,
						ProjectSlug: a.ws.ActiveProject,
						Name:        m.mwTarget.Name,
						RelPath:     m.mwTarget.ScriptPath,
						Content:     m.scriptArea.Value(),
					}
					if err := a.wsSvc.SaveScript(sf); err != nil {
						m.errMsg = err.Error()
						return nil
					}
					m.mode = ""
					m.scriptArea.Blur()
					return a.showToast("Saved middleware "+m.mwTarget.Name, false)
				}
				return nil
			}
		}
		var cmd tea.Cmd
		m.scriptArea, cmd = m.scriptArea.Update(msg)
		return cmd
	}

	// Variable editor mode inside org/project/env modals.
	if m.mode == "vars" {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "esc" && !m.kv.IsEditing() {
			a.saveModalVars()
			m.mode = ""
			return nil
		}
		cmd := m.kv.Update(msg)
		if m.kv.TakeChanged() {
			a.saveModalVars()
		}
		return cmd
	}

	// Create/form input mode.
	if m.mode == "create" {
		fieldCount := a.modalFieldCount()
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc":
				if m.kind == modalNewRequest || m.kind == modalCloneRequest || m.kind == modalMoveRequest || m.kind == modalRenameRequest {
					m.close()
				} else {
					m.mode = ""
				}
				return nil
			case "tab", "down":
				if fieldCount > 1 {
					m.inputs[m.fieldIdx].Blur()
					m.fieldIdx = (m.fieldIdx + 1) % fieldCount
					return m.inputs[m.fieldIdx].Focus()
				}
			case "shift+tab", "up":
				if fieldCount > 1 {
					m.inputs[m.fieldIdx].Blur()
					m.fieldIdx = (m.fieldIdx - 1 + fieldCount) % fieldCount
					return m.inputs[m.fieldIdx].Focus()
				}
			case "enter":
				return a.submitModalCreate()
			}
		}
		var cmd tea.Cmd
		m.inputs[m.fieldIdx], cmd = m.inputs[m.fieldIdx].Update(msg)
		return cmd
	}

	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	if km.String() == "esc" || (m.kind == modalHelp && km.String() == "?") {
		m.close()
		return nil
	}

	switch m.kind {
	case modalOrgs:
		switch km.String() {
		case "j", "down":
			if m.cursor < len(m.orgs)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}
		case "enter":
			if len(m.orgs) > 0 {
				a.ws.ActiveOrg = m.orgs[m.cursor].Slug
				a.syncAfterOrgChange()
				m.close()
				return a.showToast("Switched org: "+a.ws.ActiveOrg, false)
			}
		case "n":
			m.mode = "create"
			m.resetInputs("Organization Name", "Description (optional)")
			return m.inputs[0].Focus()
		case "v":
			if len(m.orgs) > 0 {
				m.mode = "vars"
				m.kv.allowSecret = false
				m.kv.maskSecrets = false
				m.kv.SetItems(m.orgs[m.cursor].Variables)
			}
		case "d":
			if len(m.orgs) > 1 {
				slug := m.orgs[m.cursor].Slug
				if err := a.wsSvc.DeleteOrganization(slug); err != nil {
					m.errMsg = err.Error()
					return nil
				}
				a.openOrgsModal()
				if a.ws.ActiveOrg == slug && len(m.orgs) > 0 {
					a.ws.ActiveOrg = m.orgs[0].Slug
					a.syncAfterOrgChange()
				}
			} else {
				m.errMsg = "Cannot delete the last organization."
			}
		}

	case modalProjects:
		switch km.String() {
		case "j", "down":
			if m.cursor < len(m.projects)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}
		case "enter":
			if len(m.projects) > 0 {
				a.ws.ActiveProject = m.projects[m.cursor].Slug
				a.syncAfterProjectChange()
				m.close()
				return a.showToast("Switched project: "+a.ws.ActiveProject, false)
			}
		case "n":
			m.mode = "create"
			m.resetInputs("Project Name", "Description (optional)")
			return m.inputs[0].Focus()
		case "v":
			if len(m.projects) > 0 {
				m.mode = "vars"
				m.kv.allowSecret = false
				m.kv.maskSecrets = false
				m.kv.SetItems(m.projects[m.cursor].Variables)
			}
		case "h":
			if len(m.projects) > 0 {
				m.mode = "vars"
				m.kv.allowSecret = false
				m.kv.maskSecrets = false
				m.kv.SetItems(m.projects[m.cursor].DefaultHeaders)
				m.errMsg = "Editing default project headers"
			}
		case "d":
			if len(m.projects) > 0 {
				slug := m.projects[m.cursor].Slug
				if err := a.wsSvc.DeleteProject(a.ws.ActiveOrg, slug); err != nil {
					m.errMsg = err.Error()
					return nil
				}
				a.openProjectsModal()
				if a.ws.ActiveProject == slug {
					if len(m.projects) > 0 {
						a.ws.ActiveProject = m.projects[0].Slug
					} else {
						a.ws.ActiveProject = ""
					}
					a.syncAfterProjectChange()
				}
			}
		}

	case modalEnvs:
		switch km.String() {
		case "j", "down":
			if m.cursor < len(m.envs)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}
		case "enter":
			if len(m.envs) > 0 {
				a.ws.ActiveEnv = m.envs[m.cursor].Slug
				_ = a.wsSvc.SaveWorkspace(a.ws)
				m.close()
				return a.showToast("Active env: "+a.ws.ActiveEnv, false)
			}
		case "n":
			m.mode = "create"
			m.resetInputs("Environment Name (e.g. staging)")
			return m.inputs[0].Focus()
		case "v":
			if len(m.envs) > 0 {
				m.mode = "vars"
				m.kv.allowSecret = true
				m.kv.maskSecrets = true
				m.kv.SetItems(m.envs[m.cursor].Variables)
			}
		case "d":
			if len(m.envs) > 0 {
				slug := m.envs[m.cursor].Slug
				if err := a.wsSvc.DeleteEnvironment(a.ws.ActiveOrg, a.ws.ActiveProject, slug); err != nil {
					m.errMsg = err.Error()
					return nil
				}
				a.openEnvsModal()
				if a.ws.ActiveEnv == slug {
					if len(m.envs) > 0 {
						a.ws.ActiveEnv = m.envs[0].Slug
					} else {
						a.ws.ActiveEnv = ""
					}
					_ = a.wsSvc.SaveWorkspace(a.ws)
				}
			}
		}

	case modalMiddlewares:
		switch km.String() {
		case "s", "tab":
			if m.mwScope == "org" {
				m.mwScope = "project"
			} else {
				m.mwScope = "org"
			}
			m.cursor = 0
			a.reloadModalMiddlewares()
		case "j", "down":
			if m.cursor < len(m.mwItems)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}
		case " ":
			if len(m.mwItems) > 0 {
				m.mwItems[m.cursor].Enabled = !m.mwItems[m.cursor].Enabled
				a.persistModalMiddlewares()
			}
		case "n":
			m.mode = "create"
			m.resetInputs("Middleware name (e.g. auth-sign)", "Phase (around/request/response)")
			m.inputs[1].SetValue("around")
			return m.inputs[0].Focus()
		case "e", "enter":
			if len(m.mwItems) > 0 {
				target := m.mwItems[m.cursor]
				m.mwTarget = &target
				sf, err := a.wsSvc.GetScript(m.mwScope, a.ws.ActiveOrg, a.ws.ActiveProject, target.ScriptPath)
				content := defaultMiddlewareTemplate(target.Name, m.mwScope)
				if err == nil {
					content = sf.Content
				}
				m.scriptArea.SetValue(content)
				m.mode = "edit_script"
				return m.scriptArea.Focus()
			}
		case "d":
			if len(m.mwItems) > 0 {
				target := m.mwItems[m.cursor]
				_ = a.wsSvc.DeleteScript(m.mwScope, a.ws.ActiveOrg, a.ws.ActiveProject, target.ScriptPath)
				m.mwItems = append(m.mwItems[:m.cursor], m.mwItems[m.cursor+1:]...)
				if m.cursor >= len(m.mwItems) && m.cursor > 0 {
					m.cursor--
				}
				a.persistModalMiddlewares()
			}
		}

	case modalConfirmDelete:
		switch km.String() {
		case "y", "enter":
			sel := a.sidebar.SelectedRequest()
			if sel != nil {
				if err := a.reqSvc.DeleteRequest(sel.OrgSlug, sel.ProjectSlug, sel.RelID()); err != nil {
					m.errMsg = err.Error()
					return nil
				}
				a.reloadRequests("")
				m.close()
				return a.showToast("Deleted "+sel.Name, false)
			}
			m.close()
		case "n":
			m.close()
		}
	}
	return nil
}

func (a *App) modalFieldCount() int {
	switch a.modal.kind {
	case modalOrgs, modalProjects, modalMiddlewares:
		return 2
	case modalEnvs, modalCloneRequest, modalRenameRequest:
		return 1
	case modalNewRequest:
		return 3
	case modalMoveRequest:
		return 4
	default:
		return 1
	}
}

func (a *App) submitModalCreate() tea.Cmd {
	m := &a.modal
	switch m.kind {
	case modalOrgs:
		org, err := a.wsSvc.CreateOrganization(m.inputs[0].Value(), m.inputs[1].Value())
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.ws.ActiveOrg = org.Slug
		a.syncAfterOrgChange()
		a.openOrgsModal()
		return a.showToast("Created org: "+org.Name, false)

	case modalProjects:
		proj, err := a.wsSvc.CreateProject(a.ws.ActiveOrg, m.inputs[0].Value(), m.inputs[1].Value())
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.ws.ActiveProject = proj.Slug
		a.syncAfterProjectChange()
		a.openProjectsModal()
		return a.showToast("Created project: "+proj.Name, false)

	case modalEnvs:
		env, err := a.wsSvc.CreateEnvironment(a.ws.ActiveOrg, a.ws.ActiveProject, m.inputs[0].Value())
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.ws.ActiveEnv = env.Slug
		_ = a.wsSvc.SaveWorkspace(a.ws)
		a.openEnvsModal()
		return a.showToast("Created env: "+env.Name, false)

	case modalMiddlewares:
		name := strings.TrimSpace(m.inputs[0].Value())
		phase := strings.ToLower(strings.TrimSpace(m.inputs[1].Value()))
		if name == "" {
			m.errMsg = "middleware name required"
			return nil
		}
		if phase != "request" && phase != "response" {
			phase = "around"
		}
		relPath := "scripts/" + name + ".lua"
		sf := &domain.ScriptFile{
			Scope:       m.mwScope,
			OrgSlug:     a.ws.ActiveOrg,
			ProjectSlug: a.ws.ActiveProject,
			Name:        name,
			RelPath:     relPath,
			Content:     defaultMiddlewareTemplate(name, m.mwScope),
		}
		if err := a.wsSvc.SaveScript(sf); err != nil {
			m.errMsg = err.Error()
			return nil
		}
		ref := domain.MiddlewareRef{
			Name:       sf.Name,
			Phase:      phase,
			ScriptPath: sf.RelPath,
			Scope:      m.mwScope,
			Enabled:    true,
		}
		m.mwItems = append(m.mwItems, ref)
		a.persistModalMiddlewares()
		m.cursor = len(m.mwItems) - 1
		m.mwTarget = &ref
		m.scriptArea.SetValue(sf.Content)
		m.mode = "edit_script"
		return m.scriptArea.Focus()

	case modalNewRequest:
		if a.ws.ActiveProject == "" {
			m.errMsg = "create/select a project first (press P)"
			return nil
		}
		req, err := a.reqSvc.CreateRequest(a.ws.ActiveOrg, a.ws.ActiveProject, m.inputs[1].Value(), m.inputs[0].Value(), domain.MethodGET, m.inputs[2].Value())
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.reloadRequests(req.RelID())
		m.close()
		return a.showToast("Created "+req.Name, false)

	case modalCloneRequest:
		sel := a.sidebar.SelectedRequest()
		if sel == nil {
			m.close()
			return nil
		}
		cloned, err := a.reqSvc.CloneRequest(sel.OrgSlug, sel.ProjectSlug, sel.RelID(), m.inputs[0].Value())
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.reloadRequests(cloned.RelID())
		m.close()
		return a.showToast("Cloned to "+cloned.RelID(), false)

	case modalMoveRequest:
		sel := a.sidebar.SelectedRequest()
		if sel == nil {
			m.close()
			return nil
		}
		moved, err := a.reqSvc.MoveRequest(
			sel.OrgSlug, sel.ProjectSlug, sel.RelID(),
			strings.TrimSpace(m.inputs[0].Value()),
			strings.TrimSpace(m.inputs[1].Value()),
			strings.TrimSpace(m.inputs[2].Value()),
			strings.TrimSpace(m.inputs[3].Value()),
		)
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.ws.ActiveOrg = moved.OrgSlug
		a.ws.ActiveProject = moved.ProjectSlug
		_ = a.wsSvc.SaveWorkspace(a.ws)
		a.reloadRequests(moved.RelID())
		m.close()
		return a.showToast("Moved to "+moved.OrgSlug+"/"+moved.ProjectSlug+"/"+moved.RelID(), false)

	case modalRenameRequest:
		sel := a.sidebar.SelectedRequest()
		if sel == nil {
			m.close()
			return nil
		}
		renamed, err := a.reqSvc.RenameRequest(sel.OrgSlug, sel.ProjectSlug, sel.RelID(), m.inputs[0].Value())
		if err != nil {
			m.errMsg = err.Error()
			return nil
		}
		a.reloadRequests(renamed.RelID())
		m.close()
		return a.showToast("Renamed to "+renamed.Name, false)
	}
	return nil
}

func (a *App) saveModalVars() {
	m := &a.modal
	switch m.kind {
	case modalOrgs:
		if m.cursor < len(m.orgs) {
			org := m.orgs[m.cursor]
			org.Variables = m.kv.Items()
			_ = a.wsSvc.SaveOrganization(org)
		}
	case modalProjects:
		if m.cursor < len(m.projects) {
			proj := m.projects[m.cursor]
			if strings.Contains(m.errMsg, "default project headers") {
				proj.DefaultHeaders = m.kv.Items()
			} else {
				proj.Variables = m.kv.Items()
			}
			_ = a.wsSvc.SaveProject(proj)
		}
	case modalEnvs:
		if m.cursor < len(m.envs) {
			env := m.envs[m.cursor]
			env.Variables = m.kv.Items()
			_ = a.wsSvc.SaveEnvironment(env)
		}
	}
}

func (a *App) persistModalMiddlewares() {
	m := &a.modal
	if m.mwScope == "project" && a.ws.ActiveProject != "" {
		if p, err := a.wsSvc.GetProject(a.ws.ActiveOrg, a.ws.ActiveProject); err == nil {
			p.Middlewares = m.mwItems
			_ = a.wsSvc.SaveProject(p)
		}
	} else if a.ws.ActiveOrg != "" {
		if o, err := a.wsSvc.GetOrganization(a.ws.ActiveOrg); err == nil {
			o.Middlewares = m.mwItems
			_ = a.wsSvc.SaveOrganization(o)
		}
	}
}

func (a *App) viewModal(screenW, screenH int) string {
	m := &a.modal
	boxW := min(max(50, screenW-10), 84)
	boxH := min(max(12, screenH-6), 28)

	var title, body string
	switch m.kind {
	case modalHelp:
		title = "ttyreq Keybindings"
		body = strings.Join([]string{
			styleTitle.Render("Global"),
			"  ctrl+r         Send active request",
			"  ctrl+x         Cancel in-flight request",
			"  ctrl+s         Save active request (.ttyreq)",
			"  tab / S-tab    Cycle pane focus (when not editing)",
			"  ctrl+1/2/3     Jump to Sidebar / Request / Response",
			"  O / P / E / M  Manage Orgs / Projects / Envs / Middlewares",
			"  L / w          Toggle auto-logging / Save current response",
			"  ctrl+q         Quit",
			"",
			styleTitle.Render("Sidebar"),
			"  /  search & #tag   f  method filter   j/k  move",
			"  n  new   c  clone   m  move   r  rename   d  delete",
			"",
			styleTitle.Render("Request / Response"),
			"  [/]  switch tabs    v  cycle method    u  edit URL",
			"  t    cycle Auth/Body type    ctrl+p  pretty JSON",
			"  p    toggle pretty/raw response    esc  exit edit mode",
		}, "\n")

	case modalOrgs:
		title = "Organizations"
		if m.mode == "vars" {
			title = "Organization Variables"
			body = m.kv.View(boxW-6, boxH-6) + "\n" + styleMuted.Render("esc back")
		} else if m.mode == "create" {
			body = fmt.Sprintf("Name: %s\nDesc: %s\n\n%s", m.inputs[0].View(), m.inputs[1].View(), styleMuted.Render("enter create  esc cancel"))
		} else {
			var rows []string
			for i, o := range m.orgs {
				mark := "  "
				if o.Slug == a.ws.ActiveOrg {
					mark = stylePass.Render("● ")
				}
				line := fmt.Sprintf("%s%s (%s)  %s", mark, o.Name, o.Slug, styleMuted.Render(o.Description))
				if i == m.cursor {
					line = styleSelectedRow.Width(boxW - 6).Render(line)
				}
				rows = append(rows, line)
			}
			body = strings.Join(rows, "\n") + "\n\n" + styleMuted.Render("enter switch  n new  v vars  d del  esc close")
		}

	case modalProjects:
		title = fmt.Sprintf("Projects (%s)", a.ws.ActiveOrg)
		if m.mode == "vars" {
			title = "Project Vars / Default Headers"
			body = m.kv.View(boxW-6, boxH-6) + "\n" + styleMuted.Render("esc back")
		} else if m.mode == "create" {
			body = fmt.Sprintf("Name: %s\nDesc: %s\n\n%s", m.inputs[0].View(), m.inputs[1].View(), styleMuted.Render("enter create  esc cancel"))
		} else {
			var rows []string
			for i, p := range m.projects {
				mark := "  "
				if p.Slug == a.ws.ActiveProject {
					mark = stylePass.Render("● ")
				}
				line := fmt.Sprintf("%s%s (%s)  %s", mark, p.Name, p.Slug, styleMuted.Render(p.Description))
				if i == m.cursor {
					line = styleSelectedRow.Width(boxW - 6).Render(line)
				}
				rows = append(rows, line)
			}
			if len(rows) == 0 {
				rows = append(rows, styleMuted.Render("No projects yet. Press 'n' to create one."))
			}
			body = strings.Join(rows, "\n") + "\n\n" + styleMuted.Render("enter switch  n new  v vars  h default hdrs  d del  esc close")
		}

	case modalEnvs:
		title = fmt.Sprintf("Environments (%s/%s)", a.ws.ActiveOrg, a.ws.ActiveProject)
		if m.mode == "vars" {
			title = "Environment Variables (* = secret, gitignored)"
			body = m.kv.View(boxW-6, boxH-6) + "\n" + styleMuted.Render("esc back")
		} else if m.mode == "create" {
			body = fmt.Sprintf("Name: %s\n\n%s", m.inputs[0].View(), styleMuted.Render("enter create  esc cancel"))
		} else {
			var rows []string
			for i, e := range m.envs {
				mark := "  "
				if e.Slug == a.ws.ActiveEnv {
					mark = stylePass.Render("● ")
				}
				line := fmt.Sprintf("%s%s (%s)  [%d vars]", mark, e.Name, e.Slug, len(e.Variables))
				if i == m.cursor {
					line = styleSelectedRow.Width(boxW - 6).Render(line)
				}
				rows = append(rows, line)
			}
			if len(rows) == 0 {
				rows = append(rows, styleMuted.Render("No environments yet. Press 'n' to create one."))
			}
			body = strings.Join(rows, "\n") + "\n\n" + styleMuted.Render("enter switch  n new  v vars/secrets  d del  esc close")
		}

	case modalMiddlewares:
		title = fmt.Sprintf("Lua Middlewares & Interceptors [scope: %s]", m.mwScope)
		if m.mode == "edit_script" {
			m.scriptArea.SetWidth(boxW - 6)
			m.scriptArea.SetHeight(max(6, boxH-7))
			name := ""
			if m.mwTarget != nil {
				name = m.mwTarget.Name
			}
			title = "Edit Lua Middleware: " + name
			body = m.scriptArea.View() + "\n" + styleMuted.Render("ctrl+s save  esc back")
		} else if m.mode == "create" {
			body = fmt.Sprintf("Name:  %s\nPhase: %s\n\n%s", m.inputs[0].View(), m.inputs[1].View(), styleMuted.Render("enter create & edit  esc cancel"))
		} else {
			var rows []string
			for i, mw := range m.mwItems {
				check := "[x]"
				if !mw.Enabled {
					check = "[ ]"
				}
				line := fmt.Sprintf("%s %-16s %-9s %s", check, truncateStr(mw.Name, 16), mw.Phase, mw.ScriptPath)
				if i == m.cursor {
					line = styleSelectedRow.Width(boxW - 6).Render(line)
				}
				rows = append(rows, line)
			}
			if len(rows) == 0 {
				rows = append(rows, styleMuted.Render("No middlewares in this scope. Press 'n' to create one."))
			}
			body = strings.Join(rows, "\n") + "\n\n" + styleMuted.Render("tab switch scope  space toggle  n new  e edit lua  d del  esc close")
		}

	case modalNewRequest:
		title = "New Request"
		body = fmt.Sprintf("Name:   %s\nFolder: %s\nURL:    %s\n\n%s",
			m.inputs[0].View(), m.inputs[1].View(), m.inputs[2].View(),
			styleMuted.Render("tab next field  enter create  esc cancel"))

	case modalCloneRequest:
		title = "Clone Request"
		body = fmt.Sprintf("Name: %s\n\n%s", m.inputs[0].View(), styleMuted.Render("enter clone  esc cancel"))

	case modalMoveRequest:
		title = "Move Request"
		body = fmt.Sprintf("Org:     %s\nProject: %s\nFolder:  %s\nSlug:    %s\n\n%s",
			m.inputs[0].View(), m.inputs[1].View(), m.inputs[2].View(), m.inputs[3].View(),
			styleMuted.Render("tab next field  enter move  esc cancel"))

	case modalRenameRequest:
		title = "Rename Request"
		body = fmt.Sprintf("Name: %s\n\n%s", m.inputs[0].View(), styleMuted.Render("enter rename  esc cancel"))

	case modalConfirmDelete:
		title = "Delete Request?"
		name := ""
		if sel := a.sidebar.SelectedRequest(); sel != nil {
			name = sel.RelID()
		}
		body = fmt.Sprintf("Delete %s from disk?\n\n%s", styleBold.Render(name), styleMuted.Render("y/enter confirm  n/esc cancel"))
	}

	if m.errMsg != "" {
		body += "\n\n" + styleFail.Render(m.errMsg)
	}

	content := styleTitle.Render(title) + "\n" + styleMuted.Render(strings.Repeat("─", max(10, boxW-6))) + "\n" + body
	box := styleModalBox.Width(boxW).Render(content)
	return lipgloss.Place(screenW, screenH, lipgloss.Center, lipgloss.Center, box)
}
