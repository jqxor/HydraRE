package platform

import (
	"database/sql"
	"net/http"
)

func (rt *RuntimeIntegration) registerFindingCategories(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/tasks/{id}/findings/{finding}/category", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Category string `json:"category"`
		}
		if !jsonBody(w, r, &in) {
			return
		}
		category, ok := normalizeAppVulnerability(in.Category)
		if !ok {
			respond(w, 400, nil, bad("漏洞分类不在 App 漏洞分类表中"))
			return
		}
		var task Task
		err := rt.store.transaction(func(tx *sql.Tx) error {
			var err error
			task, err = get[Task](tx, "task", r.PathValue("id"))
			if err != nil {
				return err
			}
			index := -1
			for i := range task.Findings {
				if task.Findings[i].ID == r.PathValue("finding") {
					index = i
					break
				}
			}
			if index < 0 {
				return errNotFound
			}
			task.Findings[index].Category = category.ID
			return save(tx, "task", task.ID, task)
		})
		if err != nil {
			respond(w, 200, nil, err)
			return
		}
		respond(w, 200, map[string]string{"task_id": task.ID, "finding_id": r.PathValue("finding"), "category": category.ID, "label": category.Label}, nil)
	})
}
