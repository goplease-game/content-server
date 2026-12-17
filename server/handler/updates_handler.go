package handler

import (
	"net/http"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/frontend/layout"
	"github.com/goplease-game/content-server/frontend/page"
	"github.com/goplease-game/content-server/server/request"
)

// updatesPerPage is how many posts the Updates page shows at a time.
const updatesPerPage = 10

// UpdatesView renders the Updates page: the published posts, newest first, a
// page at a time.
func (h *Handler) UpdatesView(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "UpdatesView")
	defer span.End()

	var req request.UpdatesView
	bindQuery(r, &req)
	pageNum := max(req.Page, 1)

	posts, count, err := h.service.FilterPosts(ctx, ds.PostFilter{
		Page:      pageNum,
		PerPage:   updatesPerPage,
		WithCount: true,
	})
	if err != nil {
		Abort(w, r, err)
		return
	}

	RenderDefaultLayout(ctx, w, layout.Data{
		Title:           "Updates",
		MetaDescription: "Announcements and changelogs of go, please",
		Body: page.Updates(page.UpdatesData{
			Posts: posts,
			Page:  pageNum,
			Pages: (count + updatesPerPage - 1) / updatesPerPage,
		}),
	})
}
