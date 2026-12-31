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

const (
	reqTabParams = iota
	reqTabHeaders
	reqTabAuth
	reqTabBody
	reqTabAsserts
	reqTabScripts
	reqTabMeta
)

var reqTabNames = []string{"Params", "Headers", "Auth", "Body", "Asserts", "Scripts", "Meta"}

type requestPane struct {
	req      *domain.Request
	dirty    bool
	tab      int
	subMode  string // "", "url", "body", "gqlvars", "script", "assert", "auth", "meta"
	urlInput textinput.Model

	paramsEditor    kvEditor
	headersEditor   kvEditor
	formEditor      kvEditor
	multipartEditor kvEditor
	preVarsEditor   kvEditor

	bodyArea    textarea.Model
	gqlVarsArea textarea.Model

	authFieldIdx int
	authInputs   []textinput.Model // reusable for bearer/basic/apikey/oauth2

	assertCursor  int
	assertEditing bool
	assertNew     bool
	assertInput   textinput.Model

	scriptTab  int // 0 pre, 1 post, 2 tests
	scriptArea textarea.Model

	metaFieldIdx int
	metaInputs   []textinput.Model // 0 name, 1 folder, 2 tags, 3 description
}

func newRequestPane() requestPane {
	urlIn := textinput.New()
	urlIn.Placeholder = "https://api.example.com/..."
	urlIn.SetStyles(textinput.DefaultDarkStyles())
	urlIn.SetWidth(40)

	bodyTA := textarea.New()
	bodyTA.Placeholder = "{\n  \"key\": \"value\"\n}"
	bodyTA.SetStyles(textarea.DefaultDarkStyles())
	bodyTA.ShowLineNumbers = true

	gqlTA := textarea.New()
	gqlTA.Placeholder = "{\"id\": 1}"
	gqlTA.SetStyles(textarea.DefaultDarkStyles())
	gqlTA.ShowLineNumbers = false

	scriptTA := textarea.New()
	scriptTA.Placeholder = "-- Lua script..."
	scriptTA.SetStyles(textarea.DefaultDarkStyles())
	scriptTA.ShowLineNumbers = true

	assertIn := textinput.New()
	assertIn.Placeholder = `res.status == 200  or  res.body == {"ok": true}`
	assertIn.SetStyles(textinput.DefaultDarkStyles())
	assertIn.SetWidth(48)

	authInputs := make([]textinput.Model, 8)
	for i := range authInputs {
		ti := textinput.New()
		ti.SetStyles(textinput.DefaultDarkStyles())
		ti.SetWidth(36)
		authInputs[i] = ti
	}

	metaInputs := make([]textinput.Model, 4)
	placeholders := []string{"Request name", "folder/subfolder", "tag1, tag2", "Optional description"}
	for i := range metaInputs {
		ti := textinput.New()
		ti.Placeholder = placeholders[i]
		ti.SetStyles(textinput.DefaultDarkStyles())
		ti.SetWidth(40)
		metaInputs[i] = ti
	}

	return requestPane{
		urlInput:        urlIn,
		paramsEditor:    newKVEditor(false, "No query parameters. Press 'a' to add."),
		headersEditor:   newKVEditor(false, "No headers. Press 'a' to add."),
		formEditor:      newKVEditor(false, "No form fields. Press 'a' to add."),
		multipartEditor: newKVEditor(false, "No multipart fields (prefix @file:/path for uploads)."),
		preVarsEditor:   newKVEditor(false, "No request-scoped pre-vars. Press 'a' to add."),
		bodyArea:        bodyTA,
		gqlVarsArea:     gqlTA,
		authInputs:      authInputs,
		assertInput:     assertIn,
		scriptArea:      scriptTA,
		metaInputs:      metaInputs,
	}
}

