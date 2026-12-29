package completion

import (
	"context"
	"strings"

	"github.com/nobl9/nobl9-language-server/internal/files"
	"github.com/nobl9/nobl9-language-server/internal/messages"
	"github.com/nobl9/nobl9-language-server/internal/yamlastsimple"
)

func NewKeysCompletionProvider(docs docsProvider) *KeysCompletionProvider {
	return &KeysCompletionProvider{docs: docs}
}

type KeysCompletionProvider struct {
	docs docsProvider
}

// TODO: Maybe the SDK could mark the properties that are read-only?
var excludedCompletionPaths = map[string]bool{
	"$.status":       true,
	"$.organization": true,
	"$.oktaClientID": true,
	"$.manifestSrc":  true,
}

func (p KeysCompletionProvider) getType() completionProviderType {
	return keysCompletionType
}

func (p KeysCompletionProvider) Complete(
	_ context.Context,
	params messages.CompletionParams,
	_ files.SimpleObjectFile,
	node *files.SimpleObjectNode,
	line *yamlastsimple.Line,
) []messages.CompletionItem {
	path := line.GeneralizedPath
	// Get parent path if the key has been completed.
	if line.IsType(yamlastsimple.LineTypeMapping) {
		if split := strings.Split(path, "."); len(split) > 1 {
			path = strings.Join(split[:len(split)-1], ".")
		}
	}

	var proposedPaths []string
	// If we don't have a kind, we can still propose the four base paths.
	if node.Kind == 0 {
		proposedPaths = []string{"$.apiVersion", "$.kind", "$.metadata", "$.spec"}
	} else {
		prop := p.docs.GetProperty(node.Kind, path)
		if prop == nil {
			return nil
		}
		proposedPaths = prop.ChildrenPaths
	}
	if len(proposedPaths) == 0 {
		return nil
	}
	// The SDK can list both a field and its array elements as children.
	// Prefer the element path, which is sometimes the only one present.
	arrayFields := make(map[string]bool)
	for _, child := range proposedPaths {
		if field, ok := strings.CutSuffix(child, "[*]"); ok {
			arrayFields[field] = true
		}
	}
	items := make([]messages.CompletionItem, 0, len(proposedPaths))
	for _, proposedPath := range proposedPaths {
		field, isArray := strings.CutSuffix(proposedPath, "[*]")
		if excludedCompletionPaths[field] || arrayFields[proposedPath] {
			continue
		}
		key := field[strings.LastIndex(field, ".")+1:]
		prop := p.docs.GetProperty(node.Kind, proposedPath)
		var insertText string
		isRootSpecOrMetadata := path == "$" && (key == "spec" || key == "metadata")
		switch {
		case line.GetColonIndex() != -1:
			// If the line has a colon, the proposed property name is inserted as-is
			// without appending an extra colon. This ensures that the insertion
			// respects the existing structure of the YAML document.
			insertText = key
		case isArray:
			insertText = key + ":\n" + strings.Repeat(" ", line.GetIndent()) + "- "
		case (prop == nil || len(prop.ChildrenPaths) == 0) && !isRootSpecOrMetadata:
			// Proposed path is a simple value node.
			insertText = key + ": "
		default:
			// Proposed path has children nodes and therefore continues on the next line.
			// FIXME: This needs to be handled better, we should either detect default
			// tabstop character or use workspace/configuration or expose LS config option.
			insertText = key + ":\n" + strings.Repeat(" ", line.GetIndent()+2)
		}

		items = append(items, messages.CompletionItem{
			Label:            key,
			Kind:             messages.PropertyCompletion,
			InsertText:       insertText,
			InsertTextFormat: messages.PlainTextTextFormat,
		})
	}
	return items
}
