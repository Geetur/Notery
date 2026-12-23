// content_test.go — Tests for GetNotePreview handler.
package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/Geetur/Notery/internal/database"
	"github.com/Geetur/Notery/internal/models"
)

// ===== GetNotePreview HANDLER TESTS =====

func TestGetNotePreview_NoteNotFound(t *testing.T) {
	app := testApp(t)
	uid := seedUser(t, app.DB, "prevuser5")

	w := serve("GET", "/notes/:id/preview", "/notes/99999/preview?pages=1",
		nil, app.GetNotePreview, authMW(uid))
	assertStatus(t, w, http.StatusNotFound)
}

func TestGetNotePreview_PendingNote_NotAdmin(t *testing.T) {
	app := testApp(t)
	uid := seedUser(t, app.DB, "prevuser6")
	noteID := seedPendingNote(t, app.DB, uid+999) // another user's pending note

	w := serve("GET", "/notes/:id/preview",
		fmt.Sprintf("/notes/%d/preview?pages=1", noteID),
		nil, app.GetNotePreview, authMW(uid))
	assertStatus(t, w, http.StatusForbidden)
}

func TestGetNotePreview_NoPDF(t *testing.T) {
	app := testApp(t)
	uid := seedUser(t, app.DB, "prevuser7")
	// Create an approved note without a PDF.
	sub := models.Subnotery{Name: "prevsub7"}
	app.DB.Create(&sub)
	note := models.Note{
		Title: "No PDF Note", Status: models.StatusApproved,
		SubnoteryID: sub.ID, CreatorID: uid, HasPDF: false,
	}
	app.DB.Create(&note)

	w := serve("GET", "/notes/:id/preview",
		fmt.Sprintf("/notes/%d/preview?pages=1", note.ID),
		nil, app.GetNotePreview, authMW(uid))
	assertStatus(t, w, http.StatusNotFound)
}

func TestGetFreeNotePDFContent_OnlyPublishedFreePDFs(t *testing.T) {
	app := testApp(t)
	creatorID := seedUser(t, app.DB, "public_pdf_creator")
	subnotery := models.Subnotery{Name: "public-pdf-subnotery"}
	if err := app.DB.Create(&subnotery).Error; err != nil {
		t.Fatal(err)
	}

	const pdfBody = "%PDF-1.4\n%%EOF\n"
	var reads atomic.Int32
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Length", strconv.Itoa(len(pdfBody)))
		fmt.Fprint(w, pdfBody)
	}))
	t.Cleanup(storage.Close)
	app.R2 = &database.R2Client{
		BucketName: "test-pdfs",
		S3Client: s3.New(s3.Options{
			BaseEndpoint: aws.String(storage.URL),
			Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
			HTTPClient:   storage.Client(),
			Region:       "us-east-1",
			UsePathStyle: true,
		}),
	}

	cases := []struct {
		name       string
		status     models.NoteStatus
		price      int64
		hasPDF     bool
		softDelete bool
		wantStatus int
	}{
		{name: "published free PDF", status: models.StatusApproved, hasPDF: true, wantStatus: http.StatusOK},
		{name: "paid PDF", status: models.StatusApproved, price: 100, hasPDF: true, wantStatus: http.StatusNotFound},
		{name: "pending PDF", status: models.StatusPending, hasPDF: true, wantStatus: http.StatusNotFound},
		{name: "rejected PDF", status: models.StatusRejected, hasPDF: true, wantStatus: http.StatusNotFound},
		{name: "deleted free PDF", status: models.StatusApproved, hasPDF: true, softDelete: true, wantStatus: http.StatusNotFound},
		{name: "free note without a PDF", status: models.StatusApproved, wantStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			note := models.Note{
				Title:       tc.name,
				SubnoteryID: subnotery.ID,
				CreatorID:   creatorID,
				Status:      tc.status,
				Price:       tc.price,
				HasPDF:      tc.hasPDF,
			}
			if err := app.DB.Create(&note).Error; err != nil {
				t.Fatal(err)
			}
			if tc.softDelete {
				if err := app.DB.Delete(&note).Error; err != nil {
					t.Fatal(err)
				}
			}
			before := reads.Load()
			response := serve("GET", "/notes/:id/free-content",
				fmt.Sprintf("/notes/%d/free-content", note.ID), nil, app.GetFreeNotePDFContent)
			assertStatus(t, response, tc.wantStatus)

			if tc.wantStatus != http.StatusOK {
				if reads.Load() != before {
					t.Fatal("ineligible PDF was requested from storage")
				}
				return
			}
			if reads.Load() != before+1 || response.Body.String() != pdfBody {
				t.Fatal("eligible PDF was not streamed from storage")
			}
			if response.Header().Get("Content-Type") != "application/pdf" {
				t.Fatal("public viewer response has the wrong content type")
			}
			if !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
				t.Fatal("public free PDFs should be checked again after deletion")
			}
		})
	}
}