func (p *requestPane) SetRequest(req *domain.Request) {
	if req == nil {
		p.req = nil
		p.dirty = false
		p.subMode = ""
		return
	}
	p.req = req.Clone()
	p.dirty = false
	p.subMode = ""
	p.assertEditing = false

	p.urlInput.SetValue(p.req.URL)
	p.paramsEditor.SetItems(p.req.QueryParams)
	p.headersEditor.SetItems(p.req.Headers)
	p.formEditor.SetItems(p.req.Body.Form)
	p.multipartEditor.SetItems(p.req.Body.Multipart)
	p.preVarsEditor.SetItems(p.req.PreVars)
	p.bodyArea.SetValue(p.req.Body.Content)
	p.gqlVarsArea.SetValue(p.req.Body.GraphQLVars)
	p.loadAuthInputs()
	p.loadScriptArea()
	p.metaInputs[0].SetValue(p.req.Name)
	p.metaInputs[1].SetValue(p.req.Folder)
	p.metaInputs[2].SetValue(strings.Join(p.req.Tags, ", "))
	p.metaInputs[3].SetValue(p.req.Description)
	if p.assertCursor >= len(p.req.Assertions) {
		p.assertCursor = max(0, len(p.req.Assertions)-1)
	}
}

func (p *requestPane) IsEditing() bool {
	if p.subMode != "" {
		return true
	}
	return p.paramsEditor.IsEditing() ||
		p.headersEditor.IsEditing() ||
		p.formEditor.IsEditing() ||
		p.multipartEditor.IsEditing() ||
		p.preVarsEditor.IsEditing() ||
		p.assertEditing
}

func (p *requestPane) ExitEdit() {
	if p.req != nil {
		switch p.subMode {
		case "url":
			if p.req.URL != p.urlInput.Value() {
				p.req.URL = p.urlInput.Value()
				p.dirty = true
			}
		case "body":
			if p.req.Body.Content != p.bodyArea.Value() {
				p.req.Body.Content = p.bodyArea.Value()
				p.dirty = true
			}
		case "gqlvars":
			if p.req.Body.GraphQLVars != p.gqlVarsArea.Value() {
				p.req.Body.GraphQLVars = p.gqlVarsArea.Value()
				p.dirty = true
			}
		case "script":
			p.saveScriptArea()
		case "auth":
			p.saveAuthInputs()
		case "meta":
			p.saveMetaInputs()
		}
	}
	p.subMode = ""
	p.assertEditing = false
	p.urlInput.Blur()
	p.bodyArea.Blur()
	p.gqlVarsArea.Blur()
	p.scriptArea.Blur()
	p.assertInput.Blur()
	for i := range p.authInputs {
		p.authInputs[i].Blur()
	}
	for i := range p.metaInputs {
		p.metaInputs[i].Blur()
	}
}

func (p *requestPane) SyncBeforeSave() *domain.Request {
	if p.req == nil {
		return nil
	}
	p.req.URL = p.urlInput.Value()
	p.req.QueryParams = p.paramsEditor.Items()
	p.req.Headers = p.headersEditor.Items()
	p.req.Body.Form = p.formEditor.Items()
	p.req.Body.Multipart = p.multipartEditor.Items()
	p.req.PreVars = p.preVarsEditor.Items()
	p.req.Body.Content = p.bodyArea.Value()
	p.req.Body.GraphQLVars = p.gqlVarsArea.Value()
	p.saveAuthInputs()
	p.saveScriptArea()
	p.saveMetaInputs()
	return p.req.Clone()
}

func (p *requestPane) authFieldLabels() []string {
	if p.req == nil {
		return nil
	}
	switch p.req.Auth.Type {
	case domain.AuthBearer:
		return []string{"Token"}
	case domain.AuthBasic:
		return []string{"Username", "Password"}
	case domain.AuthAPIKey:
		return []string{"Key", "Value", "Placement (header/query)"}
	case domain.AuthOAuth2:
		return []string{"Grant (client_credentials/password)", "Token URL", "Client ID", "Client Secret", "Scope", "Username", "Password", "Header Prefix"}
	default:
		return nil
	}
}

