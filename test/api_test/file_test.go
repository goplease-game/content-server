package api_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/server/handler"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/goplease-game/content-server/test/factory/random"
	"github.com/stretchr/testify/assert"
)

// No purpose is uploadable through the files API for now: the files sent
// with feedback are stored with it. "book-cover" is the purpose it took
// before books were removed.
func TestUploadFileRefusesPurposes(t *testing.T) {
	user := login(t)

	imageBytes, err := random.ImagePNG()
	test.CheckErr(t, err)

	for _, purpose := range []ds.FilePurpose{
		"", "book-cover", ds.FilePurposeFeedbackScreenshot, ds.FilePurposeFeedbackGameLog,
	} {
		t.Run(string(purpose), func(t *testing.T) {
			UploadFile(t, fileForm{
				purpose:      purpose,
				filename:     "image.png",
				file:         bytes.NewReader(imageBytes),
				assertStatus: http.StatusUnprocessableEntity,
			})
		})
	}

	test.AssertNotInDB(t, tt.DB, "files", test.Data{"owner_id": user.ID})
}

func TestGetFileMetadata(t *testing.T) {
	f := create[ds.File](t)

	var resp ds.File
	path := fmt.Sprintf("/files/%s/", f.ID)
	GET(t, path, &resp)

	assert.Equal(t, resp.ID, f.ID)
	assert.Equal(t, resp.OwnerID, f.OwnerID)
	assert.Equal(t, resp.Name, f.Name)
	assert.Equal(t, resp.Type, f.Type)
	assert.Equal(t, resp.MimeType, f.MimeType)
	assert.Equal(t, resp.Purpose, f.Purpose)
	assert.Equal(t, resp.Size, f.Size)
}

func TestDeleteFile(t *testing.T) {
	user := login(t)

	f := create(t, ds.File{OwnerID: user.ID})
	var resp response.Status
	path := fmt.Sprintf("/files/%s/", f.ID)
	DELETE(t, path, &resp)

	test.AssertInDB(t, tt.DB, "files", test.Data{
		"id":         f.ID,
		"deleted_at": test.NotNull,
	})

	t.Run("ownership violation", func(t *testing.T) {
		f := create[ds.File](t)
		path := fmt.Sprintf("/files/%s/", f.ID)
		var resp handler.Error
		Request(t, RequestArgs{
			path:         path,
			bindResponse: &resp,
			assertStatus: http.StatusForbidden,
			method:       http.MethodDelete,
		})
	})
}
