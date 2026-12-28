package store

import "github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"

func partitionProjectWorkspace(projects []domain.ProjectWorkspaceItem) (active []domain.ProjectWorkspaceItem, history []domain.ProjectWorkspaceItem) {
	active = make([]domain.ProjectWorkspaceItem, 0, len(projects))
	history = make([]domain.ProjectWorkspaceItem, 0)
	for _, project := range projects {
		if isTerminalProjectStatus(project.Project.Status) {
			history = append(history, project)
			continue
		}
		active = append(active, project)
	}
	return active, history
}

func isTerminalProjectStatus(status domain.ProjectStatus) bool {
	return status == domain.ProjectStatusCompleted || status == domain.ProjectStatusClosed || status == domain.ProjectStatusCancelled
}

func projectCanStartWork(status domain.ProjectStatus) bool {
	return status == domain.ProjectStatusApproved || status == domain.ProjectStatusScheduled
}

// projectAcceptsEstimates is false once work starts. Added work then needs a change order.
func projectAcceptsEstimates(status domain.ProjectStatus) bool {
	return status == domain.ProjectStatusDraft || status == domain.ProjectStatusApproved || status == domain.ProjectStatusScheduled
}

func completedProjectCount(projects []domain.ProjectWorkspaceItem) int {
	count := 0
	for _, project := range projects {
		if project.Project.Status == domain.ProjectStatusCompleted || project.Project.Status == domain.ProjectStatusClosed {
			count++
		}
	}
	return count
}