func (p *requestPane) loadAuthInputs() {
	if p.req == nil {
		return
	}
	for i := range p.authInputs {
		p.authInputs[i].SetValue("")
		p.authInputs[i].EchoMode = textinput.EchoNormal
	}
	switch p.req.Auth.Type {
	case domain.AuthBearer:
		p.authInputs[0].SetValue(p.req.Auth.Bearer.Token)
	case domain.AuthBasic:
		p.authInputs[0].SetValue(p.req.Auth.Basic.Username)
		p.authInputs[1].SetValue(p.req.Auth.Basic.Password)
		p.authInputs[1].EchoMode = textinput.EchoPassword
	case domain.AuthAPIKey:
		p.authInputs[0].SetValue(p.req.Auth.APIKey.Key)
		p.authInputs[1].SetValue(p.req.Auth.APIKey.Value)
		placement := p.req.Auth.APIKey.Placement
		if placement == "" {
			placement = "header"
		}
		p.authInputs[2].SetValue(placement)
	case domain.AuthOAuth2:
		grant := p.req.Auth.OAuth2.GrantType
		if grant == "" {
			grant = "client_credentials"
		}
		prefix := p.req.Auth.OAuth2.HeaderPrefix
		if prefix == "" {
			prefix = "Bearer"
		}
		p.authInputs[0].SetValue(grant)
		p.authInputs[1].SetValue(p.req.Auth.OAuth2.TokenURL)
		p.authInputs[2].SetValue(p.req.Auth.OAuth2.ClientID)
		p.authInputs[3].SetValue(p.req.Auth.OAuth2.ClientSecret)
		p.authInputs[3].EchoMode = textinput.EchoPassword
		p.authInputs[4].SetValue(p.req.Auth.OAuth2.Scope)
		p.authInputs[5].SetValue(p.req.Auth.OAuth2.Username)
		p.authInputs[6].SetValue(p.req.Auth.OAuth2.Password)
		p.authInputs[6].EchoMode = textinput.EchoPassword
		p.authInputs[7].SetValue(prefix)
	}
	if n := len(p.authFieldLabels()); n > 0 && p.authFieldIdx >= n {
		p.authFieldIdx = 0
	}
}

func (p *requestPane) saveAuthInputs() {
	if p.req == nil {
		return
	}
	switch p.req.Auth.Type {
	case domain.AuthBearer:
		p.req.Auth.Bearer.Token = p.authInputs[0].Value()
	case domain.AuthBasic:
		p.req.Auth.Basic.Username = p.authInputs[0].Value()
		p.req.Auth.Basic.Password = p.authInputs[1].Value()
	case domain.AuthAPIKey:
		p.req.Auth.APIKey.Key = p.authInputs[0].Value()
		p.req.Auth.APIKey.Value = p.authInputs[1].Value()
		pl := strings.ToLower(strings.TrimSpace(p.authInputs[2].Value()))
		if pl != "query" {
			pl = "header"
		}
		p.req.Auth.APIKey.Placement = pl
	case domain.AuthOAuth2:
		p.req.Auth.OAuth2.GrantType = strings.TrimSpace(p.authInputs[0].Value())
		p.req.Auth.OAuth2.TokenURL = strings.TrimSpace(p.authInputs[1].Value())
		p.req.Auth.OAuth2.ClientID = p.authInputs[2].Value()
		p.req.Auth.OAuth2.ClientSecret = p.authInputs[3].Value()
		p.req.Auth.OAuth2.Scope = p.authInputs[4].Value()
		p.req.Auth.OAuth2.Username = p.authInputs[5].Value()
		p.req.Auth.OAuth2.Password = p.authInputs[6].Value()
		prefix := strings.TrimSpace(p.authInputs[7].Value())
		if prefix == "" {
			prefix = "Bearer"
		}
		p.req.Auth.OAuth2.HeaderPrefix = prefix
	}
}

func (p *requestPane) loadScriptArea() {
	if p.req == nil {
		return
	}
	switch p.scriptTab {
	case 0:
		p.scriptArea.SetValue(p.req.Scripts.PreRequest)
	case 1:
		p.scriptArea.SetValue(p.req.Scripts.PostResponse)
	case 2:
		p.scriptArea.SetValue(p.req.Scripts.Tests)
	}
}

