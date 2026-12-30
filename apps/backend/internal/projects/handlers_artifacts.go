package projects

import (
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) downloadArtifact(c *gin.Context) {
	item, err := h.service.DownloadPreservedArtifact(c.Request.Context(), c.Param("id"), c.Param("projectID"), c.Param("artifactID"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": item.Name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "application/octet-stream", item.Data)
}
