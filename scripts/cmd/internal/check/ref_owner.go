// ref_owner.go 校验契约中 platform.errors / platform.i18n 引用的 owner_module 归属。
// 业务模块只能引用自身、base、system；描述性文本也要检查，YAML 注释天然不参与。
package check

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	"go.yaml.in/yaml/v4"
	"os"
)

// loadContractDocs 读取 contracts 下全部非 scenarios 契约文件，键为文件头 id。
func (c *Checker) loadContractDocs() (map[string]map[string]any, error) {
	docs := map[string]map[string]any{}
	err := filepath.WalkDir(filepath.Join(c.root, "contracts"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "_meta", "generated", "scenarios":
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".yaml" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return err
		}
		if id, _ := doc["id"].(string); id != "" {
			docs[id] = doc
		}
		return nil
	})
	return docs, err
}

// checkReferenceOwners 扫描 contracts 下全部契约（scenarios 除外）中的 errors/i18n 引用并校验归属。
func (c *Checker) checkReferenceOwners() {
	docs, err := c.loadContractDocs()
	if err != nil {
		c.rulef("schema.load", "contracts: %v", err)
		return
	}
	protocolModules := map[string]map[string]bool{}
	for id, doc := range docs {
		if !strings.HasPrefix(id, "cap.protocols.") {
			continue
		}
		if owner, _ := doc["owner_module"].(string); owner != "" {
			if name, ok := moduleName(owner); ok {
				protocolModules[id] = map[string]bool{name: true}
			}
		}
	}
	flowModules := map[string]map[string]bool{}
	for id, doc := range docs {
		if strings.HasPrefix(id, "feature.flows.") {
			flowModules[id] = modulesForFlow(doc, protocolModules)
		}
	}
	pageActionOps := map[string]map[string]map[string]bool{}
	pageActionCalls := map[string]map[string][]pageActionRef{}
	for id, doc := range docs {
		if strings.HasPrefix(id, "feature.pages.") {
			ops, calls := pageActionRefs(doc)
			pageActionOps[id] = ops
			pageActionCalls[id] = calls
		}
	}
	var resolveAction func(pageID, actionID string, visiting map[string]bool) map[string]bool
	resolveAction = func(pageID, actionID string, visiting map[string]bool) map[string]bool {
		key := pageID + "|" + actionID
		if visiting[key] {
			return nil
		}
		visiting[key] = true
		mods := map[string]bool{}
		for opID := range pageActionOps[pageID][actionID] {
			for mod := range flowModules[flowIDOfOperation(opID)] {
				mods[mod] = true
			}
		}
		for _, target := range pageActionCalls[pageID][actionID] {
			for mod := range resolveAction(target.Page, target.Action, visiting) {
				mods[mod] = true
			}
		}
		return mods
	}
	resolvePage := func(pageID string) map[string]bool {
		mods := map[string]bool{}
		for actionID := range pageActionOps[pageID] {
			for mod := range resolveAction(pageID, actionID, map[string]bool{}) {
				mods[mod] = true
			}
		}
		return mods
	}
	fileModules := func(fileID string) map[string]bool {
		if mods, ok := flowModules[fileID]; ok {
			return mods
		}
		if strings.HasPrefix(fileID, "feature.pages.") {
			return resolvePage(fileID)
		}
		doc := docs[fileID]
		if owner, _ := doc["owner_module"].(string); owner != "" {
			if name, ok := moduleName(owner); ok {
				return map[string]bool{name: true}
			}
		}
		if strings.HasSuffix(fileID, ".base") {
			return map[string]bool{"base": true}
		}
		return nil
	}
	globalErrorRefs := map[string]bool{}
	if doc := docs["platform.protocol.http.response"]; doc != nil {
		for full := range asMapValue(doc["codes"]) {
			globalErrorRefs[full] = true
		}
		for full, raw := range asMapValue(doc["wire_mappings"]) {
			globalErrorRefs[full] = true
			for _, target := range asList(raw) {
				if id, _ := target.(string); id != "" {
					globalErrorRefs[id] = true
				}
			}
		}
	}
	errorRefs, err := i18nusage.ScanFileReferences(c.root, i18nusage.ErrorRefRe, nil, true)
	if err != nil {
		c.rulef("schema.load", "contracts: %v", err)
	} else {
		for _, file := range errorRefs {
			modules := fileModules(file.FileID)
			for ref := range file.Counts {
				if file.FileID == "platform.protocol.http.response" && globalErrorRefs[ref] {
					continue
				}
				module, _, ok := contractid.SplitError(ref)
				if !ok || module == "base" || module == "system" || modules[module] {
					continue
				}
				c.rulef("error-ref-owner", "%s (%s): error reference %s must belong to the contract owner module (%s) or base/system", relPath(c.root, file.Path), file.FileID, ref, moduleSetLabel(modules))
			}
		}
	}
	i18nRefs, err := i18nusage.ScanFileReferences(c.root, i18nusage.I18nRefRe, nil, true)
	if err != nil {
		c.rulef("schema.load", "contracts: %v", err)
	} else {
		for _, file := range i18nRefs {
			modules := fileModules(file.FileID)
			for ref := range file.Counts {
				parts := strings.Split(ref, ".")
				if len(parts) < 4 || parts[0] != "platform" || parts[1] != "i18n" {
					continue
				}
				module := parts[2]
				if module == "base" || module == "system" || modules[module] {
					continue
				}
				c.rulef("i18n-ref-owner", "%s (%s): i18n reference %s must belong to the contract owner module (%s) or base/system", relPath(c.root, file.Path), file.FileID, ref, moduleSetLabel(modules))
			}
		}
	}
}

func modulesForFlow(doc map[string]any, protocolModules map[string]map[string]bool) map[string]bool {
	mods := map[string]bool{}
	info, _ := asMap(doc["info"])
	for _, raw := range asList(info["protocols"]) {
		proto, _ := raw.(string)
		best := ""
		for fileID := range protocolModules {
			if proto == fileID || strings.HasPrefix(proto, fileID+".") {
				if len(fileID) > len(best) {
					best = fileID
				}
			}
		}
		for mod := range protocolModules[best] {
			mods[mod] = true
		}
	}
	return mods
}

func flowIDOfOperation(opID string) string {
	if idx := strings.Index(opID, ".operations."); idx >= 0 {
		return opID[:idx]
	}
	return ""
}

type pageActionRef struct {
	Page   string
	Action string
}

func pageActionRefs(doc map[string]any) (map[string]map[string]bool, map[string][]pageActionRef) {
	ops := map[string]map[string]bool{}
	calls := map[string][]pageActionRef{}
	for actionID, raw := range asMapValue(doc["actions"]) {
		ops[actionID] = map[string]bool{}
		action, _ := asMap(raw)
		for _, rawStep := range asList(action["steps"]) {
			step, _ := asMap(rawStep)
			if op, _ := step["operation"].(string); op != "" {
				ops[actionID][op] = true
			}
			if target, _ := step["action"].(string); target != "" {
				parts := strings.Split(target, ".")
				if len(parts) == 5 && parts[0] == "feature" && parts[1] == "pages" && parts[3] == "actions" {
					calls[actionID] = append(calls[actionID], pageActionRef{Page: strings.Join(parts[:3], "."), Action: parts[4]})
				}
			}
		}
	}
	return ops, calls
}

func moduleSetLabel(mods map[string]bool) string {
	if len(mods) == 0 {
		return "none"
	}
	list := make([]string, 0, len(mods))
	for mod := range mods {
		list = append(list, mod)
	}
	sort.Strings(list)
	return strings.Join(list, ",")
}
