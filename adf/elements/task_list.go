package elements

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/seflue/adf-converter/adf"
	"github.com/seflue/adf-converter/adf/elements/internal/inline"
	"github.com/seflue/adf-converter/adf/internal"
	"github.com/seflue/adf-converter/adf/internal/convresult"
)

// taskListRenderer implements markdown checkbox conversion for ADF taskList nodes
type taskListRenderer struct{}

func NewTaskListRenderer() adf.Renderer {
	return &taskListRenderer{}
}

func (tc *taskListRenderer) ToMarkdown(node adf.Node, context adf.ConversionContext) (adf.RenderResult, error) {
	if node.Type != "taskList" {
		return adf.RenderResult{}, fmt.Errorf("task list converter can only handle taskList nodes, got: %s", node.Type)
	}

	builder := convresult.NewRenderResultBuilder(adf.MarkdownTaskList)

	for _, item := range node.Content {
		if item.Type != "taskItem" {
			builder.AddWarningf("Skipping non-taskItem element: %s", item.Type)
			continue
		}

		checkbox := "- [ ]"
		if tc.getTaskState(item) == "DONE" {
			checkbox = "- [x]"
		}

		taskContent, err := tc.extractTaskContent(item, context)
		if err != nil {
			return adf.RenderResult{}, fmt.Errorf("rendering taskItem content: %w", err)
		}

		builder.AppendLine(fmt.Sprintf("%s %s", checkbox, taskContent))
		builder.IncrementConverted()
	}

	result := builder.Build()

	if !strings.HasSuffix(result.Content, "\n\n") {
		result.Content += "\n\n"
	}

	return result, nil
}

func (tc *taskListRenderer) getTaskState(item adf.Node) string {
	if item.Attrs == nil {
		return "TODO"
	}
	stateValue, exists := item.Attrs["state"]
	if !exists {
		return "TODO"
	}
	stateStr, ok := stateValue.(string)
	if !ok {
		return "TODO"
	}
	return stateStr
}

// extractTaskContent renders the inline content of a taskItem to markdown.
// taskItem children may be a wrapping paragraph or inline nodes directly;
// both shapes are flattened into a single inline sequence.
func (tc *taskListRenderer) extractTaskContent(taskItem adf.Node, context adf.ConversionContext) (string, error) {
	var inlineNodes []adf.Node
	for _, contentNode := range taskItem.Content {
		if contentNode.Type == "paragraph" {
			inlineNodes = append(inlineNodes, contentNode.Content...)
		} else {
			inlineNodes = append(inlineNodes, contentNode)
		}
	}

	rendered, err := inline.RenderInlineNodes(inlineNodes, context)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(rendered), nil
}

// FromMarkdown parses markdown task list content into ADF taskList node.
// Supports both plain markdown task lists and XML-wrapped task lists with attributes.
//
// Plain markdown format:
//   - [ ] Task text
//   - [x] Completed task
//
// XML-wrapped format:
//
//	<taskList localId="123" completed="1" total="2">
//	- [ ] Task text
//	- [x] Completed task
//	</taskList>
func (tc *taskListRenderer) FromMarkdown(lines []string, startIndex int, context adf.ConversionContext) (adf.Node, int, error) {
	emptyNode := adf.Node{Type: "taskList", Attrs: map[string]any{}, Content: nil}

	if startIndex >= len(lines) {
		return emptyNode, 0, nil
	}

	firstLine := strings.TrimSpace(lines[startIndex])
	attrs := make(map[string]any)

	// XML-wrapped taskList
	if strings.HasPrefix(firstLine, "<taskList") {
		consumed := tc.countXMLTaskListLines(lines, startIndex)
		contentLines, xmlAttrs := tc.extractFromXMLWrapper(lines[startIndex : startIndex+consumed])
		attrs = xmlAttrs
		taskItems, err := tc.parseTaskItems(contentLines, attrs, context)
		if err != nil {
			return emptyNode, 0, err
		}
		return adf.Node{Type: "taskList", Content: taskItems, Attrs: attrs}, consumed, nil
	}

	// Plain markdown taskList
	consumed := tc.countTaskListLines(lines, startIndex)
	if consumed == 0 {
		return emptyNode, 0, nil
	}

	attrs["localId"] = generateLocalId()
	contentLines := lines[startIndex : startIndex+consumed]
	taskItems, err := tc.parseTaskItems(contentLines, attrs, context)
	if err != nil {
		return emptyNode, 0, err
	}
	return adf.Node{Type: "taskList", Content: taskItems, Attrs: attrs}, consumed, nil
}