func (p *requestPane) saveScriptArea() {
	if p.req == nil {
		return
	}
	val := p.scriptArea.Value()
	switch p.scriptTab {
	case 0:
		if p.req.Scripts.PreRequest != val {
			p.req.Scripts.PreRequest = val
			p.dirty = true
		}
	case 1:
		if p.req.Scripts.PostResponse != val {
			p.req.Scripts.PostResponse = val
			p.dirty = true
		}
	case 2:
		if p.req.Scripts.Tests != val {
			p.req.Scripts.Tests = val
			p.dirty = true
		}
	}
}

func (p *requestPane) saveMetaInputs() {
	if p.req == nil {
		return
	}
	name := strings.TrimSpace(p.metaInputs[0].Value())
	if name != "" && name != p.req.Name {
		p.req.Name = name
		p.dirty = true
	}
	folder := strings.Trim(strings.ReplaceAll(p.metaInputs[1].Value(), "\\", "/"), "/")
	if folder != p.req.Folder {
		p.req.Folder = folder
		p.dirty = true
	}
	var tags []string
	for _, t := range strings.Split(p.metaInputs[2].Value(), ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}
	if strings.Join(tags, ",") != strings.Join(p.req.Tags, ",") {
		p.req.Tags = tags
		p.dirty = true
	}
	desc := p.metaInputs[3].Value()
	if desc != p.req.Description {
		p.req.Description = desc
		p.dirty = true
	}
}

