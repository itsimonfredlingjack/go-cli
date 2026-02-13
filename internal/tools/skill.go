package tools

// SkillMetadata describes permission and approval behavior for a skill/tool.
type SkillMetadata struct {
	Permission       Permission
	RequiresApproval bool
}

// SkillTool extends Tool with permission and approval metadata.
// Tools implementing SkillTool participate in the skill platform and human-in-the-loop.
type SkillTool interface {
	Tool
	SkillMetadata() SkillMetadata
}

// SkillInfo returns metadata for a tool, with defaults for plain Tool implementations.
func SkillInfo(tool Tool) SkillMetadata {
	if st, ok := tool.(SkillTool); ok {
		return st.SkillMetadata()
	}
	return SkillMetadata{
		Permission:       PermissionReadOnly,
		RequiresApproval: false,
	}
}
