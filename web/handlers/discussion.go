package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"nusacms/internal/comments"
	"nusacms/internal/rbac"
)

// DiscussionHandler menangani halaman pengaturan Diskusi.
type DiscussionHandler struct {
	*AdminHandler
	prov *comments.SettingsProvider
}

func NewDiscussionHandler(admin *AdminHandler, p *comments.SettingsProvider) *DiscussionHandler {
	return &DiscussionHandler{AdminHandler: admin, prov: p}
}

const permSettings = "settings.manage"

type discussionPage struct {
	Shell
	Form          comments.Settings
	Depths        []int
	Notice, Error string
}

func (h *DiscussionHandler) show(w http.ResponseWriter, r *http.Request, status int, form comments.Settings, errMsg, notice string) {
	depths := make([]int, 0, comments.AbsoluteMaxDepth+1)
	for i := 0; i <= comments.AbsoluteMaxDepth; i++ {
		depths = append(depths, i)
	}
	h.page(w, r, status, "admin/discussion", &discussionPage{
		Shell: h.newShell(r, "Pengaturan diskusi", dashboardCrumb),
		Form:  form, Depths: depths, Error: errMsg, Notice: notice,
	})
}

// Show: GET /admin/settings/discussion
func (h *DiscussionHandler) Show(w http.ResponseWriter, r *http.Request) {
	notice := ""
	if r.URL.Query().Get("notice") == "saved" {
		notice = "Pengaturan tersimpan."
	}
	h.show(w, r, http.StatusOK, h.prov.Get(r.Context()), "", notice)
}

// Save: POST /admin/settings/discussion
func (h *DiscussionHandler) Save(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := rbac.AccessFrom(ctx).Require(ctx, permSettings); err != nil {
		if errors.Is(err, rbac.ErrForbidden) {
			h.forbidden(w, r)
			return
		}
		h.log.ErrorContext(ctx, "discussion settings", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	v := r.PostForm
	form := comments.Settings{
		AllowGuests:  v.Get("allow_guests") == "1",
		Approval:     v.Get("approval"),
		NotifyAuthor: v.Get("notify_author") == "1",
	}
	n, err := strconv.Atoi(v.Get("max_depth"))
	if err != nil {
		h.show(w, r, http.StatusUnprocessableEntity, form, "Kedalaman balasan harus berupa angka.", "")
		return
	}
	form.MaxDepth = n

	if err := h.prov.Save(ctx, form); err != nil {
		if comments.IsClientError(err) {
			h.show(w, r, http.StatusUnprocessableEntity, form, err.Error(), "")
			return
		}
		h.log.ErrorContext(ctx, "discussion settings", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/settings/discussion?notice=saved", http.StatusSeeOther)
}