func (p *requestPane) Update(msg tea.Msg) tea.Cmd {
	if p.req == nil {
		return nil
	}

	// Active text editing modes.
	switch p.subMode {
	case "url":
		if km, ok := msg.(tea.KeyPressMsg); ok {
			if km.String() == "esc" || km.String() == "enter" {
				p.ExitEdit()
				return nil
			}
		}
		var cmd tea.Cmd
		prev := p.urlInput.Value()
		p.urlInput, cmd = p.urlInput.Update(msg)
		if p.urlInput.Value() != prev {
			p.req.URL = p.urlInput.Value()
			p.dirty = true
		}
		return cmd

	case "body":
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc":
				p.ExitEdit()
				return nil
			case "ctrl+p":
				if p.req.Body.Type == domain.BodyJSON {
					if formatted, ok := prettyJSON([]byte(p.bodyArea.Value())); ok {
						p.bodyArea.SetValue(formatted)
						p.req.Body.Content = formatted
						p.dirty = true
					}
				}
				return nil
			}
		}
		var cmd tea.Cmd
		p.bodyArea, cmd = p.bodyArea.Update(msg)
		p.req.Body.Content = p.bodyArea.Value()
		p.dirty = true
		return cmd

	case "gqlvars":
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "esc" {
			p.ExitEdit()
			return nil
		}
		var cmd tea.Cmd
		p.gqlVarsArea, cmd = p.gqlVarsArea.Update(msg)
		p.req.Body.GraphQLVars = p.gqlVarsArea.Value()
		p.dirty = true
		return cmd

	case "script":
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "esc" {
			p.ExitEdit()
			return nil
		}
		var cmd tea.Cmd
		p.scriptArea, cmd = p.scriptArea.Update(msg)
		p.saveScriptArea()
		return cmd

	case "auth":
		labels := p.authFieldLabels()
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc", "enter":
				p.dirty = true
				p.ExitEdit()
				return nil
			case "tab", "down":
				if len(labels) > 0 {
					p.authInputs[p.authFieldIdx].Blur()
					p.authFieldIdx = (p.authFieldIdx + 1) % len(labels)
					return p.authInputs[p.authFieldIdx].Focus()
				}
			case "shift+tab", "up":
				if len(labels) > 0 {
					p.authInputs[p.authFieldIdx].Blur()
					p.authFieldIdx = (p.authFieldIdx - 1 + len(labels)) % len(labels)
					return p.authInputs[p.authFieldIdx].Focus()
				}
			}
		}
		var cmd tea.Cmd
		p.authInputs[p.authFieldIdx], cmd = p.authInputs[p.authFieldIdx].Update(msg)
		p.saveAuthInputs()
		p.dirty = true
		return cmd

	case "meta":
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc", "enter":
				p.ExitEdit()
				return nil
			case "tab", "down":
				p.metaInputs[p.metaFieldIdx].Blur()
				p.metaFieldIdx = (p.metaFieldIdx + 1) % len(p.metaInputs)
				return p.metaInputs[p.metaFieldIdx].Focus()
			case "shift+tab", "up":
				p.metaInputs[p.metaFieldIdx].Blur()
				p.metaFieldIdx = (p.metaFieldIdx - 1 + len(p.metaInputs)) % len(p.metaInputs)
				return p.metaInputs[p.metaFieldIdx].Focus()
			}
		}
		var cmd tea.Cmd
		p.metaInputs[p.metaFieldIdx], cmd = p.metaInputs[p.metaFieldIdx].Update(msg)
		p.saveMetaInputs()
		return cmd
	}

	if p.assertEditing {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc":
				p.assertEditing = false
				p.assertInput.Blur()
				return nil
			case "enter":
				expr := strings.TrimSpace(p.assertInput.Value())
				if expr != "" {
					if p.assertNew {
						p.req.Assertions = append(p.req.Assertions, domain.Assertion{Expression: expr, Enabled: true})
						p.assertCursor = len(p.req.Assertions) - 1
					} else if p.assertCursor >= 0 && p.assertCursor < len(p.req.Assertions) {
						p.req.Assertions[p.assertCursor].Expression = expr
					}
					p.dirty = true
				}
				p.assertEditing = false
				p.assertInput.Blur()
				return nil
			}
		}
		var cmd tea.Cmd
		p.assertInput, cmd = p.assertInput.Update(msg)
		return cmd
	}

	// Delegate to active KV editor when editing or navigating KV tabs.
	switch p.tab {
	case reqTabParams:
		cmd := p.paramsEditor.Update(msg)
		if p.paramsEditor.TakeChanged() {
			p.req.QueryParams = p.paramsEditor.Items()
			p.dirty = true
		}
		if p.paramsEditor.IsEditing() {
			return cmd
		}
		if cmd != nil {
			return cmd
		}
	case reqTabHeaders:
		cmd := p.headersEditor.Update(msg)
		if p.headersEditor.TakeChanged() {
			p.req.Headers = p.headersEditor.Items()
			p.dirty = true
		}
		if p.headersEditor.IsEditing() {
			return cmd
		}
		if cmd != nil {
			return cmd
		}
	case reqTabBody:
		if p.req.Body.Type == domain.BodyFormURLEncoded {
			cmd := p.formEditor.Update(msg)
			if p.formEditor.TakeChanged() {
				p.req.Body.Form = p.formEditor.Items()
				p.dirty = true
			}
			if p.formEditor.IsEditing() {
				return cmd
			}
			if cmd != nil {
				return cmd
			}
		} else if p.req.Body.Type == domain.BodyMultipart {
			cmd := p.multipartEditor.Update(msg)
			if p.multipartEditor.TakeChanged() {
				p.req.Body.Multipart = p.multipartEditor.Items()
				p.dirty = true
			}
			if p.multipartEditor.IsEditing() {
				return cmd
			}
			if cmd != nil {
				return cmd
			}
		}
	case reqTabMeta:
		cmd := p.preVarsEditor.Update(msg)
		if p.preVarsEditor.TakeChanged() {
			p.req.PreVars = p.preVarsEditor.Items()
			p.dirty = true
		}
		if p.preVarsEditor.IsEditing() {
			return cmd
		}
		if cmd != nil {
			return cmd
		}
	}

	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch km.String() {
	case "[":
		p.tab = (p.tab - 1 + len(reqTabNames)) % len(reqTabNames)
		return nil
	case "]":
		p.tab = (p.tab + 1) % len(reqTabNames)
		return nil
	case "u":
		p.subMode = "url"
		return p.urlInput.Focus()
	case "v":
		methods := domain.AllHTTPMethods()
		idx := 0
		for i, m := range methods {
			if m == p.req.Method {
				idx = i
				break
			}
		}
		p.req.Method = methods[(idx+1)%len(methods)]
		p.dirty = true
		return nil
	}

	// Tab-specific navigation actions.
	switch p.tab {
	case reqTabAuth:
		switch km.String() {
		case "t":
			types := domain.AllAuthTypes()
			idx := 0
			for i, t := range types {
				if t == p.req.Auth.Type {
					idx = i
					break
				}
			}
			p.req.Auth.Type = types[(idx+1)%len(types)]
			p.loadAuthInputs()
			p.dirty = true
		case "e", "enter":
			if len(p.authFieldLabels()) > 0 {
				p.subMode = "auth"
				return p.authInputs[p.authFieldIdx].Focus()
			}
		}

	case reqTabBody:
		switch km.String() {
		case "t":
			types := domain.AllBodyTypes()
			idx := 0
			for i, t := range types {
				if t == p.req.Body.Type {
					idx = i
					break
				}
			}
			p.req.Body.Type = types[(idx+1)%len(types)]
			p.dirty = true
		case "e", "enter":
			if p.req.Body.Type == domain.BodyJSON || p.req.Body.Type == domain.BodyText || p.req.Body.Type == domain.BodyXML || p.req.Body.Type == domain.BodyGraphQL {
				p.subMode = "body"
				return p.bodyArea.Focus()
			}
		case "g":
			if p.req.Body.Type == domain.BodyGraphQL {
				p.subMode = "gqlvars"
				return p.gqlVarsArea.Focus()
			}
		case "ctrl+p":
			if p.req.Body.Type == domain.BodyJSON {
				if formatted, ok := prettyJSON([]byte(p.req.Body.Content)); ok {
					p.req.Body.Content = formatted
					p.bodyArea.SetValue(formatted)
					p.dirty = true
				}
			}
		}

	case reqTabAsserts:
		switch km.String() {
		case "j", "down":
			if p.assertCursor < len(p.req.Assertions)-1 {
				p.assertCursor++
			}
		case "k", "up":
			if p.assertCursor > 0 {
				p.assertCursor--
			}
		case "a":
			p.assertEditing = true
			p.assertNew = true
			p.assertInput.SetValue("")
			return p.assertInput.Focus()
		case "e", "enter":
			if len(p.req.Assertions) > 0 {
				p.assertEditing = true
				p.assertNew = false
				p.assertInput.SetValue(p.req.Assertions[p.assertCursor].Expression)
				return p.assertInput.Focus()
			}
			p.assertEditing = true
			p.assertNew = true
			p.assertInput.SetValue("")
			return p.assertInput.Focus()
		case " ":
			if len(p.req.Assertions) > 0 {
				p.req.Assertions[p.assertCursor].Enabled = !p.req.Assertions[p.assertCursor].Enabled
				p.dirty = true
			}
		case "x", "backspace", "delete":
			if len(p.req.Assertions) > 0 {
				p.req.Assertions = append(p.req.Assertions[:p.assertCursor], p.req.Assertions[p.assertCursor+1:]...)
				if p.assertCursor >= len(p.req.Assertions) && p.assertCursor > 0 {
					p.assertCursor--
				}
				p.dirty = true
			}
		}

	case reqTabScripts:
		switch km.String() {
		case "1":
			p.saveScriptArea()
			p.scriptTab = 0
			p.loadScriptArea()
		case "2":
			p.saveScriptArea()
			p.scriptTab = 1
			p.loadScriptArea()
		case "3":
			p.saveScriptArea()
			p.scriptTab = 2
			p.loadScriptArea()
		case "e", "enter":
			p.subMode = "script"
			return p.scriptArea.Focus()
		}

	case reqTabMeta:
		if km.String() == "i" {
			p.subMode = "meta"
			p.metaFieldIdx = 0
			return p.metaInputs[0].Focus()
		}
	}
	return nil
}

