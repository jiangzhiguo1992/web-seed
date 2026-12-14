// auth_policy.go 校验无状态 JWT 策略与密码最小长度。
package check

import (
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"path/filepath"
)

var jwtRequiredClaims = map[string]bool{
	"iss": true, "sub": true, "aud": true,
	"exp": true, "iat": true, "jti": true,
}

func (c *Checker) checkAuthPolicy() {
	path := filepath.Join(c.root, "contracts/platform/security/auth_policy.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	token, _ := asMap(doc["token"])
	if issuer, _ := token["issuer"].(string); issuer == "" {
		c.rulef("auth-policy-jwt", "%s: token.issuer required", rel)
	}
	for _, name := range []string{"access", "refresh"} {
		part, _ := asMap(token[name])
		if format, _ := part["format"].(string); format != "jwt" {
			c.rulef("auth-policy-jwt", "%s: token.%s.format must be jwt, got %q", rel, name, format)
		}
		if pii, _ := part["pii_in_token"].(bool); pii {
			c.rulef("auth-policy-jwt", "%s: token.%s.pii_in_token must be false", rel, name)
		}
		claims := map[string]bool{}
		for _, raw := range asList(part["claims_required"]) {
			if claim, _ := raw.(string); claim != "" {
				claims[claim] = true
			}
		}
		for claim := range jwtRequiredClaims {
			if !claims[claim] {
				c.rulef("auth-policy-jwt", "%s: token.%s.claims_required missing %s", rel, name, claim)
			}
		}
		for claim := range claims {
			if !jwtRequiredClaims[claim] {
				c.rulef("auth-policy-jwt", "%s: token.%s.claims_required has unknown claim %s", rel, name, claim)
			}
		}
	}
	revocation, _ := asMap(token["revocation"])
	strategy, _ := revocation["strategy"].(string)
	if strategy != "none" && strategy != "refresh_token" && strategy != "server" {
		c.rulef("auth-policy-jwt", "%s: token.revocation.strategy must be none/refresh_token/server, got %q", rel, strategy)
	}
	access, _ := asMap(token["access"])
	refresh, _ := asMap(token["refresh"])
	if accessAlg, _ := access["algorithm"].(string); accessAlg != "" {
		if refreshAlg, _ := refresh["algorithm"].(string); refreshAlg != "" && accessAlg != refreshAlg {
			c.rulef("auth-policy-hardening", "%s: token.access.algorithm and token.refresh.algorithm must match", rel)
		}
	}
	if storage, _ := token["storage"].(string); storage != "" {
		if refreshStorage, _ := refresh["storage"].(string); refreshStorage != "" && storage != refreshStorage {
			c.rulef("auth-policy-hardening", "%s: token.storage and token.refresh.storage must match", rel)
		}
	}
	if rotation, _ := refresh["rotation"].(bool); !rotation {
		if reuse, _ := refresh["reuse_detection"].(bool); reuse {
			c.rulef("auth-policy-hardening", "%s: refresh.reuse_detection requires refresh.rotation", rel)
		}
	}
	if strategy == "refresh_token" || strategy == "server" {
		persistence, _ := token["persistence"].(string)
		refresh, _ := asMap(token["refresh"])
		table, _ := refresh["table"].(string)
		if persistence == "" || table == "" || persistence != table {
			c.rulef("auth-policy-jwt", "%s: token.persistence and token.refresh.table must be the same non-empty table", rel)
		}
	}
	c.checkAuthStorage(rel, doc)
	c.checkAuthSecretEnv(rel, doc)

	clients := c.clientSet()
	appClients := map[string]bool{}
	for _, app := range c.loadAPIApps() {
		if name, ok := clientName(app.Client); ok {
			appClients[name] = true
		}
	}
	for _, name := range []string{"access", "refresh"} {
		part, _ := asMap(token[name])
		for _, raw := range asList(part["audience"]) {
			audience, _ := raw.(string)
			if audience == "" {
				continue
			}
			short, ok := clientName(audience)
			if !ok {
				c.rulef("auth-policy-audience", "%s: token.%s.audience %s must be a full platform.registry.clients.<name> ID", rel, name, audience)
				continue
			}
			if len(clients) > 0 && !clients[short] {
				c.rulef("auth-policy-audience", "%s: token.%s.audience %s is not in platform.registry.clients", rel, name, audience)
			}
			if len(appClients) > 0 && !appClients[short] {
				c.rulef("auth-policy-audience", "%s: token.%s.audience %s is not a project api app client", rel, name, audience)
			}
		}
	}

	if authorization, _ := asMap(doc["authorization"]); authorization != nil {
		if deny, _ := authorization["deny_by_default"].(bool); !deny {
			c.rulef("auth-policy-hardening", "%s: authorization.deny_by_default must be true", rel)
		}
	}
	c.checkAuthMFA(rel, doc)
}

// checkAuthMFA 校验强制 MFA 的角色引用真实存在；MFA 只在本文件声明。
func (c *Checker) checkAuthMFA(rel string, doc map[string]any) {
	mfa, _ := asMap(doc["mfa"])
	if mfa == nil {
		return
	}
	roles := c.roleIDs()
	for _, raw := range asList(mfa["required_for_roles"]) {
		code, _ := raw.(string)
		if code == "" {
			continue
		}
		if !roles[code] {
			c.rulef("auth-policy-mfa", "%s: mfa.required_for_roles references unknown role %s", rel, code)
		}
	}
	storage, _ := asMap(mfa["storage"])
	if len(asList(mfa["required_for_roles"])) > 0 && storage == nil {
		c.rulef("auth-policy-mfa", "%s: mfa.required_for_roles requires mfa.storage", rel)
	}
	if storage != nil {
		table, _ := storage["table"].(string)
		if table == "" {
			c.rulef("auth-policy-mfa", "%s: mfa.storage.table required", rel)
		}
		if status, _ := storage["status"].(string); status == "active" && table != "" && !c.hasTable("data.tables."+table) {
			c.rulef("auth-policy-mfa", "%s: mfa.storage.table %s has status active but no data.tables.%s contract", rel, table, table)
		}
	}
	if enrollment, _ := asMap(mfa["enrollment"]); enrollment == nil && len(asList(mfa["required_for_roles"])) > 0 {
		c.rulef("auth-policy-mfa", "%s: mfa.required_for_roles requires mfa.enrollment", rel)
	}
}

// checkAuthStorage 校验认证策略引用的表与列真实存在。
func (c *Checker) checkAuthStorage(rel string, doc map[string]any) {
	token, _ := asMap(doc["token"])
	if raw, _ := token["persistence"].(string); raw != "" {
		persistence := c.resolveTableID(raw)
		if c.isBaseTableRef(persistence) || !c.hasTable(persistence) {
			c.rulef("auth-policy-storage", "%s: token.persistence %s is not a declared physical table", rel, raw)
		}
	}
	if refresh, _ := asMap(token["refresh"]); refresh != nil {
		if raw, _ := refresh["table"].(string); raw != "" {
			table := c.resolveTableID(raw)
			if c.isBaseTableRef(table) || !c.hasTable(table) {
				c.rulef("auth-policy-storage", "%s: token.refresh.table %s is not a declared physical table", rel, raw)
			}
		}
	}
	if verification, _ := asMap(doc["verification"]); verification != nil {
		if raw, _ := verification["table"].(string); raw != "" {
			table := c.resolveTableID(raw)
			if c.isBaseTableRef(table) || !c.hasTable(table) {
				c.rulef("auth-policy-storage", "%s: verification.table %s is not a declared physical table", rel, raw)
			}
		}
	}
	password, _ := asMap(doc["password"])
	ref, _ := password["hash_field"].(string)
	if ref == "" {
		return
	}
	table, col, ok := contractid.SplitTableColumn(ref)
	if !ok || c.isBaseTableRef(table) || !c.hasTable(table) || !c.hasColumn(table, col) {
		c.rulef("auth-policy-storage", "%s: password.hash_field %s is not a declared table column", rel, ref)
		return
	}
	if meta, ok := c.tableColumns[table][col]; ok && normalizeSensitivity(meta.sensitivity) != sensitivitySecret {
		c.rulef("auth-policy-storage", "%s: password.hash_field %s must have sensitivity: secret", rel, ref)
	}
}

// checkAuthSecretEnv 校验验证码 secret 环境变量已在 platform.configs 登记且标记敏感。
func (c *Checker) checkAuthSecretEnv(rel string, doc map[string]any) {
	verification, _ := asMap(doc["verification"])
	code, _ := asMap(verification["code"])
	name, _ := code["secret_env"].(string)
	if name == "" {
		return
	}
	var found *configParam
	for _, p := range c.platformConfigParams() {
		if p.Env == name {
			param := p
			found = &param
			break
		}
	}
	if found == nil {
		c.rulef("auth-policy-storage", "%s: verification.code.secret_env %s is not declared in platform.configs", rel, name)
		return
	}
	if found.Persist != "sensitive" && found.Persist != "encrypted" {
		c.rulef("auth-policy-storage", "%s: verification.code.secret_env %s must use persist sensitive or encrypted", rel, name)
	}
}

func (c *Checker) hasTable(id string) bool {
	_, ok := c.tableOwners[id]
	return ok
}

func (c *Checker) hasColumn(table, col string) bool {
	cols := c.tableColumns[table]
	if cols == nil {
		return false
	}
	_, ok := cols[col]
	return ok
}
