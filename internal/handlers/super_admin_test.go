package handlers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Geetur/Notery/internal/middleware"
	"github.com/Geetur/Notery/internal/models"
)

func TestSuperAdminDeletesCommunityAndPreservesPurchases(t *testing.T) {
	app := testApp(t)
	owner := seedUser(t, app.DB, "site-owner")
	globalAdmin := seedUser(t, app.DB, "global-admin")
	moderator := seedUser(t, app.DB, "community-admin")
	buyer := seedUser(t, app.DB, "community-buyer")
	app.SuperAdminUserID = owner

	if err := app.DB.Model(&models.User{}).Where("id IN ?", []uint64{owner, globalAdmin, moderator}).
		Update("email_verified", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Model(&models.User{}).Where("id = ?", globalAdmin).Update("is_global_admin", true).Error; err != nil {
		t.Fatal(err)
	}

	subnotery := models.Subnotery{Name: "archive-example"}
	if err := app.DB.Create(&subnotery).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Create(&models.UserAdmin{UserID: moderator, SubnoteryID: subnotery.ID}).Error; err != nil {
		t.Fatal(err)
	}
	notes := []models.Note{
		{Title: "Paid note", SubnoteryID: subnotery.ID, CreatorID: moderator, Status: models.StatusApproved, HasPDF: true, Price: 100},
		{Title: "Free note", SubnoteryID: subnotery.ID, CreatorID: moderator, Status: models.StatusApproved, HasPDF: true},
	}
	if err := app.DB.Create(&notes).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Create(&models.Purchase{UserID: uint(buyer), NoteID: notes[0].ID, PricePaid: 100}).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Create(&models.Comment{UserID: buyer, NoteID: notes[0].ID, Body: "Thanks!"}).Error; err != nil {
		t.Fatal(err)
	}

	profile := serve("GET", "/me/profile", "/me/profile", nil, app.GetMyProfile, authMW(owner))
	assertStatus(t, profile, http.StatusOK)
	roles := respJSON(t, profile)
	if roles["is_super_admin"] != true || roles["is_global_admin"] != true {
		t.Fatalf("owner profile lacks admin permissions: %v", roles)
	}

	admin := middleware.RequireAdmin(app.DB, app.SuperAdminUserID)
	moderationPath := fmt.Sprintf("/notes/pending?subnotery_id=%d", subnotery.ID)
	scoped := serve("GET", "/notes/pending", moderationPath, nil, app.GetPendingNotes, authMW(moderator), admin)
	assertStatus(t, scoped, http.StatusOK)
	global := serve("GET", "/notes/pending", "/notes/pending", nil, app.GetPendingNotes, authMW(owner), admin, middleware.RequireGlobalAdmin)
	assertStatus(t, global, http.StatusOK)
	denyGlobal := serve("GET", "/notes/pending", moderationPath, nil, app.GetPendingNotes, authMW(moderator), admin, middleware.RequireGlobalAdmin)
	assertStatus(t, denyGlobal, http.StatusForbidden)

	subnoteryPath := fmt.Sprintf("/subnoteries/%d", subnotery.ID)
	deleteCommunity := func(userID uint64) {
		t.Helper()
		response := serve("DELETE", "/subnoteries/:subnotery_id", subnoteryPath, nil,
			app.DeleteSubnotery, authMW(userID), middleware.RequireVerified(app.DB))
		if userID == owner {
			assertStatus(t, response, http.StatusNoContent)
		} else {
			assertStatus(t, response, http.StatusForbidden)
		}
	}
	deleteCommunity(moderator)
	deleteCommunity(globalAdmin)
	deleteCommunity(owner)
	deleteCommunity(owner)

	community := serve("GET", "/subnoteries/:subnotery_id", subnoteryPath, nil, app.GetSubnoteryDetail)
	assertStatus(t, community, http.StatusNotFound)
	paidNotePath := fmt.Sprintf("/notes/%d", notes[0].ID)
	anonymous := serve("GET", "/notes/:id", paidNotePath, nil, app.GetNoteByID)
	assertStatus(t, anonymous, http.StatusNotFound)
	purchased := serve("GET", "/notes/:id", paidNotePath, nil, app.GetNoteByID, authMW(buyer))
	assertStatus(t, purchased, http.StatusOK)
	if respJSON(t, purchased)["has_full_access"] != true {
		t.Fatal("buyer lost access to the purchased PDF")
	}
	free := serve("GET", "/notes/:id", fmt.Sprintf("/notes/%d", notes[1].ID), nil, app.GetNoteByID, authMW(buyer))
	assertStatus(t, free, http.StatusNotFound)
	comments := serve("GET", "/users/:id/comments", fmt.Sprintf("/users/%d/comments", buyer), nil, app.GetUserComments)
	assertStatus(t, comments, http.StatusOK)
	if respJSON(t, comments)["total"] != float64(0) {
		t.Fatal("comments on deleted notes should be hidden from public profiles")
	}
	recreate := serve("POST", "/notes", "/notes", jsonBody(map[string]string{
		"title": "New note", "subnotery_name": subnotery.Name,
	}), app.CreateNote, authMW(buyer))
	assertStatus(t, recreate, http.StatusConflict)
}