func (p *requestPane) View(width, height int, focused bool) string {
	innerW := max(20, width-2)
	border := stylePaneBorder
	if focused {
		border = stylePaneBorderFocus
	}

	if p.req == nil {
		empty := lipgloss.Place(innerW, max(3, height-2), lipgloss.Center, lipgloss.Center,
			styleMuted.Render("Select a request or press 'n' to create one"))
		return border.Width(width).Height(height).Render(empty)
	}

	dirty := ""
	if p.dirty {
		dirty = styleWarn.Render(" ● unsaved")
	}
	p.urlInput.SetWidth(max(12, innerW-16))
	urlBar := lipgloss.JoinHorizontal(lipgloss.Left,
		methodBadge(p.req.Method),
		" ",
		p.urlInput.View(),
		dirty,
	)

	var tabs []string
	for i, name := range reqTabNames {
		if i == p.tab {
			tabs = append(tabs, styleTabActive.Render(name))
		} else {
			tabs = append(tabs, styleTabInactive.Render(name))
		}
	}
	tabBar := strings.Join(tabs, "")
	sep := styleMuted.Render(strings.Repeat("─", innerW))

	bodyH := max(3, height-7)
	var body string
	switch p.tab {
	case reqTabParams:
		body = p.paramsEditor.View(innerW, bodyH)
	case reqTabHeaders:
		body = p.headersEditor.View(innerW, bodyH)
	case reqTabAuth:
		body = p.viewAuth(innerW)
	case reqTabBody:
		body = p.viewBody(innerW, bodyH)
	case reqTabAsserts:
		body = p.viewAsserts(innerW, bodyH)
	case reqTabScripts:
		body = p.viewScripts(innerW, bodyH)
	case reqTabMeta:
		body = p.viewMeta(innerW, bodyH)
	}

	footerHint := "v method  u url  [/] tab  ctrl+r send  ctrl+s save"
	if p.IsEditing() {
		footerHint = "Editing... esc finish  ctrl+p pretty JSON"
	}

	lines := []string{urlBar, tabBar, sep, body}
	content := strings.Join(lines, "\n")
	if footer := styleMuted.Render(truncateStr(footerHint, innerW)); footer != "" {
		// Keep body within height and pin footer at the bottom.
		contentLines := strings.Split(content, "\n")
		maxBodyLines := max(1, height-3)
		if len(contentLines) > maxBodyLines {
			contentLines = contentLines[:maxBodyLines]
		}
		for len(contentLines) < maxBodyLines {
			contentLines = append(contentLines, "")
		}
		contentLines = append(contentLines, footer)
		content = strings.Join(contentLines, "\n")
	}
	return border.Width(width).Height(height).Render(content)
}