// countXMLTaskListLines counts lines from startIndex to the closing </taskList> tag (inclusive).
func (tc *taskListRenderer) countXMLTaskListLines(lines []string, startIndex int) int {
	for i := startIndex + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "</taskList>") {
			return i - startIndex + 1
		}
	}
	return len(lines) - startIndex // unclosed: consume all remaining
}

// countTaskListLines counts consecutive task-list lines (- [ ]/- [x] and empty lines between them).
func (tc *taskListRenderer) countTaskListLines(lines []string, startIndex int) int {
	lastTaskLine := -1
	for i := startIndex; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		isTask := strings.HasPrefix(trimmed, "- [ ]") ||
			strings.HasPrefix(trimmed, "- [x]") ||
			strings.HasPrefix(trimmed, "- [X]")
		if isTask {
			lastTaskLine = i - startIndex + 1
		} else if trimmed == "" && lastTaskLine > 0 {
			// Empty line between tasks — keep scanning
			continue
		} else {
			break
		}
	}
	if lastTaskLine < 0 {
		return 0
	}
	return lastTaskLine
}

func (tc *taskListRenderer) extractFromXMLWrapper(lines []string) ([]string, map[string]any) {
	attrs := internal.ParseXMLAttributes(strings.TrimSpace(lines[0]))
	var contentLines []string
	for i := 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "</taskList>") {
			break
		}
		contentLines = append(contentLines, lines[i])
	}
	return contentLines, attrs
}

// parseTaskItems parses markdown task list lines into ADF taskItem nodes.
// The content after the checkbox is parsed as inline markdown so non-text
// nodes such as inlineCard, mention or emoji survive the MD→ADF direction.
func (tc *taskListRenderer) parseTaskItems(lines []string, taskListAttrs map[string]any, context adf.ConversionContext) ([]adf.Node, error) {
	var taskItems []adf.Node

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		// Parse checkbox syntax: - [x] or - [ ]
		var state string
		var content string

		if strings.HasPrefix(trimmed, "- [x]") || strings.HasPrefix(trimmed, "- [X]") {
			state = "DONE"
			content = strings.TrimSpace(trimmed[5:])
		} else if strings.HasPrefix(trimmed, "- [ ]") {
			state = "TODO"
			content = strings.TrimSpace(trimmed[5:])
		} else {
			continue // Skip non-task lines
		}

		inlineContent, err := inline.ParseContentWithPlaceholders(content, context.PlaceholderManager)
		if err != nil {
			return nil, fmt.Errorf("parsing taskItem inline content: %w", err)
		}

		taskItem := adf.Node{
			Type: "taskItem",
			Attrs: map[string]any{
				"state": state,
			},
			Content: inlineContent,
		}

		if localId, exists := taskListAttrs["localId"]; exists {
			taskItem.Attrs["localId"] = fmt.Sprintf("%s-item-%d", localId, len(taskItems))
		}

		taskItems = append(taskItems, taskItem)
	}

	return taskItems, nil
}

func (tc *taskListRenderer) CanParseLine(line string) bool {
	return strings.HasPrefix(line, "<taskList") ||
		strings.HasPrefix(line, "- [ ]") ||
		strings.HasPrefix(line, "- [x]") ||
		strings.HasPrefix(line, "- [X]")
}

func generateLocalId() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