func (p *requestPane) viewAuth(width int) string {
	lines := []string{
		styleBold.Render("Auth Type: ") + styleChip.Render(string(p.req.Auth.Type)) + "  " + styleMuted.Render("t cycle  e edit"),
		"",
	}
	switch p.req.Auth.Type {
	case domain.AuthNone:
		lines = append(lines, styleMuted.Render("No authentication headers will be added."))
	case domain.AuthInherit:
		lines = append(lines, styleMuted.Render("Inherits default auth configuration from the active Project."))
	default:
		labels := p.authFieldLabels()
		for i, lbl := range labels {
			p.authInputs[i].SetWidth(max(12, width-len(lbl)-6))
			prefix := "  "
			if p.subMode == "auth" && i == p.authFieldIdx {
				prefix = styleTitle.Render("▸ ")
			}
			lines = append(lines, fmt.Sprintf("%s%-14s %s", prefix, truncateStr(lbl, 14)+":", p.authInputs[i].View()))
		}
		if p.subMode == "auth" {
			lines = append(lines, "", styleMuted.Render("tab next field  enter/esc finish"))
		}
	}
	return strings.Join(lines, "\n")
}

func (p *requestPane) viewBody(width, height int) string {
	bt := p.req.Body.Type
	if bt == "" {
		bt = domain.BodyNone
	}
	header := styleBold.Render("Body Type: ") + styleChip.Render(string(bt)) + "  " + styleMuted.Render("t cycle  e edit  ctrl+p format")
	switch bt {
	case domain.BodyNone:
		return header + "\n\n" + styleMuted.Render("No request body.")
	case domain.BodyFormURLEncoded:
		return header + "\n" + p.formEditor.View(width, height-1)
	case domain.BodyMultipart:
		return header + "\n" + p.multipartEditor.View(width, height-1)
	case domain.BodyGraphQL:
		qH := max(3, (height-5)/2)
		vH := max(2, height-qH-5)
		p.bodyArea.SetWidth(width)
		p.bodyArea.SetHeight(qH)
		p.gqlVarsArea.SetWidth(width)
		p.gqlVarsArea.SetHeight(vH)
		return header + "  " + styleMuted.Render("g vars") + "\n" +
			styleTitle.Render("Query:") + "\n" + p.bodyArea.View() + "\n" +
			styleTitle.Render("Variables (JSON):") + "\n" + p.gqlVarsArea.View()
	default:
		p.bodyArea.SetWidth(width)
		p.bodyArea.SetHeight(max(3, height-2))
		return header + "\n" + p.bodyArea.View()
	}
}

func (p *requestPane) viewAsserts(width, height int) string {
	lines := []string{
		styleMuted.Render("a add  e edit  space toggle  x del  (e.g. res.status == 200, res.body == {...})"),
		styleMuted.Render(strings.Repeat("─", width)),
	}
	if len(p.req.Assertions) == 0 && !p.assertEditing {
		lines = append(lines, "", styleMuted.Render("  No declarative assertions. Press 'a' to add one."))
	} else {
		for i, a := range p.req.Assertions {
			check := "[x]"
			if !a.Enabled {
				check = "[ ]"
			}
			row := fmt.Sprintf("%s %s", check, truncateStr(a.Expression, max(10, width-5)))
			if !a.Enabled {
				row = styleMuted.Render(row)
			}
			if i == p.assertCursor && !p.assertEditing {
				row = styleSelectedRow.Width(width).Render(row)
			}
			lines = append(lines, row)
		}
	}
	if p.assertEditing {
		p.assertInput.SetWidth(max(12, width-8))
		lines = append(lines, "", styleTitle.Render("Expr: ")+p.assertInput.View())
		lines = append(lines, styleMuted.Render("enter save  esc cancel"))
	}
	return strings.Join(lines, "\n")
}

func (p *requestPane) viewScripts(width, height int) string {
	names := []string{"1:Pre-Request", "2:Post-Response", "3:Tests (Lua)"}
	var tabs []string
	for i, n := range names {
		if i == p.scriptTab {
			tabs = append(tabs, styleTabActive.Render(n))
		} else {
			tabs = append(tabs, styleTabInactive.Render(n))
		}
	}
	header := strings.Join(tabs, " ") + "  " + styleMuted.Render("e edit  esc done")
	p.scriptArea.SetWidth(width)
	p.scriptArea.SetHeight(max(3, height-2))
	return header + "\n" + p.scriptArea.View()
}

func (p *requestPane) viewMeta(width, height int) string {
	labels := []string{"Name", "Folder", "Tags", "Desc"}
	lines := []string{styleMuted.Render("i edit metadata  (below: request-scoped pre-request variables)")}
	for i, lbl := range labels {
		p.metaInputs[i].SetWidth(max(12, width-12))
		prefix := "  "
		if p.subMode == "meta" && i == p.metaFieldIdx {
			prefix = styleTitle.Render("▸ ")
		}
		lines = append(lines, fmt.Sprintf("%s%-7s %s", prefix, lbl+":", p.metaInputs[i].View()))
	}
	lines = append(lines, "", styleTitle.Render("Pre-Request Variables"))
	lines = append(lines, p.preVarsEditor.View(width, max(3, height-8)))
	return strings.Join(lines, "\n")
}
